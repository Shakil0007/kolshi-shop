CREATE TABLE IF NOT EXISTS products(
  id text PRIMARY KEY, en text NOT NULL, bn text NOT NULL, cat text NOT NULL,
  descr text NOT NULL, descr_bn text NOT NULL, origin text NOT NULL, fabric text NOT NULL, fabric_bn text NOT NULL,
  art jsonb NOT NULL, flags jsonb NOT NULL, lead_days int NOT NULL DEFAULT 0 CHECK(lead_days BETWEEN 0 AND 90),
  active boolean NOT NULL DEFAULT true, pos serial, updated timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS sizes(
  product_id text REFERENCES products(id) ON DELETE CASCADE, idx int, label text NOT NULL,
  price int NOT NULL CHECK(price>0), was int NOT NULL DEFAULT 0, stock int NOT NULL CHECK(stock>=0), PRIMARY KEY(product_id,idx));
CREATE TABLE IF NOT EXISTS images(id text PRIMARY KEY, product_id text REFERENCES products(id) ON DELETE CASCADE, pos serial);
CREATE TABLE IF NOT EXISTS coupons(code text PRIMARY KEY, kind text NOT NULL CHECK(kind IN('flat','percent','ship')),
  value int NOT NULL DEFAULT 0, min int NOT NULL DEFAULT 0, cat text NOT NULL DEFAULT '', active boolean NOT NULL DEFAULT true, ends date);
CREATE TABLE IF NOT EXISTS warehouses(id serial PRIMARY KEY, name text NOT NULL, city text NOT NULL, active boolean NOT NULL DEFAULT true);
CREATE TABLE IF NOT EXISTS orders(
  id text PRIMARY KEY, token text UNIQUE NOT NULL, idem text UNIQUE NOT NULL,
  name text NOT NULL, phone text NOT NULL, district text NOT NULL, address text NOT NULL, note text NOT NULL, coupon text NOT NULL,
  sub int NOT NULL, off int NOT NULL, ship int NOT NULL, total int NOT NULL, status text NOT NULL DEFAULT 'placed',
  warehouse_id int REFERENCES warehouses(id), courier text NOT NULL DEFAULT '', tracking text NOT NULL DEFAULT '', tracking_url text NOT NULL DEFAULT '',
  rider text NOT NULL DEFAULT '', rider_phone text NOT NULL DEFAULT '', eta_from date NOT NULL, eta_to date NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS orders_created ON orders(created_at DESC);
CREATE INDEX IF NOT EXISTS orders_phone ON orders(phone,created_at);
CREATE TABLE IF NOT EXISTS order_items(order_id text REFERENCES orders(id), product_id text NOT NULL, idx int NOT NULL,
  name text NOT NULL, qty int NOT NULL CHECK(qty>0), price int NOT NULL, PRIMARY KEY(order_id,product_id,idx));
CREATE TABLE IF NOT EXISTS events(id bigserial PRIMARY KEY, order_id text REFERENCES orders(id), status text NOT NULL,
  place text NOT NULL DEFAULT '', note text NOT NULL DEFAULT '', at timestamptz NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS events_order ON events(order_id,id);
CREATE TABLE IF NOT EXISTS buyer_orders(buyer text, order_id text REFERENCES orders(id), PRIMARY KEY(buyer,order_id));
CREATE TABLE IF NOT EXISTS admin(id int PRIMARY KEY CHECK(id=1), pass text NOT NULL, totp text NOT NULL DEFAULT '', totp_on boolean NOT NULL DEFAULT false, totp_last bigint NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS sessions(hash text PRIMARY KEY, ip text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), expires timestamptz NOT NULL);
CREATE TABLE IF NOT EXISTS audit(id bigserial PRIMARY KEY, at timestamptz NOT NULL DEFAULT now(), action text NOT NULL, detail text NOT NULL, ip text NOT NULL);

-- version 2: customer accounts, payments. Every line is safe to run again on an older shop.
CREATE TABLE IF NOT EXISTS customers(id serial PRIMARY KEY, name text NOT NULL, phone text UNIQUE NOT NULL, email text NOT NULL, pass text NOT NULL,
  blocked boolean NOT NULL DEFAULT false, created_at timestamptz NOT NULL DEFAULT now());
CREATE UNIQUE INDEX IF NOT EXISTS customers_email ON customers(lower(email));
CREATE TABLE IF NOT EXISTS customer_sessions(hash text PRIMARY KEY, customer_id int NOT NULL REFERENCES customers(id), expires timestamptz NOT NULL);
CREATE TABLE IF NOT EXISTS otps(ref text PRIMARY KEY, purpose text NOT NULL, phone text NOT NULL, code text NOT NULL, payload jsonb NOT NULL, tries int NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(), expires timestamptz NOT NULL, used boolean NOT NULL DEFAULT false);
CREATE INDEX IF NOT EXISTS otps_phone ON otps(phone,created_at);
CREATE TABLE IF NOT EXISTS addresses(id serial PRIMARY KEY, customer_id int NOT NULL REFERENCES customers(id), label text NOT NULL, name text NOT NULL, phone text NOT NULL,
  district text NOT NULL, thana text NOT NULL, address text NOT NULL, landmark text NOT NULL, postcode text NOT NULL);
CREATE TABLE IF NOT EXISTS pay_accounts(id serial PRIMARY KEY, kind text NOT NULL, title text NOT NULL, number text NOT NULL, holder text NOT NULL, note text NOT NULL, active boolean NOT NULL DEFAULT true);
CREATE TABLE IF NOT EXISTS settings(key text PRIMARY KEY, value text NOT NULL);
ALTER TABLE orders ADD COLUMN IF NOT EXISTS customer_id int REFERENCES customers(id);
ALTER TABLE orders ADD COLUMN IF NOT EXISTS email text NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS extra jsonb NOT NULL DEFAULT '{}';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS pay_id int REFERENCES pay_accounts(id);
ALTER TABLE orders ADD COLUMN IF NOT EXISTS pay_status text NOT NULL DEFAULT 'cod';
CREATE INDEX IF NOT EXISTS orders_customer ON orders(customer_id);
CREATE TABLE IF NOT EXISTS payments(id serial PRIMARY KEY, order_id text NOT NULL REFERENCES orders(id), pay_id int REFERENCES pay_accounts(id), sender text NOT NULL, trx text NOT NULL,
  amount int NOT NULL, status text NOT NULL DEFAULT 'review', note text NOT NULL DEFAULT '', at timestamptz NOT NULL DEFAULT now(), reviewed_at timestamptz);
-- one transaction id can pay for one order only
CREATE UNIQUE INDEX IF NOT EXISTS payments_trx ON payments(upper(trx)) WHERE status<>'rejected';
