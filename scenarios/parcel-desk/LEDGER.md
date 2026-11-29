## Extra-code ledger

Non-business code in `cmd/parcel-api` (1017 lines in total, about 420 of them business logic in `parcels.go`). The fault-injection contract (`harness/faults`) is test scaffolding and not counted. Line counts include comments.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `http.go` | `httpServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `ErrorLog` to slog, `BaseContext` that drops the start context's cancellation, Stop = `Shutdown` with a 1s margin carved from the stop deadline, then `Close` and wait for in-flight handlers so they release pool connections | 95 | groundwork (`apphttp` integration module) |
| `http.go` | Shutdown notification for long handlers (`RegisterOnShutdown` channel) and `Connection: close` while draining, polling `App.State()` per request | 14 | groundwork (`app` drain signal + `apphttp`) |
| `http.go` | Request logging middleware: request ID (generated or `X-Request-ID`), status/bytes capturing writer with `Unwrap` for `ResponseController`, one JSON line per request | 62 | integration module (`apphttp`) |
| `http.go` | Panic recovery middleware logging through slog with stack, passing `http.ErrAbortHandler` through | 20 | integration module (`apphttp`) |
| `http.go` | `/healthz`, `/readyz` from `App.State()` plus a pool ping that is skipped when the pool is saturated | 25 | groundwork (readiness handler with checks) + service (the check) |
| `http.go` | `/vars`: goroutines, heap, pool stats for the checks | 22 | integration module (expvar/metrics) |
| `db.go` | Postgres pool as a Service: connect retry with exponential backoff for `DB_CONNECT_RETRY`, logging each attempt | 45 | groundwork retry helper + pgx integration module |
| `db.go` | Pool Stop: `pgxpool.Close` has no context and blocks until every connection is released, so it runs on a goroutine raced against the stop deadline | 20 | pgx integration module |
| `db.go` | Migrations as a Service with a no-op Stop (a `BeforeStart` hook runs before the pool service exists), advisory lock | 27 | groundwork (ordered start hooks) / service |
| `db.go` | Materialized-view refresher: ticker loop inside a `RunFunc`, errors logged and retried | 24 | groundwork (`app.Every(name, interval, fn)`) |
| `main.go` | Applying config-driven options (`WithLogger`, timeouts, drain delay) to the App that `app.Main` created | 9 | groundwork (API change, same as canary) |
| `main.go` | Logger from `LOG_LEVEL` and `LOG_FORMAT` (json/text), including a `LogFormat` type for validation | 20 | groundwork or a small logging integration |
| `main.go` | `ExportMode` type with `UnmarshalText` to validate an enum (conf has no `oneof`) | 12 | groundwork (`conf` enum support) |
| `parcels.go` | Export stream control: cancel the query before `rows.Close`, abort with `http.ErrAbortHandler`, trailers marking completeness, cut on shutdown | 30 | service |
| `parcels.go` | Per-request DB budget and bounded pool acquire mapped to 503/504 | 35 | service |

Dependencies beyond groundwork and the standard library:

- `github.com/jackc/pgx/v5` (pgxpool): the Postgres driver and pool. Needed for any Postgres access; pgxpool gives `MaxConns`, `Acquire` with a context (bounded wait for P6) and pool stats.
