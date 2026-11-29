| Variable | Type | Required | Secret | Default | Description |
| --- | --- | --- | --- | --- | --- |
| `THUMB_ADMIN_ADDR` | `string` |  |  | `:9090` | Admin listen address (health, readiness, metrics, debug) |
| `THUMB_CONCURRENCY` | `int` |  |  |  | Jobs processed at once (0 means GOMAXPROCS) |
| `THUMB_JOB_TIMEOUT` | `time.Duration` |  |  | `30s` | Deadline for one job |
| `THUMB_ACK_WAIT` | `time.Duration` |  |  | `30s` | JetStream AckWait for the consumer |
| `THUMB_MAX_DELIVER` | `int` |  |  | `5` | Attempts before a job is dead-lettered |
| `THUMB_EXTRA_WORK` | `time.Duration` |  |  |  | Extra simulated processing time per job, standing in for large images |
| `THUMB_LOG_LEVEL` | `slog.Level` |  |  |  | Log level |
| `THUMB_START_TIMEOUT` | `time.Duration` |  |  |  | Per-service start timeout (0 means none, the groundwork default) |
| `THUMB_STOP_TIMEOUT` | `time.Duration` |  |  | `25s` | Per-service stop timeout |
| `THUMB_DRAIN_DELAY` | `time.Duration` |  |  | `0s` | Wait between the shutdown request and stopping services |
| `DATABASE_URL` | `string` | yes | yes |  | Postgres connection URL |
| `NATS_URL` | `string` | yes |  |  | NATS server URL (JetStream enabled) |
| `S3_ENDPOINT` | `string` | yes |  |  | S3 endpoint host:port (MinIO) |
| `S3_BUCKET` | `string` |  |  | `thumbnailer` | Bucket for originals and thumbnails |
| `S3_ACCESS_KEY` | `string` | yes | yes |  | S3 access key |
| `S3_SECRET_KEY` | `string` | yes | yes |  | S3 secret key |
| `THUMB_DEPENDENCY_WAIT` | `time.Duration` |  |  | `60s` | How long Start waits for each dependency to become reachable |
| `THUMB_DEBUG_FAULTS` | `bool` |  |  |  | Enable fault injection endpoints and knobs (tests only) |
| `THUMB_DEBUG_START_DELAY` | `time.Duration` |  |  |  | A debug service whose Start blocks this long, honouring its context |
| `THUMB_DEBUG_LATE_START` | `time.Duration` |  |  |  | A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR |
| `THUMB_DEBUG_LATE_ADDR` | `string` |  |  | `:9099` | Listen address opened by the late-start debug service |
| `THUMB_DEBUG_LINGER` | `time.Duration` |  |  |  | Keep the process alive this long after app.Run returns |
| `THUMB_DEBUG_SLOW_STOPS` | `int` |  |  |  | Number of debug services whose Stop is slow |
| `THUMB_DEBUG_SLOW_STOP` | `time.Duration` |  |  | `20s` | How long each slow debug service takes to stop, honouring its context |
