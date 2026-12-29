# Shajmaya

Online shop for sarees, dresses, jewellery and cosmetics in Bangladesh. The shop itself is in English and Bangla.

| Folder | What it does |
|---|---|
| `app/` | Go: shop pages, accounts, orders, payments, tracking, admin API, security |
| `admin/` | React: admin panel |
| `brain/` | Python: search, related products, sales advice |
| `docker-compose.yml` | Runs everything and makes a daily database backup |

## Run it

```powershell
copy .env.example .env
notepad .env
docker compose up --build -d
```

Change the three passwords in `.env` before the last command.

- Shop: http://localhost:3000 (Bangla: http://localhost:3000/bn)
- Admin: http://localhost:3000/admin/

## Go live

1. Get a Linux server with 2 GB RAM and install Docker. Point the domain's A records (with and without `www`) to the server's IP.
2. In `.env`, set `DOMAIN=your-domain.com` and `BASE_URL=https://your-domain.com`.
3. Run `docker compose --profile live up --build -d`. HTTPS turns on by itself.
4. Turn on two-step sign-in under Admin > Safety.
5. Submit `https://your-domain.com/sitemap.xml` in Google Search Console.

## SMS codes

Set `SMS_API_KEY` in `.env`. `SMS_PROVIDER=alpha` uses sms.net.bd. `SMS_PROVIDER=bulksmsbd` uses bulksmsbd.net and also needs `SMS_SENDER`.

While the key is empty, codes show on the page, but only on `http://localhost`. On a live shop, nobody new can register until the key is set.

## Payments

Add bKash, Nagad, Rocket or bank accounts under Admin > Payments. Buyers send the money and enter the transaction ID, which appears there. Compare it with your own statement, then approve it to confirm the order. Orders not paid within 24 hours are cancelled and their stock is returned.

## Pathao

Set the `PATHAO_*` values in `.env`. In the Pathao merchant panel, set the webhook URL to `https://your-domain.com/hooks/pathao` and use `PATHAO_WEBHOOK_SECRET` (16 characters or more) as the secret. If Pathao gives you a separate integration secret, put it in `PATHAO_INTEGRATION_SECRET`. Test with one small order first.

## Useful commands

| Task | Command |
|---|---|
| Stop, keeping all data | `docker compose down` |
| See what went wrong | `docker compose logs --tail 50 app` |
| Reset a forgotten admin password | Set a new `ADMIN_PASSWORD` in `.env`, then `docker compose run --rm app reset-admin` |
| Restore a backup | `docker compose cp backups/shop-DATE.dump db:/tmp/b.dump`, then `docker compose exec db pg_restore -U shajmaya -d shajmaya --clean /tmp/b.dump` |

Never run `docker compose down -v`: it deletes every order. `.env` and `backups/` hold private data, so never upload them. Product photos live in the `photos` volume and need their own backup.

Fonts: Tiro Bangla and Hind Siliguri, SIL Open Font License.
