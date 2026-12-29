# Kolshi shop

React shop + Go API + Python service + Postgres database.

## Windows-এ চালানো (Docker Desktop লাগবে)

```powershell
copy .env.example .env
notepad .env
docker compose up --build
```

`.env` ফাইলে তিনটি মান বদলে দিন, তারপর তৃতীয় command চালান।

- দোকান: http://localhost:3000
- Admin: http://localhost:3000/#admin (password: `.env`-এর `ADMIN_PASSWORD`)
- বন্ধ করতে: `docker compose down` (data থেকে যাবে)

## কোথায় কী আছে

| Folder | কাজ |
|---|---|
| `web/` | React UI, motion, admin panel |
| `api/` | Go: দাম, stock, order, admin |
| `brain/` | Python: search, related products, sales advice |
| `api/seed.json` | প্রথমবার চালানোর সময় যে পণ্য ঢোকে |
| `api/pricing.go` | Delivery charge, coupon ও discount |

`seed.json` শুধু খালি database-এ ঢোকে। এতে `image`-এ ছবির লিংক দিলে আঁকা ছবির বদলে আসল ছবি দেখাবে।

## Live করার আগে

- `seed.json`-এর নমুনা পণ্য, দাম ও stock বদলে নিজেরটা দিন।
- `web/index.html`-এর title ও description ঠিক করুন।
- HTTPS চালু করুন এবং database-এর backup রাখুন।
- HTTPS-এর জন্য সামনে আরেকটি proxy বসালে `web/nginx.conf`-এ আসল visitor IP নেওয়ার setting লাগবে, না হলে সবার rate limit একসাথে গোনা হবে।
