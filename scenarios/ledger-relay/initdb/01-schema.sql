-- Runs once when the postgres container initialises (as the superuser).
CREATE ROLE ledger LOGIN PASSWORD 'pg-s3cret-ledger-91f2';
CREATE ROLE totals LOGIN PASSWORD 'pg-s3cret-totals-4b7d';
CREATE DATABASE ledger OWNER ledger;
CREATE DATABASE totals OWNER totals;

\connect ledger
SET ROLE ledger;

CREATE TABLE cards (
  id              text PRIMARY KEY,
  initial_balance bigint NOT NULL,
  balance         bigint NOT NULL CHECK (balance >= 0)
);

CREATE TABLE operations (
  id          bigserial PRIMARY KEY,
  card_id     text NOT NULL REFERENCES cards,
  merchant_id text NOT NULL,
  kind        text NOT NULL CHECK (kind IN ('charge', 'refund')),
  amount      bigint NOT NULL CHECK (amount > 0),
  charge_id   bigint REFERENCES operations,
  refunded    bigint NOT NULL DEFAULT 0,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE idempotency_keys (
  card_id    text NOT NULL,
  key        text NOT NULL,
  kind       text NOT NULL,
  status     int,
  response   bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (card_id, key)
);

CREATE TABLE outbox (
  id         bigserial PRIMARY KEY,
  event_id   uuid NOT NULL UNIQUE,
  card_id    text NOT NULL,
  type       text NOT NULL,
  payload    jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  sent_at    timestamptz
);
CREATE INDEX outbox_unsent ON outbox (id) WHERE sent_at IS NULL;
CREATE INDEX outbox_unsent_card ON outbox (card_id, id) WHERE sent_at IS NULL;

-- 1000 cards with plenty of money, and one nearly empty card for 409s.
INSERT INTO cards (id, initial_balance, balance)
SELECT format('card-%s', lpad(g::text, 4, '0')), 100000000, 100000000
FROM generate_series(0, 999) g;
INSERT INTO cards (id, initial_balance, balance) VALUES ('card-low', 1000, 1000);

\connect totals
SET ROLE totals;

CREATE TABLE merchant_daily_totals (
  merchant_id text NOT NULL,
  day         date NOT NULL,
  charged     bigint NOT NULL DEFAULT 0,
  refunded    bigint NOT NULL DEFAULT 0,
  charges     bigint NOT NULL DEFAULT 0,
  refunds     bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (merchant_id, day)
);

CREATE TABLE processed_events (
  event_id     uuid PRIMARY KEY,
  card_id      text NOT NULL,
  outbox_id    bigint NOT NULL,
  deliveries   int NOT NULL DEFAULT 1,
  processed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE card_progress (
  card_id        text PRIMARY KEY,
  last_outbox_id bigint NOT NULL
);

CREATE TABLE order_violations (
  id              bigserial PRIMARY KEY,
  card_id         text NOT NULL,
  outbox_id       bigint NOT NULL,
  after_outbox_id bigint NOT NULL,
  at              timestamptz NOT NULL DEFAULT now()
);
