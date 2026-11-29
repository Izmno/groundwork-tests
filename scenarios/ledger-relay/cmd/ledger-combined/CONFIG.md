| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `LEDGER_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `LEDGER_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `LEDGER_DB_DSN` | `string` | yes | yes |  | Postgres connection string |
| `LEDGER_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `5s` | Timeout for opening one connection, and for the startup ping |
| `LEDGER_DB_MAX_CONNS` | `int32` |  |  | `20` | Maximum pool size |
| `LEDGER_IDEMPOTENCY_TTL` | `time.Duration` |  |  | `24h` | How long an Idempotency-Key replays its original response |
| `LEDGER_RELAY_BROKERS` | `[]string` | yes |  |  | NATS servers as host:port, comma-separated |
| `LEDGER_RELAY_BROKER_TOKEN` | `string` |  | yes |  | NATS auth token |
| `LEDGER_RELAY_POLL_INTERVAL` | `time.Duration` |  |  | `100ms` | Wait after an empty poll (minimum 10ms) |
| `LEDGER_RELAY_BATCH_SIZE` | `int` |  |  | `100` | Rows per batch (1 to 1000) |
| `LEDGER_RELAY_PUBLISH_TIMEOUT` | `time.Duration` |  |  | `5s` | How long a batch waits for broker acks |
| `LEDGER_RELAY_SHUTDOWN_GRACE` | `time.Duration` |  |  | `5s` | How long an in-flight batch may keep going after shutdown begins before it is rolled back |
| `LEDGER_RELAY_BACKOFF_MAX` | `time.Duration` |  |  | `5s` | Longest wait between failed batches |
| `LEDGER_LOG_LEVEL` | `slog.Level` |  |  |  | Log level (debug, info, warn, error) |
| `LEDGER_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none) |
| `LEDGER_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `LEDGER_DRAIN_DELAY` | `time.Duration` |  |  |  | Wait between the shutdown request and stopping services, while /readyz reports 503 |
| `LEDGER_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `LEDGER_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `LEDGER_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `LEDGER_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `LEDGER_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `LEDGER_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `LEDGER_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
| `LEDGER_DEBUG_WRONG_ORDER` | `bool` |  |  |  | Register the DB pool last (check L4b, tests only) |
