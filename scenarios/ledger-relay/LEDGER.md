## Extra-code ledger

Non-business code in the re-implemented binaries (1,409 lines in total in `cmd/` and `internal/`). The fault-injection contract and the checks are not counted. Line counts are approximate.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/platform/platform.go` | `HTTPServer` adapter (listen in Start, Serve with `app.Fail`, `Shutdown` in Stop, `ErrorLog` to slog) | 40 | groundwork (`app` or an `apphttp` module); third time written |
| `internal/platform/platform.go` | `Recover` middleware: handler panic as one JSON line with the stack | 18 | groundwork (with the HTTP service) |
| `internal/platform/platform.go` | `Admin`: `/healthz`, `/readyz` from `app.State()` plus named checks | 25 | groundwork |
| `internal/platform/platform.go` | `Lifecycle` config and `Setup` applying it to the App built by `app.Main` | 25 | groundwork (config-aware `Main`) |
| `internal/platform/platform.go` | `DB` config and `Pool` service (lazy pool built in `main`, ping in Start, Close in Stop, DSN parse errors scrubbed) | 50 | integration module (`groundwork/pgx`) |
| `internal/platform/platform.go` | `Broker` config and `Connect` (retry forever, no reconnect buffer, disconnect/reconnect logs), `NATSCheck` | 45 | integration module (`groundwork/nats`) |
| `internal/platform/platform.go` | `Flapper`: log once on failure, once on recovery with attempt count | 30 | groundwork (logging helper) |
| `internal/platform/platform.go` | `Backoff`, `Sleep(ctx, d)` | 30 | groundwork (`retry`) |
| `internal/relay/relay.go` | `Validate` with hand-written variable names | 12 | groundwork (`conf` field errors) |
| `internal/relay/relay.go` | Shutdown-aware batch context (`WithoutCancel`, `AfterFunc`, timer, `RELAY_SHUTDOWN_GRACE`) | 14 | groundwork (stop-requested signal for `RunFunc`) |
| `internal/relay/relay.go` | `Producer.Close`: wait for async acks, close, wrapped in `FromCloser` | 10 | integration module; needs a context-aware closer |
| `internal/relay/relay.go` | Relay loop scaffolding (stream ensure, backoff, state logging, shutdown outcome logging) | 45 | service |
| `internal/totals/consumer.go` | Consumer loop scaffolding (setup with retry, fetch, retry-in-place with `InProgress`, stop on shutdown) | 60 | service |
| `cmd/totals-consumer/main.go` | `closer` adapter for `nats.Conn.Close()` | 4 | groundwork (`FromCloseFunc`) |
| `cmd/*/main.go` (4) | Registration order planned by hand as reverse stop order | 4 × 3 | groundwork (stop dependencies or a logged stop plan) |

About 420 lines of non-business code (first run: about 520), of which about 300 are candidates for groundwork or an integration module. The difference is mostly packaging (one `platform.go` instead of five files, no jitter, no bounded pool close), not a different need.
