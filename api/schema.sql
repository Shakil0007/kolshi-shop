CREATE TABLE IF NOT EXISTS products(
  id text PRIMARY KEY, en text NOT NULL, bn text NOT NULL, cat text NOT NULL,
  art jsonb NOT NULL, tags jsonb NOT NULL, flags jsonb NOT NULL, descr text NOT NULL,
  image text NOT NULL DEFAULT '', active boolean NOT NULL DEFAULT true, pos serial);
CREATE TABLE IF NOT EXISTS sizes(
  product_id text REFERENCES products(id), idx int, label text NOT NULL,
  price int NOT NULL CHECK(price>0), was int NOT NULL DEFAULT 0,
  stock int NOT NULL CHECK(stock>=0), PRIMARY KEY(product_id,idx));
CREATE TABLE IF NOT EXISTS orders(
  id text PRIMARY KEY, idem text UNIQUE NOT NULL, name text NOT NULL, phone text NOT NULL,
  district text NOT NULL, address text NOT NULL, note text NOT NULL, coupon text NOT NULL,
  sub int NOT NULL, mix int NOT NULL, off int NOT NULL, ship int NOT NULL, total int NOT NULL,
  step int NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS order_items(
  order_id text REFERENCES orders(id), product_id text, idx int, name text NOT NULL,
  qty int NOT NULL CHECK(qty>0), price int NOT NULL, PRIMARY KEY(order_id,product_id,idx));
CREATE INDEX IF NOT EXISTS orders_created ON orders(created_at DESC);
