| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `PUBLISHER_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `PUBLISHER_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, debug) |
| `PUBLISHER_DATABASE_URL` | `string` | yes | yes |  | Postgres connection string (holds the sequence numbers) |
| `PUBLISHER_REDIS_ADDR` | `string` | yes |  |  | Redis host:port |
| `PUBLISHER_REDIS_PASSWORD` | `string` |  | yes |  | Redis password |
| `PUBLISHER_TOKENS` | `map[string]string` | yes | yes |  | Scorer client ID to bearer token, as id:token,id:token |
| `PUBLISHER_STREAM_LENGTH` | `int64` |  |  | `500` | Events kept per match in the Redis stream (replay window) |
| `PUBLISHER_WRITE_TIMEOUT` | `time.Duration` |  |  | `5s` | Budget for one publish (database + Redis), independent of the client connection |
| `PUBLISHER_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `PUBLISHER_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `PUBLISHER_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `PUBLISHER_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `PUBLISHER_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `PUBLISHER_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `PUBLISHER_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `PUBLISHER_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `PUBLISHER_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `PUBLISHER_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `PUBLISHER_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
