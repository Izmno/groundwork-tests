| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `GATEWAY_HTTP_ADDR` | `string` |  |  | `:8080` | Stream listen address |
| `GATEWAY_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, debug) |
| `GATEWAY_REPLICA_ID` | `string` |  |  | `gateway` | Name of this replica, sent to clients and logged |
| `GATEWAY_REDIS_ADDR` | `string` | yes |  |  | Redis host:port |
| `GATEWAY_REDIS_PASSWORD` | `string` |  | yes |  | Redis password |
| `GATEWAY_HEARTBEAT` | `time.Duration` |  |  | `15s` | Interval of the SSE heartbeat comment |
| `GATEWAY_MAX_CONNS` | `int` |  |  | `20000` | Open streams above which new streams get 503 with Retry-After |
| `GATEWAY_REPLAY_SIZE` | `int64` |  |  | `500` | Most events replayed to a client that reconnects with Last-Event-ID |
| `GATEWAY_CLIENT_BUFFER` | `int` |  |  | `256` | Events queued per client before it counts as slow and is dropped |
| `GATEWAY_WRITE_TIMEOUT` | `time.Duration` |  |  | `10s` | A write to one client that takes longer drops that client |
| `GATEWAY_CLOSE_WINDOW` | `time.Duration` |  |  | `10s` | On shutdown, streams are ended over this window to spread reconnects |
| `GATEWAY_RECONNECT_RETRY` | `time.Duration` |  |  | `1s` | Base retry hint sent with the reconnect event; each client gets up to twice this, with jitter |
| `GATEWAY_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `GATEWAY_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `GATEWAY_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `GATEWAY_DRAIN_DELAY` | `time.Duration` |  |  | `2s` | Wait between the shutdown request and stopping services; new streams get 503 meanwhile |
| `GATEWAY_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `GATEWAY_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `GATEWAY_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `GATEWAY_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `GATEWAY_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `GATEWAY_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `GATEWAY_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
