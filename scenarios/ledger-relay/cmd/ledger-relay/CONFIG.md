| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `RELAY_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `RELAY_DB_DSN` | `string` | yes | yes |  | Postgres DSN of the ledger database (outbox) |
| `RELAY_DB_MAX_CONNS` | `int` |  |  | `4` | Maximum pool connections |
| `RELAY_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `30s` | How long Start waits for the database |
| `RELAY_BROKERS` | `[]string` | yes |  |  | NATS server addresses (host:port), comma separated |
| `RELAY_BROKER_TOKEN` | `string` | yes | yes |  | NATS auth token |
| `RELAY_STREAM` | `string` |  |  | `LEDGER` | JetStream stream holding ledger events |
| `RELAY_SUBJECT` | `string` |  |  | `ledger.card` | Subject prefix; events go to <subject>.<card id> |
| `RELAY_BATCH_SIZE` | `int` |  |  | `100` | Outbox rows per batch (1 to 1000) |
| `RELAY_POLL_INTERVAL` | `time.Duration` |  |  | `100ms` | Wait between polls when the outbox is drained (at least 10ms) |
| `RELAY_PUBLISH_TIMEOUT` | `time.Duration` |  |  | `5s` | How long a batch waits for broker acks |
| `RELAY_FINISH_TIMEOUT` | `time.Duration` |  |  | `5s` | During shutdown, how long the in-flight batch may still take before it is rolled back |
| `RELAY_BACKOFF_MIN` | `time.Duration` |  |  | `100ms` | First retry wait after a failed batch |
| `RELAY_BACKOFF_MAX` | `time.Duration` |  |  | `5s` | Longest retry wait after failed batches |
| `RELAY_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `RELAY_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `RELAY_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `RELAY_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `RELAY_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `RELAY_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `RELAY_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `RELAY_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `RELAY_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `RELAY_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `RELAY_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
