# Scenario 3: Ledger Relay

Transactional outbox, relay, and idempotent consumer. Tests stop ordering across several services in one binary, and consistency across crashes and partitions. Read `SPEC-COMMON.md` at the repo root first.

## Use case

A prepaid card platform. Merchants call an API to charge or refund a card. Each operation must update the card balance and emit an event that a separate service uses to keep per-merchant daily totals. Money must never be counted twice or lost.

## Requirements

- `POST /cards/{id}/charges` with `Idempotency-Key` header, amount in cents, merchant ID. Rejects with 409 if the balance would go negative. The same idempotency key within 24 h returns the original response.
- `POST /cards/{id}/refunds`, same rules, references a previous charge.
- `GET /cards/{id}` returns the card.
- In the **same DB transaction** as the balance update, insert an `outbox` row with the event (`card.charged`, `card.refunded`).
- **ledger-relay** polls the outbox (`SELECT … FOR UPDATE SKIP LOCKED LIMIT 100`), publishes to the broker, marks rows sent. At-least-once, ordered per card.
- **totals-consumer** consumes events and upserts `merchant_daily_totals`. Deduplicates by event ID so redelivery is harmless.
- `GET /merchants/{id}/totals?date=` returns totals.
- Invariant checked after every test: sum of card balance changes = sum of merchant totals, and every outbox row is marked sent.

## Services

- **ledger-api** binary: DB pool, HTTP server.
- **ledger-relay** binary: DB pool, broker producer, relay loop (`RunFunc`). Two replicas.
- **totals-consumer** binary: its own DB, broker consumer.
- **ledger-combined** binary: api and relay in **one** binary, to test that the stop order (HTTP server → relay → producer → DB pool) comes out right from registration order alone.

## Backing pieces

- **Postgres** with two databases, `ledger` and `totals`, each reached through its own Toxiproxy proxy.
- **NATS JetStream** through Toxiproxy. (The spec allowed Kafka too; the compose file fixes NATS.)

## Wiring

`client → ledger-api → Postgres(ledger)`; `Postgres(ledger) ← ledger-relay → broker`; `broker → totals-consumer → Postgres(totals)`.

## Configuration

Prefixes `LEDGER`, `RELAY`, `TOTALS`. Brokers as a slice (`RELAY_BROKERS=a:4222,b:4222`). Relay batch size and poll interval (`time.Duration`). Use `Validate()` on the config struct to reject a poll interval below 10 ms or a batch size above 1000, and check the error is reported together with other problems in one pass.

## Checks

Run the common checks C1 to C13 first, then these.

**L1. SIGTERM on the relay during a burst.** 500 charges/s for 30 s; SIGTERM one relay replica.

- Expected: the in-flight batch either completes (published and marked) or is rolled back; never published-but-not-marked **and** forgotten; producer flushes before the DB pool closes. Invariant holds.

**L2. Crash between publish and mark.** Kill the relay right after publish (a debug hook freezes it after publish, before commit).

- Expected: rows are published again by the other replica; the consumer deduplicates; invariant holds.

**L3. Broker partition.** Disconnect the relay from the broker for 60 s under load.

- Expected: outbox grows; API keeps accepting charges (it does not depend on the broker); relay retries with backoff and logs once per state change, not once per attempt; drains the backlog after reconnect, preserving per-card order.

**L4. Stop ordering in the combined binary.** Run the combined binary. SIGTERM under load.

- Expected: HTTP stops first, relay finishes its batch, producer flushes, DB pool closes last. Record whether explicit ordering beyond registration order (e.g. `BeforeStop` hooks) was needed, and whether getting it wrong was detectable (L4b runs the wrong order on purpose).

**L5. Consumer DB failure.** Toxiproxy `timeout` on the totals DB for 30 s.

- Expected: the consumer does not ack events it could not apply; it pauses consumption rather than spinning; it resumes after recovery; the invariant holds.

**L6. Duplicate idempotency keys under concurrency.** 50 concurrent requests with the same key.

- Expected: exactly one charge, 49 identical replays or 409s. Not a groundwork check, but it shapes the load profile.

**L7. Config validation.** Start relay with `RELAY_BATCH_SIZE=5000` and `RELAY_POLL_INTERVAL=1ms` and an unknown `RELAY_BROKER`.

- Expected: one error listing all three problems, with a "did you mean RELAY_BROKERS" hint.

## Missing-feature candidates

A way to express stop dependencies other than registration order; a backoff/retry helper that respects the app context; logging that deduplicates repeated errors; a "leader" or singleton job helper.

## Suspects to confirm

- `FromCloser` ignores the stop context: a producer `Close` that blocks on flush cannot be bounded by the per-service stop timeout from the producer's side, only abandoned. Record whether the flush was cut short.
- `app.Fail` from the relay after shutdown has begun is ignored for the exit code (see C9). A relay that fails to flush during stop must make the process exit non-zero.

## Contract with the checks

`docker-compose.yml`, `initdb/01-schema.sql` and `checks/` are fixed. Read them before writing code: they decide the binary names (`cmd/ledger-api`, `cmd/ledger-relay`, `cmd/totals-consumer`, `cmd/ledger-combined`), ports, env values, secrets and the database schema (the services use the tables in `initdb/`, they don't create their own). Beyond the spec above, the checks rely on:

- `*_ADMIN_ADDR` for every binary: the admin servers of the fault-injection contract (`harness/README.md`). Other variables the checks set: `LEDGER_DB_DSN`, `LEDGER_DB_MAX_CONNS`, `RELAY_DB_DSN`, `RELAY_BROKER_TOKEN`, `RELAY_PUBLISH_TIMEOUT`, `TOTALS_DB_DSN`, `TOTALS_BROKERS`, `TOTALS_BROKER_TOKEN`, `TOTALS_FETCH_BATCH`, `TOTALS_ACK_WAIT`, `*_DB_CONNECT_TIMEOUT`.
- `POST /debug/crash-after-publish` on a relay's admin port answers 202 and arms L2: after the next batch is published and before it is marked sent, the relay logs `debug: batch published, freezing before marking it sent` and freezes until it is killed.
- In ledger-combined, the services are registered with these names, so the `stopping` log lines read in this order: `api`, `relay`, `nats-producer`, `ledger-db`, `admin` (debug services are named `debug-*`). `LEDGER_DEBUG_WRONG_ORDER=true` (with `LEDGER_DEBUG_FAULTS=true`) registers them in a wrong order for L4b.
- The consumer records per-card order violations in `order_violations`; the checks require it to be empty.
- Quick runs: `GWT_REPEAT=n` (runs of each scenario check, default 3), `GWT_KEEP=1` leaves the stack up.
