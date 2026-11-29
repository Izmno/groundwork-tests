## Extra-code ledger

Non-business code written for the four binaries. The fault-injection contract (`harness/faults`) and the checks are test scaffolding and not counted. Line counts are approximate (code plus doc comments, from `wc -l` of the relevant blocks).

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/platform/http.go` | `HTTPServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `Shutdown` in Stop, `ErrorLog` to slog, `BaseContext` without cancel | 50 | groundwork (`app` or an `apphttp` module); second scenario to write it after the canary |
| `internal/platform/http.go` | `AdminMux`: `/healthz`, `/readyz` from `app.State()` plus named dependency checks with a 1s budget | 30 | groundwork |
| `internal/platform/setup.go` | `Lifecycle` config struct (log level, start/stop timeout, drain delay) and applying it to the App that `app.Main` built before config existed | 34 | groundwork (API change: config-aware `Main`, or setters) |
| `internal/platform/pg.go` | pgx pool as a Service: open, ping with retry until a connect timeout, `Close` bounded by the stop context on a goroutine (pgxpool.Close has no context), DSN errors scrubbed | 81 | integration module (`groundwork/pgx`) |
| `internal/platform/retry.go` | `Backoff` (exponential, full jitter), `Sleep(ctx, d)`, `Retry(ctx, ...)` | 50 | groundwork (a small `retry` package that honours the app context) |
| `internal/platform/retry.go` | `StateLogger`: log a failing dependency once when it starts failing and once on recovery with attempt count and downtime | 58 | groundwork (logging helper) |
| `internal/platform/nats.go` | NATS connect options (reconnect forever, no reconnect buffer, retry on failed connect, disconnect/reconnect logging), shared `Broker` config, stream config | 64 | integration module (`groundwork/nats`), stream config stays in the service |
| `internal/relay/relay.go` | Shutdown-aware batch context: in-flight batch survives cancellation for `FinishTimeout`, then rolls back (`WithoutCancel` + `AfterFunc` + timer) | 12 | groundwork ("finish current unit of work" helper for `RunFunc`) |
| `internal/relay/relay.go` | `Producer.Close`: wait for outstanding async acks, then close the connection, wrapped in `app.FromCloser` | 15 | integration module; needs a context-aware closer in groundwork |
| `cmd/ledger-relay/main.go`, `cmd/totals-consumer/main.go` | Connecting NATS in `main` before `Run` so `FromCloser` gets an open closer; `closerFunc` adapter for `nc.Close` (no error return); readiness check for `nc.IsConnected` | 15 | groundwork (`FromCloseFunc`, `FromContextCloser`) |
| `cmd/*/main.go` (4 binaries) | Registration order planned by hand as the reverse of the desired stop order, with a comment each time | 4 × 5 | groundwork (explicit stop dependencies, or at least a log of the planned stop order) |
| `internal/relay/relay.go` | Relay loop scaffolding (`Run`: poll, backoff, state logging, shutdown handling) around the business batch | 35 | service (the leader/singleton question did not come up: SKIP LOCKED plus a per-card head-of-line rule lets both replicas run) |
| `internal/totals/consumer.go` | Consumer loop scaffolding: ensure stream/consumer with retry, fetch, retry the same batch with backoff while keeping it in progress | 60 | service, with `retry` and `StateLogger` from groundwork it would halve |

Total non-business code: about 520 lines across four binaries, of which about 380 lines are candidates for groundwork or an integration module.
