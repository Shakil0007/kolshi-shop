# Shajmaya (সাজমায়া)

Women's sarees, dresses, jewellery and cosmetics shop for Bangladesh.

| Folder | কাজ |
|---|---|
| `app/` | Go: দোকানের পেজ, অর্ডার, tracking, admin API, নিরাপত্তা |
| `admin/` | React: admin panel |
| `brain/` | Python: search, মিল আছে এমন পণ্য, বিক্রির পরামর্শ |
| `docker-compose.yml` | সব একসাথে চালায়, প্রতিদিন backup নেয় |

## চালানো

```powershell
copy .env.example .env   # তিনটি password বদলান
docker compose up --build -d
```

- দোকান: http://localhost:3000 (বাংলা: http://localhost:3000/bn)
- Admin: http://localhost:3000/admin/

## Internet-এ চালু করা

1. একটি Linux server নিন (2 GB RAM), Docker বসান, domain-এর A record server-এর IP-তে দিন (`www`-সহ)।
2. `.env`-এ `DOMAIN=your-domain.com` ও `BASE_URL=https://your-domain.com` দিন।
3. `docker compose --profile live up --build -d`। HTTPS নিজে থেকেই চালু হয়।
4. Admin → Safety থেকে Two-step sign-in চালু করুন।
5. Google Search Console-এ `https://your-domain.com/sitemap.xml` জমা দিন।

## SMS (OTP)

`.env`-এ `SMS_API_KEY` দিন। `SMS_PROVIDER=alpha` মানে sms.net.bd, `bulksmsbd` মানে bulksmsbd.net (এতে `SMS_SENDER`-ও লাগে)। খালি থাকলে শুধু `http://localhost`-এ কোড পেজেই দেখায়, live দোকানে নতুন কেউ register করতে পারে না।

## Payment

Admin → Payments-এ bKash, Nagad, Rocket বা bank account যোগ করুন। ক্রেতা transaction ID দিলে সেখানেই আসে। নিজের statement-এ মিলিয়ে approve করলে অর্ডার confirm হয়। ২৪ ঘণ্টায় payment না এলে অর্ডার বাতিল হয়ে stock ফিরে আসে।

## Pathao

`.env`-এ `PATHAO_*` মান দিন। Pathao merchant panel-এ webhook URL দিন: `https://your-domain.com/hooks/pathao`, আর secret হিসেবে `PATHAO_WEBHOOK_SECRET` (১৬+ অক্ষর)। Pathao আলাদা integration secret দিলে সেটা `PATHAO_INTEGRATION_SECRET`-এ দিন। আগে একটি ছোট অর্ডার দিয়ে পরীক্ষা করুন।

## দরকারি command

| কাজ | Command |
|---|---|
| বন্ধ, data থাকে | `docker compose down` |
| সমস্যা দেখা | `docker compose logs --tail 50 app` |
| Admin password ভুলে গেলে | `.env`-এ নতুন `ADMIN_PASSWORD` দিয়ে `docker compose run --rm app reset-admin` |
| Backup ফেরানো | `docker compose cp backups/shop-DATE.dump db:/tmp/b.dump` তারপর `docker compose exec db pg_restore -U shajmaya -d shajmaya --clean /tmp/b.dump` |

`docker compose down -v` চালাবেন না: সব অর্ডার মুছে যায়। `backups/` ও `.env`-এ গোপন তথ্য থাকে, কোথাও upload করবেন না। পণ্যের ছবি `photos` volume-এ থাকে, সেটার backup আলাদা রাখুন।

Fonts: Tiro Bangla ও Hind Siliguri, SIL Open Font License।
