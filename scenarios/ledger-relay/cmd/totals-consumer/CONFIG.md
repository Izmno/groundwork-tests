| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `TOTALS_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `TOTALS_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `TOTALS_DB_DSN` | `string` | yes | yes |  | Postgres connection string |
| `TOTALS_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `5s` | Timeout for opening one connection, and for the startup ping |
| `TOTALS_DB_MAX_CONNS` | `int32` |  |  | `20` | Maximum pool size |
| `TOTALS_BROKERS` | `[]string` | yes |  |  | NATS servers as host:port, comma-separated |
| `TOTALS_BROKER_TOKEN` | `string` |  | yes |  | NATS auth token |
| `TOTALS_DURABLE` | `string` |  |  | `totals` | JetStream durable consumer name |
| `TOTALS_ACK_WAIT` | `time.Duration` |  |  | `30s` | Redelivery delay for an unacknowledged event |
| `TOTALS_FETCH_BATCH` | `int` |  |  | `100` | Events fetched at once (also the max ack pending, which keeps redeliveries in order) |
| `TOTALS_APPLY_TIMEOUT` | `time.Duration` |  |  | `2s` | Timeout for applying one event to the database |
| `TOTALS_BACKOFF_MAX` | `time.Duration` |  |  | `5s` | Longest pause between attempts to apply an event while the database fails |
| `TOTALS_LOG_LEVEL` | `slog.Level` |  |  |  | Log level (debug, info, warn, error) |
| `TOTALS_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none) |
| `TOTALS_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `TOTALS_DRAIN_DELAY` | `time.Duration` |  |  |  | Wait between the shutdown request and stopping services, while /readyz reports 503 |
| `TOTALS_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `TOTALS_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `TOTALS_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `TOTALS_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `TOTALS_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `TOTALS_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `TOTALS_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
