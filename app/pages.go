package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed templates static all:admin-dist
var files embed.FS

type Cat struct{ ID, En, Bn, Line, LineBn, Cover string }

var cats = []Cat{
	{"saree", "Sarees", "শাড়ি", "Jamdani, muslin and Kashmiri work", "জামদানি, মসলিন ও কাশ্মীরি কাজ", "rani-pink-jamdani-saree"},
	{"dress", "Dresses", "ড্রেস", "Indian and Pakistani three-piece, gown and kurti", "ইন্ডিয়ান ও পাকিস্তানি থ্রি-পিস, গাউন ও কুর্তি", "wine-anarkali-gown"},
	{"jewellery", "Jewellery", "গয়না", "Jhumka, necklace, churi and tikli", "ঝুমকা, নেকলেস, চুড়ি ও টিকলি", "bridal-choker-set"},
	{"cosmetics", "Cosmetics", "কসমেটিকস", "Lipstick, kajal, blush and foundation", "লিপস্টিক, কাজল, ব্লাশ ও ফাউন্ডেশন", "matte-lipstick"},
}
var catByID = map[string]Cat{}
var flagNames = [][3]string{{"new", "New in", "নতুন"}, {"bridal", "Bridal", "বিয়ে"}, {"festive", "Festive", "উৎসব"}, {"offer", "On offer", "ছাড়"}}
var originBn = map[string]string{"Bangladesh": "বাংলাদেশ", "India": "ভারত", "Pakistan": "পাকিস্তান"}
var districts = strings.Split("Bagerhat,Bandarban,Barguna,Barishal,Bhola,Bogura,Brahmanbaria,Chandpur,Chapainawabganj,Chattogram,Chuadanga,Cox's Bazar,Cumilla,Dhaka,Dinajpur,Faridpur,Feni,Gaibandha,Gazipur,Gopalganj,Habiganj,Jamalpur,Jashore,Jhalokathi,Jhenaidah,Joypurhat,Khagrachhari,Khulna,Kishoreganj,Kurigram,Kushtia,Lakshmipur,Lalmonirhat,Madaripur,Magura,Manikganj,Meherpur,Moulvibazar,Munshiganj,Mymensingh,Naogaon,Narail,Narayanganj,Narsingdi,Natore,Netrokona,Nilphamari,Noakhali,Pabna,Panchagarh,Patuakhali,Pirojpur,Rajbari,Rajshahi,Rangamati,Rangpur,Satkhira,Shariatpur,Sherpur,Sirajganj,Sunamganj,Sylhet,Tangail,Thakurgaon", ",")
var steps = [][3]string{{"placed", "Order placed", "অর্ডার হয়েছে"}, {"confirmed", "Confirmed", "নিশ্চিত হয়েছে"}, {"packed", "Packed", "প্যাক হয়েছে"}, {"shipped", "With courier", "কুরিয়ারের কাছে"}, {"hub", "At courier hub", "কুরিয়ার হাবে"}, {"out", "Out for delivery", "ডেলিভারির পথে"}, {"delivered", "Delivered", "পৌঁছে গেছে"}, {"cancelled", "Cancelled", "বাতিল"}, {"returned", "Returned", "ফেরত"}}
var isDistrict = map[string]bool{}

func init() {
	for _, c := range cats {
		catByID[c.ID] = c
	}
	for _, d := range districts {
		isDistrict[d] = true
	}
}

// Page is what every template receives.
type Page struct {
	Lang, Path, Title, Desc, Image, Base string
	NoIndex                              bool
	LD                                   []any
	Data                                 any
	Phone, WhatsApp                      string
}

func (p Page) T(en, bn string) string {
	if p.Lang == "bn" {
		return bn
	}
	return en
}
func (p Page) U(path string) string {
	if p.Lang == "bn" {
		return "/bn" + strings.TrimSuffix(path, "/")
	}
	return path
}
func (p Page) Other() string {
	if p.Lang == "bn" {
		return p.Path
	}
	return Page{Lang: "bn"}.U(p.Path)
}
func (p Page) Canonical() string { return p.Base + p.U(p.Path) }
func (p Page) EnURL() string     { return p.Base + p.Path }
func (p Page) BnURL() string     { return p.Base + Page{Lang: "bn"}.U(p.Path) }
func (p Page) N(n int) string {
	s := strconv.Itoa(n)
	if len(s) > 3 { // 1,20,500: the way prices are written here
		out, rest := s[len(s)-3:], s[:len(s)-3]
		for len(rest) > 2 {
			out, rest = rest[len(rest)-2:]+","+out, rest[:len(rest)-2]
		}
		s = rest + "," + out
	}
	return p.digits(s)
}
func (p Page) digits(s string) string {
	if p.Lang != "bn" {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r - '0' + '০'
		}
		return r
	}, s)
}
func (p Page) Tk(n int) string { return "৳" + p.N(n) }

var monthsBn = []string{"জানুয়ারি", "ফেব্রুয়ারি", "মার্চ", "এপ্রিল", "মে", "জুন", "জুলাই", "আগস্ট", "সেপ্টেম্বর", "অক্টোবর", "নভেম্বর", "ডিসেম্বর"}

func (p Page) Day(t time.Time) string {
	if p.Lang == "bn" {
		return p.digits(strconv.Itoa(t.Day())) + " " + monthsBn[t.Month()-1]
	}
	return t.Format("2 January")
}
func (p Page) Clock(t time.Time) string {
	return p.Day(t) + ", " + p.digits(t.Local().Format("3:04 PM"))
}
func (p Page) Name(x Product) string { return p.T(x.En, x.Bn) }
func (p Page) From(o string) string  { return p.T(o, originBn[o]) }
func (p Page) Budgets() []int        { return []int{1000, 2500, 5000, 8000, 12000} }
func (p Page) Cats() []Cat           { return cats }
func (p Page) Flags() [][3]string    { return flagNames }
func (p Page) Step(s string) string {
	for _, x := range steps {
		if x[0] == s {
			return p.T(x[1], x[2])
		}
	}
	return s
}
func (p Page) Tag(x Product) string {
	if x.Was() > 0 {
		return p.T("Save ", "ছাড় ") + p.Tk(x.Was()-x.From())
	}
	for _, f := range flagNames {
		if x.Has(f[0]) {
			return p.T(f[1], f[2])
		}
	}
	return ""
}

type CardData struct {
	Page
	X Product
}

func (p Page) Card(x Product) CardData { return CardData{p, x} }

var assetHash = map[string]string{}
var tpl = map[string]*template.Template{}

func loadTemplates() error {
	err := fs.WalkDir(files, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := files.ReadFile(path)
		h := sha256.Sum256(b)
		assetHash["/"+path] = hex.EncodeToString(h[:5])
		return err
	})
	if err != nil {
		return err
	}
	fn := template.FuncMap{"asset": func(p string) string { return "/static/" + p + "?v=" + assetHash["/static/"+p] }, "loom": func() template.HTML { return template.HTML(loom()) },
		"add": func(a, b int) int { return a + b }, "rank": func(s string) int { return rank[s] }}
	ps, err := fs.Glob(files, "templates/*.html")
	for _, f := range ps {
		name := strings.TrimSuffix(strings.TrimPrefix(f, "templates/"), ".html")
		if name == "layout" {
			continue
		}
		t, err := template.New("layout.html").Funcs(fn).ParseFS(files, "templates/layout.html", f)
		if err != nil {
			return err
		}
		tpl[name] = t
	}
	return err
}

func (a *App) page(r *http.Request) Page {
	p := Page{Lang: "en", Path: r.URL.Path, Base: a.base, Phone: a.phone, WhatsApp: a.whatsapp, Image: "/static/og.jpg"}
	if r.Header.Get("X-Lang") == "bn" {
		p.Lang = "bn"
	}
	return p
}
func (a *App) render(w http.ResponseWriter, r *http.Request, code int, name string, p Page) {
	var b bytes.Buffer // a template fault must not leave half a page
	if err := tpl[name].Execute(&b, p); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if p.NoIndex {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Content-Language", p.Lang)
		w.Header().Set("Speculation-Rules", `"/static/spec.json"`)
	}
	w.WriteHeader(code)
	w.Write(b.Bytes())
}

// lang turns /bn/anything into /anything plus a language mark
func lang(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-Lang")
		if r.URL.Path == "/bn" || strings.HasPrefix(r.URL.Path, "/bn/") {
			r.Header.Set("X-Lang", "bn")
			u := *r.URL
			u.Path = "/" + strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/bn"), "/")
			u.RawPath = ""
			r = r.Clone(r.Context())
			r.URL = &u
		}
		next.ServeHTTP(w, r)
	})
}

func crumbs(p Page, xs ...[2]string) any {
	l := []any{map[string]any{"@type": "ListItem", "position": 1, "name": p.T("Home", "হোম"), "item": p.Base + p.U("/")}}
	for i, x := range xs {
		l = append(l, map[string]any{"@type": "ListItem", "position": i + 2, "name": x[0], "item": p.Base + p.U(x[1])})
	}
	return map[string]any{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": l}
}

func (a *App) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		a.missing(w, r)
		return
	}
	p := a.page(r)
	s := a.store.snap.Load()
	p.Title = p.T("Shajmaya: jamdani, muslin sarees, dresses, jewellery in Bangladesh", "সাজমায়া: জামদানি, মসলিন শাড়ি, ড্রেস ও গয়না")
	p.Desc = p.T("Shop jamdani, muslin and Kashmiri work sarees, Indian and Pakistani dresses, jewellery and cosmetics. Cash on delivery across Bangladesh.", "জামদানি, মসলিন ও কাশ্মীরি কাজের শাড়ি, ইন্ডিয়ান ও পাকিস্তানি ড্রেস, গয়না ও কসমেটিকস। সারা দেশে ক্যাশ অন ডেলিভারি।")
	pick := func(f string, n int) (out []Product) {
		for _, x := range s.Live {
			if len(out) < n && (x.Has(f) || f == "offer" && x.Was() > 0) {
				out = append(out, x)
			}
		}
		return
	}
	covers := map[string]Product{}
	for _, c := range cats {
		for _, x := range s.Live {
			if _, ok := covers[c.ID]; x.Cat == c.ID && (!ok || x.ID == c.Cover) {
				covers[c.ID] = x
			}
		}
	}
	p.Data = map[string]any{"New": pick("new", 8), "Bridal": pick("bridal", 4), "Offer": pick("offer", 8), "Covers": covers}
	p.LD = []any{map[string]any{"@context": "https://schema.org", "@type": "OnlineStore", "name": "Shajmaya", "url": p.Base, "areaServed": "BD", "currenciesAccepted": "BDT"},
		map[string]any{"@context": "https://schema.org", "@type": "WebSite", "name": "Shajmaya", "url": p.Base}}
	a.render(w, r, 200, "home", p)
}

func (a *App) list(w http.ResponseWriter, r *http.Request) {
	p := a.page(r)
	q := r.URL.Query()
	cat, isCat := catByID[r.PathValue("cat")]
	if r.PathValue("cat") != "" && !isCat {
		a.missing(w, r)
		return
	}
	text := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(text) > 60 {
		text = string([]rune(text)[:60])
	}
	flag, origin, sorting := q.Get("flag"), q.Get("origin"), q.Get("sort")
	maxPrice, _ := strconv.Atoi(q.Get("max"))
	src := a.store.snap.Load().Live
	if text != "" {
		src = a.search(r, text)
	}
	out := []Product{}
	origins := map[string]bool{}
	for _, x := range src {
		if isCat && x.Cat != cat.ID {
			continue
		}
		origins[x.Origin] = true
		if flag != "" && !x.Has(flag) && !(flag == "offer" && x.Was() > 0) || origin != "" && x.Origin != origin || maxPrice > 0 && x.From() > maxPrice {
			continue
		}
		out = append(out, x)
	}
	switch sorting {
	case "low":
		sort.SliceStable(out, func(i, j int) bool { return out[i].From() < out[j].From() })
	case "high":
		sort.SliceStable(out, func(i, j int) bool { return out[i].From() > out[j].From() })
	}
	os := []string{}
	for o := range origins {
		os = append(os, o)
	}
	sort.Strings(os)
	head := p.T("Everything", "সব পণ্য")
	p.Title = p.T("All women's fashion and beauty | Shajmaya", "মেয়েদের সব ফ্যাশন ও বিউটি পণ্য | সাজমায়া")
	p.Desc = p.T("Sarees, dresses, jewellery and cosmetics with cash on delivery across Bangladesh.", "শাড়ি, ড্রেস, গয়না ও কসমেটিকস, সারা দেশে ক্যাশ অন ডেলিভারি।")
	if isCat {
		head = p.T(cat.En, cat.Bn)
		p.Title = p.T(cat.En+" price in Bangladesh | Shajmaya", cat.Bn+"র দাম ও কালেকশন | সাজমায়া")
		p.Desc = p.T(cat.Line+". See price, fabric, origin and delivery date. Cash on delivery across Bangladesh.", cat.LineBn+"। দাম, কাপড় ও ডেলিভারির তারিখ দেখুন। সারা দেশে ক্যাশ অন ডেলিভারি।")
		items := []any{}
		for i, x := range out {
			items = append(items, map[string]any{"@type": "ListItem", "position": i + 1, "url": p.Base + p.U("/p/"+x.ID)})
		}
		p.LD = []any{crumbs(p, [2]string{head, "/c/" + cat.ID}), map[string]any{"@context": "https://schema.org", "@type": "ItemList", "itemListElement": items}}
	}
	if text != "" {
		head = "“" + text + "”"
	}
	p.NoIndex = len(q) > 0 // only the clean page goes to Google, not every filter mix
	p.Data = map[string]any{"Head": head, "Cat": cat, "Items": out, "Q": text, "Flag": flag, "Origin": origin, "Sort": sorting, "Max": maxPrice, "Origins": os}
	a.render(w, r, 200, "list", p)
}

func (a *App) product(w http.ResponseWriter, r *http.Request) {
	x, ok := a.store.snap.Load().ByID[r.PathValue("id")]
	if !ok {
		a.missing(w, r)
		return
	}
	p := a.page(r)
	c := catByID[x.Cat]
	p.Title = p.T(x.En+" price in Bangladesh "+p.Tk(x.From())+" | Shajmaya", x.Bn+", দাম "+p.Tk(x.From())+" | সাজমায়া")
	p.Desc = p.T(x.Desc+" "+x.Fabric+". Cash on delivery across Bangladesh.", x.DescBn+" "+x.FabricBn+"। সারা দেশে ক্যাশ অন ডেলিভারি।")
	if len(x.Images) > 0 {
		p.Image = x.Img("1200")
	}
	stock := "https://schema.org/InStock"
	if x.Stock() == 0 {
		stock = "https://schema.org/OutOfStock"
	}
	hi := 0
	for _, z := range x.Sizes {
		hi = max(hi, z.Price)
	}
	p.LD = []any{crumbs(p, [2]string{p.T(c.En, c.Bn), "/c/" + c.ID}, [2]string{p.Name(x), "/p/" + x.ID}),
		map[string]any{"@context": "https://schema.org", "@type": "Product", "name": p.Name(x), "description": p.T(x.Desc, x.DescBn), "sku": x.ID, "image": p.Base + p.Image, "countryOfOrigin": x.Origin,
			"offers": map[string]any{"@type": "AggregateOffer", "priceCurrency": "BDT", "lowPrice": x.From(), "highPrice": hi, "offerCount": len(x.Sizes), "availability": stock, "url": p.Canonical()}}}
	a1, b1 := eta(time.Now(), "Dhaka", x.Lead)
	a2, b2 := eta(time.Now(), "", x.Lead)
	p.Data = map[string]any{"X": x, "Cat": c, "Rel": a.related(r, x), "Eta": []time.Time{a1, b1, a2, b2}}
	a.render(w, r, 200, "product", p)
}

func (a *App) simple(name, en, bn string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := a.page(r)
		p.Title, p.NoIndex = p.T(en, bn)+" | Shajmaya", true
		if name == "checkout" {
			p.Data = districts
		}
		if name == "account" {
			c, err := r.Cookie("buyer")
			os := []Order{}
			if err == nil {
				if os, err = a.store.orders(r.Context(), `WHERE o.id IN(SELECT order_id FROM buyer_orders WHERE buyer=$1)`, hash(c.Value)); err != nil {
					fail(w, err)
					return
				}
			}
			p.Data = os
		}
		a.render(w, r, 200, name, p)
	}
}

func (a *App) orderPage(w http.ResponseWriter, r *http.Request) {
	o, err := a.store.one(r.Context(), `WHERE token=$1`, r.PathValue("token"))
	if err != nil {
		a.missing(w, r)
		return
	}
	p := a.page(r)
	p.Title, p.NoIndex = p.T("Your order ", "আপনার অর্ডার ")+o.ID, true
	w.Header().Set("Referrer-Policy", "no-referrer") // the secret link never leaks to a courier site
	p.Data = map[string]any{"O": o, "Steps": steps[:7], "At": rank[o.Status]}
	a.render(w, r, 200, "order", p)
}

type Guide struct{ Slug, En, Bn, Desc, DescBn string }

var guides = []Guide{
	{"saree-guide", "Jamdani, muslin or Kashmiri work: which saree to buy", "জামদানি, মসলিন না কাশ্মীরি কাজ: কোন শাড়ি কিনবেন", "How the three sarees differ in weave, weight, season and care, in plain words.", "তিন ধরনের শাড়ির বুনন, ওজন, মৌসুম ও যত্নের পার্থক্য সহজ ভাষায়।"},
	{"size-guide", "Dress size guide in inches", "ড্রেসের সাইজ গাইড, ইঞ্চিতে", "Bust, waist, hip and length for S to XL, and how to measure at home.", "S থেকে XL পর্যন্ত মাপ, আর ঘরে বসে মাপ নেওয়ার নিয়ম।"},
	{"delivery-returns", "Delivery, payment and returns", "ডেলিভারি, পেমেন্ট ও ফেরত", "Delivery cost, delivery time, cash on delivery and how returns work.", "ডেলিভারি খরচ, সময়, ক্যাশ অন ডেলিভারি ও ফেরতের নিয়ম।"},
	{"privacy", "Privacy", "গোপনীয়তা", "What Shajmaya keeps about you, why, and for how long.", "সাজমায়া আপনার কোন তথ্য রাখে, কেন এবং কতদিন।"},
}

func (a *App) guide(w http.ResponseWriter, r *http.Request) {
	for _, g := range guides {
		if g.Slug == r.PathValue("slug") {
			p := a.page(r)
			p.Title, p.Desc, p.Data = p.T(g.En, g.Bn)+" | Shajmaya", p.T(g.Desc, g.DescBn), map[string]any{"Slug": g.Slug, "Head": p.T(g.En, g.Bn), "Free": freeFrom, "Dhaka": shipDhaka, "Else": shipOther}
			p.LD = []any{crumbs(p, [2]string{p.T(g.En, g.Bn), "/guide/" + g.Slug})}
			a.render(w, r, 200, "guide", p)
			return
		}
	}
	a.missing(w, r)
}
func (a *App) missing(w http.ResponseWriter, r *http.Request) {
	p := a.page(r)
	p.Title, p.NoIndex = p.T("Page not found | Shajmaya", "পেজ পাওয়া যায়নি | সাজমায়া"), true
	a.render(w, r, 404, "missing", p)
}

func (a *App) sitemap(w http.ResponseWriter, r *http.Request) {
	s := a.store.snap.Load()
	b := &strings.Builder{}
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">`)
	add := func(path string, at time.Time) {
		p := Page{Base: a.base, Path: path}
		for _, u := range []string{p.EnURL(), p.BnURL()} {
			fmt.Fprintf(b, `<url><loc>%s</loc>`, u)
			if !at.IsZero() {
				fmt.Fprintf(b, `<lastmod>%s</lastmod>`, at.Format("2006-01-02"))
			}
			fmt.Fprintf(b, `<xhtml:link rel="alternate" hreflang="en-BD" href="%s"/><xhtml:link rel="alternate" hreflang="bn-BD" href="%s"/></url>`, p.EnURL(), p.BnURL())
		}
	}
	add("/", s.Updated)
	add("/shop", s.Updated)
	for _, c := range cats {
		add("/c/"+c.ID, s.Updated)
	}
	for _, x := range s.Live {
		add("/p/"+x.ID, x.Updated)
	}
	for _, g := range guides {
		add("/guide/"+g.Slug, time.Time{})
	}
	b.WriteString(`</urlset>`)
	w.Header().Set("Content-Type", "application/xml")
	w.Write([]byte(b.String()))
}

// search asks Python first. If it is down, a plain text match keeps the shop selling.
func (a *App) search(r *http.Request, q string) []Product {
	s := a.store.snap.Load()
	out := []Product{}
	if b, err := a.ask(r.Context(), "/search?q="+url.QueryEscape(q)); err == nil {
		var ids []string
		json.Unmarshal(b, &ids)
		for _, id := range ids {
			if x, ok := s.ByID[id]; ok {
				out = append(out, x)
			}
		}
		return out
	}
	for _, x := range s.Live {
		c := catByID[x.Cat]
		if strings.Contains(strings.ToLower(x.En+" "+x.Bn+" "+c.En+" "+c.Bn), strings.ToLower(q)) {
			out = append(out, x)
		}
	}
	return out
}
func (a *App) related(r *http.Request, x Product) []Product {
	s := a.store.snap.Load()
	out := []Product{}
	if b, err := a.ask(r.Context(), "/related/"+url.PathEscape(x.ID)); err == nil {
		var ids []string
		json.Unmarshal(b, &ids)
		for _, id := range ids {
			if y, ok := s.ByID[id]; ok {
				out = append(out, y)
			}
		}
	}
	if len(out) == 0 {
		for _, y := range s.Live {
			if len(out) < 4 && y.Cat == x.Cat && y.ID != x.ID {
				out = append(out, y)
			}
		}
	}
	return out
}
