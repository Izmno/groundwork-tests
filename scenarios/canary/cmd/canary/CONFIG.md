| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `CANARY_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `CANARY_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, debug) |
| `CANARY_REDIS_ADDR` | `string` | yes |  |  | Redis host:port used for the readiness check |
| `CANARY_API_TOKEN` | `string` | yes | yes |  | Bearer token required by GET /hello |
| `CANARY_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `CANARY_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `CANARY_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `CANARY_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `CANARY_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `CANARY_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `CANARY_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `CANARY_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `CANARY_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `CANARY_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `CANARY_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
