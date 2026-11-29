## Extra-code ledger

Non-business code in the two services. The fault-injection contract (`harness/faults`) is test scaffolding and not counted. Line counts include comments.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/platform/platform.go` `Setup` | JSON logger from `LOG_LEVEL`, set as default, plus applying config-driven `WithStartTimeout`/`WithStopTimeout`/`WithDrainDelay`/`WithLogger` to the App that `app.Main` already built | 16 | groundwork (API change, same as canary) |
| `internal/platform/platform.go` `Lifecycle` | The three lifecycle config fields every service repeats | 5 | groundwork (`app.Config` struct ready to embed) |
| `internal/platform/platform.go` `HTTPServer` | `http.Server` as a Service: listen in Start, Serve on a goroutine with `app.Fail`, Shutdown in Stop, `ErrorLog` to slog, `BaseContext` detached from the start context (C13 workaround) | 38 | groundwork (`app` or `apphttp`) |
| `internal/platform/platform.go` `Health` | `/healthz`, `/readyz` from `app.State()` plus named dependency checks with a shared 1s timeout | 30 | groundwork |
| `internal/platform/platform.go` `Retry` | Wait for a dependency in Start with capped backoff and a total limit | 22 | groundwork (helper) or service |
| `internal/platform/deps.go` `DB` | pgx pool as a Service: connect with retry, schema under an advisory lock, Close in Stop, Ping for readiness, keep the DSN out of errors | 55 | integration module (`groundwork/pgx`) |
| `internal/platform/deps.go` `Store` | MinIO client as a Service: create the bucket with retry, Ping | 45 | integration module or service |
| `internal/platform/deps.go` `Queue` | NATS connection + JetStream as a Service: connect with retry, reconnect/disconnect logging, fast ping to detect a frozen server, ensure streams, Flush+Close in Stop, readiness | 80 | integration module (`groundwork/nats`) |
| `internal/platform/deps.go` `Deps` | Shared dependency config with absolute names | 12 | service |
| `internal/platform/pool.go` `Pool` | Bounded pull-consumer pool as a Service with two-phase stop: close intake, wait for in-flight jobs until 2s before the Stop deadline, then cancel a separate job context so jobs nack; fetch only as many messages as free slots (no prefetch); liveness flag for readiness; start context detached (C13) | 188 | groundwork (generic "consumer loop" service with intake/hard phases) + integration (JetStream fetch) |
| `cmd/thumb-worker/main.go` `handle`, `heartbeat`, `safeProcess` | Per-job ack/nack/term policy, AckWait heartbeat, per-job panic recovery with stack | 85 | service (policy); per-job panic recovery could be a groundwork helper (`app.Recover`) |
| `cmd/thumb-worker/main.go` `metrics` | Hand-written Prometheus text for job counters, queue depth, goroutines and heap | 30 | integration module (metrics) or service |
| `cmd/thumb-worker/main.go` lifecycle fields | Repeating `StartTimeout`/`StopTimeout`/`DrainDelay` because an embedded struct cannot have a per-binary default (25s here) | 6 | groundwork (`conf` default override, or `app.Config`) |

Dependencies beyond groundwork, each needed by the scenario itself:

- `github.com/jackc/pgx/v5`: Postgres driver and pool for the `images` table.
- `github.com/nats-io/nats.go` (`jetstream`): the queue (stream `THUMBS`, work-queue retention, AckWait 30s, MaxDeliver 5) and the dead-letter stream.
- `github.com/minio/minio-go/v7`: S3 client for originals and thumbnails.
- `github.com/HugoSmits86/nativewebp`: pure-Go WebP encoder (the standard library and `x/image` only decode WebP; cgo encoders do not fit the static-binary images).
- `golang.org/x/image`: `draw` for resizing; `webp` decoder in the checks to verify thumbnails.
