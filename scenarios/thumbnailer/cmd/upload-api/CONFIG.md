| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `UPLOAD_HTTP_ADDR` | `string` |  |  | `:8080` | API listen address |
| `UPLOAD_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, debug) |
| `UPLOAD_MAX_UPLOAD_BYTES` | `int64` |  |  | `20971520` | Largest accepted upload in bytes |
| `UPLOAD_PUBLISH_TIMEOUT` | `time.Duration` |  |  | `2s` | How long to wait for JetStream to acknowledge a job before answering 503 |
| `UPLOAD_PUBLIC_URL` | `string` |  |  | `http://localhost:19900` | Base URL of the object store for thumbnail links |
| `UPLOAD_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `UPLOAD_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `UPLOAD_STOP_TIMEOUT` | `time.Duration` |  |  | `15s` | Per-service stop timeout |
| `UPLOAD_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `DATABASE_URL` | `string` | yes | yes |  | Postgres connection URL |
| `NATS_URL` | `string` | yes |  |  | NATS server URL (JetStream enabled) |
| `S3_ENDPOINT` | `string` | yes |  |  | S3 endpoint host:port (MinIO) |
| `S3_BUCKET` | `string` |  |  | `thumbnailer` | Bucket for originals and thumbnails |
| `S3_ACCESS_KEY` | `string` | yes | yes |  | S3 access key |
| `S3_SECRET_KEY` | `string` | yes | yes |  | S3 secret key |
| `UPLOAD_DEPENDENCY_WAIT` | `time.Duration` |  |  | `60s` | How long Start waits for each dependency to become reachable |
| `UPLOAD_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `UPLOAD_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `UPLOAD_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `UPLOAD_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `UPLOAD_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `UPLOAD_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `UPLOAD_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
