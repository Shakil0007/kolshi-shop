"""Shajmaya brain: typo-tolerant search, related products and sales insight.

It keeps no database of its own. Every 30 seconds it reads products and
anonymous sales lines from the Go API and rebuilds its indexes in memory.
"""
import os, re, threading, time, unicodedata
from collections import Counter, defaultdict
from itertools import combinations

import httpx
from fastapi import FastAPI, HTTPException

API = os.getenv("API_URL", "http://localhost:8081")
KEY = os.getenv("APP_SECRET", "")
CATS = {
    "saree": "saree sari shari sharee saries শাড়ি শাড়ী শাড়ি",
    "dress": "dress three-piece threepiece 3 piece salwar kameez gown kurti kurta থ্রি পিস ড্রেস জামা সালোয়ার কামিজ",
    "jewellery": "jewellery jewelry gohona ornament গয়না গহনা jhumka earring kaner dul কানের দুল necklace har হার churi bangle চুড়ি ring angti আংটি tikli",
    "cosmetics": "cosmetics makeup beauty মেকআপ কসমেটিকস প্রসাধনী",
}
# other spellings shoppers type for the same word
SAME = {"moslin": "muslin", "maslin": "muslin", "jamdhani": "jamdani", "kashmiree": "kashmiri", "kasmiri": "kashmiri", "lipistick": "lipstick", "biye": "bridal", "wedding": "bridal", "eid": "festive", "pakistani": "pakistan", "indian": "india", "bangladeshi": "bangladesh", "deshi": "bangladesh", "kaneer": "jhumka"}


def words(text: str) -> list[str]:
    # NFC, then letters, digits and Bangla vowel signs count as part of a word
    found = re.findall(r"[\w\u0980-\u09ff]+", unicodedata.normalize("NFC", text).lower())
    return [SAME.get(w, w) for w in found]


def distance(a: str, b: str) -> int:
    """Levenshtein edit distance with two rows: O(len(a)*len(b)) time."""
    row = list(range(len(b) + 1))
    for i, x in enumerate(a, 1):
        new = [i]
        for j, y in enumerate(b, 1):
            new.append(min(row[j] + 1, new[-1] + 1, row[j - 1] + (x != y)))
        row = new
    return row[-1]


class Search:
    """Inverted index: word -> {product id: weight}."""

    def __init__(self, products: list[dict]):
        self.index: dict[str, dict[str, int]] = defaultdict(dict)
        for p in products:
            for text, weight in ((p["en"], 5), (p["bn"], 5), (CATS.get(p["cat"], p["cat"]), 3), (" ".join([p["origin"], p["fabric"], p["fabricBn"], *p["flags"]]), 2)):
                for w in words(text):
                    self.index[w][p["id"]] = max(weight, self.index[w].get(p["id"], 0))

    def query(self, q: str) -> list[str]:
        total: dict[str, float] | None = None
        for w in words(q)[:8]:
            hits: dict[str, float] = {}
            for word, ids in self.index.items():
                if word.startswith(w):
                    bonus = 4 if word == w else 1
                    for i, v in ids.items():
                        hits[i] = max(hits.get(i, 0), v + bonus)
            if not hits and len(w) > 2:
                allowed = 2 if len(w) > 5 else 1
                for word, ids in self.index.items():
                    d = min(distance(w, word), distance(w, word[: len(w)]))
                    if d <= allowed:
                        for i, v in ids.items():
                            hits[i] = max(hits.get(i, 0), v - d)
            total = hits if total is None else {i: v + hits[i] for i, v in total.items() if i in hits}
        return sorted(total or {}, key=lambda i: -total[i])


class Insight:
    def __init__(self, products: list[dict], sales: list[dict]):
        self.products, self.sales = products, sales
        baskets = defaultdict(set)
        for s in sales:
            baskets[s["order"]].add(s["id"])
        self.seen = Counter(i for b in baskets.values() for i in b)
        self.pairs = Counter(pair for b in baskets.values() for pair in combinations(sorted(b), 2))

    def related(self, pid: str, n: int = 4) -> list[str]:
        """Shared traits (Jaccard) plus how often shoppers really buy the two together."""
        me = next((p for p in self.products if p["id"] == pid), None)
        if not me:
            return []
        def traits(p):
            return {*p["flags"], p["origin"], p["art"]["motif"], p["art"]["c"]}

        mine = traits(me)

        def score(o):
            theirs = traits(o)
            tags = len(mine & theirs) / (len(mine | theirs) or 1)
            together = self.pairs[tuple(sorted((pid, o["id"])))] / (self.seen[pid] + 3)  # +3 damps tiny samples
            return tags + 2 * together

        ranked = sorted((p for p in self.products if p["id"] != pid), key=score, reverse=True)
        # to complete a look, show at most two of any one kind
        out, kinds = [], Counter()
        for o in ranked:
            if kinds[o["cat"]] < 2 - (o["cat"] == me["cat"]):
                out.append(o["id"])
                kinds[o["cat"]] += 1
        return out[:n]

    def report(self) -> dict:
        days = [0] * 14
        sold = Counter()
        for s in self.sales:
            if 0 <= s["ago"] < 14:
                days[13 - s["ago"]] += s["sum"]
                sold[(s["id"], s["size"])] += s["qty"]
        low = []
        for p in self.products:
            for i, z in enumerate(p["sizes"]):
                rate = sold[(p["id"], i)] / 14
                left = round(z["stock"] / rate) if rate else None
                if z["stock"] <= 3 or (left is not None and left <= 10):
                    low.append({"id": p["id"], "size": i, "stock": z["stock"], "daysLeft": left})
        low.sort(key=lambda x: (x["daysLeft"] is None, x["daysLeft"] or 0, x["stock"]))
        return {"days": days, "low": low[:12], "pairs": [{"a": a, "b": b, "n": n} for (a, b), n in self.pairs.most_common(5) if n > 1]}


class Brain:
    search: Search | None = None
    insight: Insight | None = None

    def refresh(self):
        with httpx.Client(base_url=API, timeout=10, headers={"X-Key": KEY}) as c:
            products = c.get("/products").raise_for_status().json()
            sales = c.get("/sales").raise_for_status().json()
        self.search, self.insight = Search(products), Insight(products, sales)

    def loop(self):
        while True:
            try:
                self.refresh()
                wait = 30
            except Exception as e:  # keep the last good data and try again
                print("refresh failed:", e, flush=True)
                wait = 3
            time.sleep(wait)


brain = Brain()
app = FastAPI(docs_url=None, redoc_url=None)
threading.Thread(target=brain.loop, daemon=True).start()


def ready(x):
    if x is None:
        raise HTTPException(503, "starting")
    return x


@app.get("/search")
def search(q: str = ""):
    return ready(brain.search).query(q[:60])


@app.get("/related/{pid}")
def related(pid: str):
    return ready(brain.insight).related(pid)


@app.get("/insights")
def insights():
    return ready(brain.insight).report()
