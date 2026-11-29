| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `LEDGER_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `LEDGER_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, stats, debug) |
| `LEDGER_DB_DSN` | `string` | yes | yes |  | Postgres DSN of the ledger database |
| `LEDGER_DB_MAX_CONNS` | `int` |  |  | `20` | Maximum pool connections |
| `LEDGER_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `30s` | How long Start waits for the database |
| `LEDGER_IDEMPOTENCY_TTL` | `time.Duration` |  |  | `24h` | How long an Idempotency-Key replays its first response |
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
