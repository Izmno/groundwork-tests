| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `PARCEL_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `PARCEL_HTTP_READ_HEADER_TIMEOUT` | `time.Duration` |  |  | `5s` | Time allowed to read request headers |
| `PARCEL_HTTP_WRITE_TIMEOUT` | `time.Duration` |  |  | `5m` | Time allowed to write a response; must cover the longest export (0 disables) |
| `PARCEL_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, vars, debug) |
| `PARCEL_DB_URL` | `string` | yes | yes |  | Postgres connection URL |
| `PARCEL_DB_MAX_CONNS` | `int32` |  |  | `20` | Maximum open connections in the pool |
| `PARCEL_DB_CONNECT_TIMEOUT` | `time.Duration` |  |  | `5s` | Timeout for one connection attempt |
| `PARCEL_DB_CONNECT_RETRY` | `time.Duration` |  |  | `60s` | How long startup keeps retrying an unreachable database before giving up |
| `PARCEL_DB_QUERY_TIMEOUT` | `time.Duration` |  |  | `1s` | Database budget for one lookup, create or scan request |
| `PARCEL_DB_ACQUIRE_TIMEOUT` | `time.Duration` |  |  | `500ms` | Longest wait for a free pool connection before answering 503 |
| `PARCEL_EXPORT_ON_SHUTDOWN` | `main.ExportMode` |  |  | `finish` | What running exports do on shutdown: finish (until the stop deadline) or cut (at once, logged) |
| `PARCEL_REFRESH_INTERVAL` | `time.Duration` |  |  | `60s` | Interval between refreshes of the daily counts view |
| `PARCEL_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `PARCEL_LOG_FORMAT` | `main.LogFormat` |  |  | `json` | Log format: json or text |
| `PARCEL_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `PARCEL_STOP_TIMEOUT` | `time.Duration` |  |  | `20s` | Per-service stop timeout |
| `PARCEL_DRAIN_DELAY` | `time.Duration` |  |  | `5s` | Wait between the shutdown request and stopping services, while readiness reports 503 |
| `PARCEL_DEBUG_POOL_FIRST` | `bool` |  |  |  | Register the API server before the pool, so the pool stops first (tests only) |
| `PARCEL_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `PARCEL_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `PARCEL_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `PARCEL_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `PARCEL_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `PARCEL_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `PARCEL_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
