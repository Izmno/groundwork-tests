## Extra-code ledger

Non-business code in `cmd/price-board` (1,283 lines in total). The fault-injection contract (`harness/faults`) and the test fixture `cmd/partner-fake` are not counted.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `infra.go` | `httpServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `Shutdown` in Stop, `ErrorLog` to slog (same as the canary's) | 33 | groundwork (`app` or an `apphttp` module) |
| `main.go` | `/healthz` and `/readyz` from `app.State()` | 11 | groundwork |
| `main.go` | Applying config-driven options (`logger`, timeouts, drain delay) to the App that `app.Main` built | 9 | groundwork (API change) |
| `main.go` | JSON `slog` logger from `PRICE_LOG_LEVEL` | 2 | groundwork or service |
| `refresh.go` | Interval scheduler: ticker, manual trigger channel, no-overlap flag, skip log, wait for the in-flight run on stop (`Loop`, `tick`, `Trigger`) | 45 | groundwork (`app.Every` / scheduled-job service) |
| `refresh.go` | Polling `a.State() >= StateDraining` between pages so a job stops at shutdown request instead of after the drain delay | 4 | groundwork (a "shutdown requested" context or channel for services) |
| `snapshot.go` | Time-of-day scheduler: compute next run in a zone, timer, manual trigger that runs on the scheduler goroutine and waits (`Loop`, `Trigger`) | 38 | groundwork (`app.Daily` / cron-ish service) |
| `config.go` | `TimeOfDay` type, `parseTimeOfDay`, `parseLocation`, `Next` | 40 | groundwork (`conf` built-in decoders for `*time.Location`; a time-of-day type is borderline) |
| `main.go` | `_ "time/tzdata"` so `PRICE_TZ` works in an image without zoneinfo | 1 | service (worth a line in conf's docs if conf gains a Location decoder) |
| `secret.go` | `rotatingSecret`: stat the `_FILE` path, re-read on change, keep the old value on error | 55 | groundwork (`conf` secret reload) |
| `main.go` | `os.Getenv("PRICE_PARTNER_KEY_FILE")` to learn the path conf already consumed | 3 | groundwork (conf should expose the source path, or own the reload) |
| `store.go` | Redis lock with TTL: SET NX, Lua renew and compare-and-delete release | 45 | integration module (Redis) |
| `refresh.go` | Lock renewal goroutine that aborts the run when the lock is lost | 22 | integration module (Redis) |
| `refresh.go` | Per-page retry with exponential backoff, jitter and per-attempt timeout | 35 | integration module or a small `retry` helper |
| `store.go` | Circuit breaker on the Redis read path (3 failures, 1s open) | 15 | service (or a resilience helper) |
| `infra.go` | Rate-limited error logger (one line per kind per interval, with suppressed count) | 28 | groundwork (an `slog` handler wrapper) |
| `infra.go` | Hand-written Prometheus text `/metrics` (age gauge, counters) | 52 | integration module (metrics) |
| `infra.go` | Freshness tracker polling the last refresh time for the age gauge | 37 | service |
| `store.go` + `snapshot.go` | `storeService` and `pgService`: wrap the clients so Start pings (non-fatal) and Stop closes | 40 | groundwork (`app.FromCloser` with a start check would cover most of it) |
| `snapshot.go` | Masking the pgx DSN parse error | 3 | service (unnecessary: pgx already redacts the password; kept as defence) |

Rough split: about 155 lines belong in groundwork itself (scheduling, secret reload, health, server adapter, rate-limited logging), about 155 in integration modules (Redis lock, retry, metrics), and the rest is service code.

Dependencies added: `github.com/redis/go-redis/v9` (Redis client), `github.com/jackc/pgx/v5` (Postgres pool and COPY for the snapshot), `github.com/hashicorp/golang-lru/v2` (the in-process fallback cache). Metrics were written by hand instead of pulling in the Prometheus client, to keep the binary small.
