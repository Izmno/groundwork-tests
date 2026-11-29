# Thumbnailer

Scenario 2 from the Tests page: an upload API, a queue, a worker pool and object storage. It tests at-least-once processing, poison messages, worker crashes and shutdown in the middle of a job.

```text
client -> upload-api -> {MinIO, Postgres, NATS}      (all through Toxiproxy)
NATS -> thumb-worker x1..3 -> {MinIO, Postgres}
```

- `upload-api` (prefix `UPLOAD`): `POST /images` (multipart field `file`, JPEG or PNG, max 20 MB) stores `originals/{id}`, inserts a `pending` row, publishes the job and answers `202 {"id": ...}`. If JetStream does not acknowledge the job within `UPLOAD_PUBLISH_TIMEOUT` it answers 503 and removes the row and the original. `GET /images/{id}` returns the status and, when ready, the thumbnail URLs.
- `thumb-worker` (prefix `THUMB`): pulls from the `THUMBS` stream (work-queue retention, AckWait 30s, MaxDeliver 5), renders 128, 512 and 1024 px WebP thumbnails to `thumbs/{id}/{size}.webp`, marks the row `ready` and only then acks. A job that fails 5 times goes to `THUMBS_DLQ` and the row becomes `failed` with a reason. Admin port: `/healthz`, `/readyz`, `/metrics`.
- Shared settings use absolute names: `DATABASE_URL`, `NATS_URL`, `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` (secrets come from `*_FILE` in Compose). See `cmd/*/CONFIG.md`.

Choices:

- **Queue:** NATS JetStream, as the plan suggests. Dead-lettering is done by the worker on the last attempt (publish to `thumbs.dlq`, mark the row, `Term`) rather than by listening to max-delivery advisories.
- **Object storage:** MinIO, built from Go source by `scenario.mk` (`make build` picks it up). `mirror.gcr.io` has no MinIO image, quay.io is blocked from the agent sandbox, and Docker Hub no longer serves `minio/minio`.
- **Simulated work:** `THUMB_EXTRA_WORK` (2s in Compose) stands in for the 1 to 4 s of CPU a real photo takes, so jobs stay in flight long enough to signal a worker mid-job.
- **Decoder panic:** Go's image decoders return errors on corrupt input instead of panicking, so with `THUMB_DEBUG_FAULTS=true` an upload containing `GWT-POISON-PANIC` makes the worker's decode step panic. T3 also uploads a plain corrupt JPEG that fails with a decode error.
- `thumb-worker-2` and `thumb-worker-3` are in the Compose profile `scale`, so the common checks run against one worker and the T checks start the others.

```bash
make build S=thumbnailer
make check S=thumbnailer                  # about 25 minutes
make check S=thumbnailer RUN='TestT3'     # one scenario check
```
