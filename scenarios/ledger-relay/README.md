# Ledger Relay

Scenario 3 from the Tests page: a prepaid card ledger with a transactional outbox, a relay and an idempotent consumer. Money must never be counted twice or lost.

| Binary | Prefix | Role |
| --- | --- | --- |
| `ledger-api` | `LEDGER` | `POST /cards/{id}/charges`, `POST /cards/{id}/refunds` (both need `Idempotency-Key`), `GET /cards/{id}`. Balance update and outbox row in one transaction. |
| `ledger-relay` | `RELAY` | Two replicas (`relay-1`, `relay-2`). `SELECT ... FOR UPDATE SKIP LOCKED`, publish to JetStream, mark sent, commit. Only the oldest unsent row of each card is eligible, so per-card order holds with two replicas. |
| `totals-consumer` | `TOTALS` | Applies events to `merchant_daily_totals` in its own database, deduplicated by event id, acked after commit. `GET /merchants/{id}/totals?date=`. |
| `ledger-combined` | `LEDGER` | Check L4 variant: API and relay in one binary (compose profile `combined`). |

Choices recorded for the report:

- **Broker:** NATS JetStream instead of Kafka (lighter; image on mirror.gcr.io). Publishes do not set `Nats-Msg-Id`, so the consumer's own deduplication is what L2 exercises.
- **Databases:** one Postgres server with two databases (`ledger`, `totals`), each reached through its own Toxiproxy proxy so L5 can break only the consumer's.
- **Per-card order:** only the oldest unsent row of each card is eligible for a relay batch. The consumer processes in delivery order with max ack pending equal to its fetch batch; the 2026-11-29 second run showed that this does not keep order after a broker freeze (see its report).
- **Dependencies:** `github.com/jackc/pgx/v5` (Postgres driver and pool), `github.com/nats-io/nats.go` (JetStream client). Nothing else beyond groundwork and the harness.

Run with `make check S=ledger-relay` (set `GWT_REPEAT=1` for a quick pass). Secrets in `secrets/` are test values.
