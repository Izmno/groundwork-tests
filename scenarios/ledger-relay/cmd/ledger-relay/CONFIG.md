| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `RELAY_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `RELAY_DB_DSN` | `string` | yes | yes |  | Postgres connection string |
| `RELAY_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `5s` | Timeout for opening one connection, and for the startup ping |
| `RELAY_DB_MAX_CONNS` | `int32` |  |  | `20` | Maximum pool size |
| `RELAY_BROKERS` | `[]string` | yes |  |  | NATS servers as host:port, comma-separated |
| `RELAY_BROKER_TOKEN` | `string` |  | yes |  | NATS auth token |
| `RELAY_POLL_INTERVAL` | `time.Duration` |  |  | `100ms` | Wait after an empty poll (minimum 10ms) |
| `RELAY_BATCH_SIZE` | `int` |  |  | `100` | Rows per batch (1 to 1000) |
| `RELAY_PUBLISH_TIMEOUT` | `time.Duration` |  |  | `5s` | How long a batch waits for broker acks |
| `RELAY_SHUTDOWN_GRACE` | `time.Duration` |  |  | `5s` | How long an in-flight batch may keep going after shutdown begins before it is rolled back |
| `RELAY_BACKOFF_MAX` | `time.Duration` |  |  | `5s` | Longest wait between failed batches |
| `RELAY_LOG_LEVEL` | `slog.Level` |  |  |  | Log level (debug, info, warn, error) |
| `RELAY_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none) |
| `RELAY_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `RELAY_DRAIN_DELAY` | `time.Duration` |  |  |  | Wait between the shutdown request and stopping services, while /readyz reports 503 |
| `RELAY_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `RELAY_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `RELAY_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `RELAY_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `RELAY_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `RELAY_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `RELAY_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
