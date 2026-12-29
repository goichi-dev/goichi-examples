CREATE TABLE dishes (
  code TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  price INTEGER NOT NULL
) STRICT;

CREATE TABLE orders (
  id INTEGER PRIMARY KEY,
  dish TEXT NOT NULL REFERENCES dishes (code),
  count INTEGER NOT NULL,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
) STRICT;
CREATE INDEX orders_created_at_idx ON orders (created_at);

CREATE TABLE subscriptions (
  endpoint TEXT PRIMARY KEY,
  p256dh TEXT NOT NULL,
  auth TEXT NOT NULL
) STRICT;

INSERT INTO dishes (code, name, price) VALUES
  ('padthai', 'ผัดไทย', 6000),
  ('somtam', 'ส้มตำ', 5000);
