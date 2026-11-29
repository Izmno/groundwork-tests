| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `LEDGER_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `LEDGER_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `LEDGER_DB_DSN` | `string` | yes | yes |  | Postgres DSN of the ledger database |
| `LEDGER_DB_MAX_CONNS` | `int` |  |  | `24` | Maximum pool connections |
| `LEDGER_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `30s` | How long Start waits for the database |
| `LEDGER_IDEMPOTENCY_TTL` | `time.Duration` |  |  | `24h` | How long an Idempotency-Key replays its first response |
| `LEDGER_RELAY_BROKERS` | `[]string` | yes |  |  | NATS server addresses (host:port), comma separated |
| `LEDGER_RELAY_BROKER_TOKEN` | `string` | yes | yes |  | NATS auth token |
| `LEDGER_RELAY_STREAM` | `string` |  |  | `LEDGER` | JetStream stream holding ledger events |
| `LEDGER_RELAY_SUBJECT` | `string` |  |  | `ledger.card` | Subject prefix; events go to <subject>.<card id> |
| `LEDGER_RELAY_BATCH_SIZE` | `int` |  |  | `100` | Outbox rows per batch (1 to 1000) |
| `LEDGER_RELAY_POLL_INTERVAL` | `time.Duration` |  |  | `100ms` | Wait between polls when the outbox is drained (at least 10ms) |
| `LEDGER_RELAY_PUBLISH_TIMEOUT` | `time.Duration` |  |  | `5s` | How long a batch waits for broker acks |
| `LEDGER_RELAY_FINISH_TIMEOUT` | `time.Duration` |  |  | `5s` | During shutdown, how long the in-flight batch may still take before it is rolled back |
| `LEDGER_RELAY_BACKOFF_MIN` | `time.Duration` |  |  | `100ms` | First retry wait after a failed batch |
| `LEDGER_RELAY_BACKOFF_MAX` | `time.Duration` |  |  | `5s` | Longest retry wait after failed batches |
| `LEDGER_DEBUG_WRONG_ORDER` | `bool` |  |  |  | Register the DB pool last (tests only) |
| `LEDGER_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `LEDGER_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `LEDGER_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `LEDGER_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `LEDGER_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `LEDGER_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `LEDGER_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `LEDGER_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `LEDGER_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `LEDGER_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `LEDGER_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
