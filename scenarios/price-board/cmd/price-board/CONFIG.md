| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `PRICE_HTTP_ADDR` | `string` |  |  | `:8080` | Public API listen address |
| `PRICE_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (metrics, health, readiness, jobs, debug) |
| `PRICE_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `PRICE_REPLICA` | `string` |  |  | `price-board` | Replica name, used as the lock owner |
| `PRICE_REDIS_ADDR` | `string` | yes |  |  | Redis host:port |
| `PRICE_REDIS_TIMEOUT` | `time.Duration` |  |  | `50ms` | Read timeout for Redis on the request path |
| `PRICE_POSTGRES_DSN` | `string` | yes | yes |  | Postgres connection string for the snapshot job |
| `PRICE_REFRESH_INTERVAL` | `time.Duration` |  |  | `2m` | Interval between refresh runs |
| `PRICE_REFRESH_TIMEOUT` | `time.Duration` |  |  | `5m` | Upper bound for one refresh run |
| `PRICE_PAGE_TIMEOUT` | `time.Duration` |  |  | `9s` | Timeout for one partner page request |
| `PRICE_PAGE_ATTEMPTS` | `int` |  |  | `3` | Attempts per partner page |
| `PRICE_RETRY_BACKOFF` | `time.Duration` |  |  | `500ms` | Initial backoff between page attempts (doubles each time) |
| `PRICE_LOCK_TTL` | `time.Duration` |  |  | `30s` | TTL of the Redis refresh lock; renewed while a refresh runs |
| `PRICE_DATA_TTL` | `time.Duration` |  |  | `15m` | TTL of station entries in Redis |
| `PRICE_STALE_AFTER` | `time.Duration` |  |  | `10m` | Data older than this is served with X-Stale: true |
| `PRICE_SNAPSHOT_AT` | `main.TimeOfDay` |  |  | `02:00` | Local time of day (HH:MM) of the nightly snapshot |
| `PRICE_TZ` | `*time.Location` |  |  | `Europe/Brussels` | IANA time zone for SnapshotAt |
| `PRICE_PARTNER_URL` | `url.URL` | yes |  |  | Base URL of the partner price API |
| `PRICE_PARTNER_KEY` | `string` | yes | yes |  | Partner API key. Use PRICE_PARTNER_KEY_FILE so it can rotate |
| `PRICE_LRU_SIZE` | `int` |  |  | `10000` | Entries kept in the in-process fallback cache |
| `PRICE_ERROR_LOG_INTERVAL` | `time.Duration` |  |  | `5s` | Minimum interval between repeated error logs of the same kind |
| `PRICE_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `PRICE_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `PRICE_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `PRICE_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `PRICE_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `PRICE_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `PRICE_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `PRICE_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `PRICE_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `PRICE_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
