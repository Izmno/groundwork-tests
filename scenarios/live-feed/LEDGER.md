## Extra-code ledger

Non-business code in `cmd/feed-publisher`, `cmd/feed-gateway` and `internal/svc`. The fault-injection contract (`harness/faults`) is test scaffolding and not counted. Business code (event validation, sequence assignment, fan-out, replay) is not listed.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/svc/svc.go` | `HTTPServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `Shutdown` in Stop, `Close` when Shutdown runs out of time, `ErrorLog` to slog, a `BeforeShutdown` hook | 50 | groundwork (`app` or an `apphttp` module) |
| `internal/svc/svc.go` | `WatchDraining`: polls `app.State()` every 50ms and closes a channel when the app leaves running, so handlers can refuse new streams and readiness can fail | 40 | groundwork (`app.Draining(ctx) <-chan struct{}` or an `OnDrain` hook) |
| `internal/svc/svc.go` | `Apply`: applying config-driven options to the App that `app.Main` already built | 6 | groundwork (API change) |
| `internal/svc/svc.go` | JSON logger from `LOG_LEVEL`, `Healthz` | 8 | groundwork or service |
| `cmd/feed-gateway/stream.go` | `endStreams`: on Stop, send `event: reconnect` with a jittered `retry:` to every stream, spread over a window capped to 3/4 of the stop deadline, then wait for the handlers | 40 | groundwork integration (`apphttp` "long-lived connection" support: a registry plus a spread close) |
| `cmd/feed-gateway/stream.go` | Connection limit with 503 + `Retry-After`, open-stream counter, handler WaitGroup | 18 | integration (`apphttp` connection tracking and limit) |
| `cmd/feed-gateway/stream.go` | Readiness with `draining` and `saturated` states on top of `app.State()` | 15 | groundwork (readiness states beyond the lifecycle) |
| `cmd/feed-gateway/stream.go` | Per-write deadline with `http.ResponseController` and slow-client drop logging | 14 | service |
| `cmd/feed-gateway/stream.go` | `/stats` with RSS from `/proc`, heap and stack in use, counters | 35 | integration (metrics); service for the counters |
| `cmd/feed-gateway/hub.go` | Hub as a Service: subscribe in Start and wait for the confirmation, run loop on its own goroutine, Stop cancels and waits | 33 | service (a Redis integration module could provide a pub/sub service) |
| `cmd/feed-gateway/hub.go` | Reconnect loop: log only the lost/restored transitions, exponential backoff, backfill every match from the stream after resubscribing | 36 | integration (Redis module) or service |
| `cmd/feed-gateway/main.go` | `redisService` adapter (client, ping in Start, Close in Stop) | 19 | integration (Redis module) |
| `cmd/feed-publisher/main.go` | `pgService` adapter (pool, ping in Start, Close in Stop, error without the DSN) | 22 | integration (Postgres module) |
| `cmd/feed-publisher/main.go` | `redisService` adapter | 15 | integration (Redis module) |
| `cmd/feed-publisher/main.go` | `/readyz` from `app.State()` plus Postgres and Redis pings (both binaries have their own) | 26 | groundwork (`app.ReadinessHandler(a, checks...)`) |
| `cmd/feed-publisher/main.go` | `WithoutCancel` + timeout around the publish so a client disconnect or shutdown cannot cut it in half | 3 | service |

Total: about 380 lines of non-business code against about 600 lines of business code. The two largest items (`endStreams` and the draining watcher, 80 lines) exist only because groundwork has no way to tell long-lived handlers that shutdown started, and `http.Server.Shutdown` never ends a stream on its own.

### Dependencies

| Module | Why |
| --- | --- |
| `github.com/redis/go-redis/v9` | Redis pub/sub, streams (`XADD`, `XRANGE`) and automatic resubscription |
| `github.com/jackc/pgx/v5` | Postgres pool for the per-match sequence numbers |
| nginx 1.27 (image) | Load balancer in front of the two gateways; several worker processes, so it is not limited by the 20,000 open files per process |
