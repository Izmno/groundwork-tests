| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `TOTALS_HTTP_ADDR` | `string` |  |  | `:8080` | Totals API listen address |
| `TOTALS_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `TOTALS_DB_DSN` | `string` | yes | yes |  | Postgres DSN of the totals database |
| `TOTALS_DB_MAX_CONNS` | `int` |  |  | `8` | Maximum pool connections |
| `TOTALS_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `30s` | How long Start waits for the database |
| `TOTALS_BROKERS` | `[]string` | yes |  |  | NATS server addresses (host:port), comma separated |
| `TOTALS_BROKER_TOKEN` | `string` | yes | yes |  | NATS auth token |
| `TOTALS_STREAM` | `string` |  |  | `LEDGER` | JetStream stream holding ledger events |
| `TOTALS_SUBJECT` | `string` |  |  | `ledger.card` | Subject prefix; events go to <subject>.<card id> |
| `TOTALS_DURABLE` | `string` |  |  | `totals` | Durable JetStream consumer name |
| `TOTALS_FETCH_BATCH` | `int` |  |  | `100` | Messages per fetch; also the consumer's max ack pending, which keeps per-card order across redeliveries |
| `TOTALS_FETCH_WAIT` | `time.Duration` |  |  | `1s` | Longest wait for a fetch to fill |
| `TOTALS_ACK_WAIT` | `time.Duration` |  |  | `10s` | Broker redelivers a message not acked within this time |
| `TOTALS_APPLY_TIMEOUT` | `time.Duration` |  |  | `5s` | Bound on one database transaction |
| `TOTALS_BACKOFF_MIN` | `time.Duration` |  |  | `100ms` | First retry wait after a failed apply |
| `TOTALS_BACKOFF_MAX` | `time.Duration` |  |  | `5s` | Longest retry wait after failed applies |
| `TOTALS_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `TOTALS_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `TOTALS_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `TOTALS_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `TOTALS_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `TOTALS_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `TOTALS_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `TOTALS_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `TOTALS_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `TOTALS_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `TOTALS_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
