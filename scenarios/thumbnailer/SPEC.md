# Scenario 2: Thumbnailer

Upload API, queue, worker pool, object storage. Tests at-least-once processing and shutdown in the middle of a job. Read `SPEC-COMMON.md` at the repo root first.

## Use case

A photo-sharing app lets users upload images. Each upload must produce three thumbnails (128, 512, 1024 px, WebP). Users see a "processing" placeholder until all three exist.

## Requirements

- `POST /images` (multipart, max 20 MB, JPEG or PNG) stores the original in object storage under `originals/{id}`, inserts a row with status `pending`, publishes a job, and returns `202` with the image ID.
- `GET /images/{id}` returns status (`pending|processing|ready|failed`) and thumbnail URLs when ready.
- A worker consumes jobs, downloads the original, renders three sizes, uploads them to `thumbs/{id}/{size}.webp`, and marks the row `ready`.
- Processing one image takes 1 to 4 s of CPU. A 20 MB image may take up to 15 s.
- A job is **at least once**: a job is acknowledged only after the row is `ready`. Re-processing an image must be idempotent (overwrite same keys).
- A job that fails 5 times (corrupt image, decoder panic) goes to a dead-letter queue and the row becomes `failed` with a reason.
- Worker concurrency is configurable; default `GOMAXPROCS`.

## Services

- **upload-api**: HTTP server, object storage client, DB pool, queue publisher.
- **thumb-worker**: queue consumer with a worker pool, object storage client, DB pool. Exposes `/healthz`, `/readyz` and `/metrics` on a small admin port.

## Backing pieces

- **NATS JetStream**: stream `THUMBS`, work-queue retention, `AckWait` 30 s, `MaxDeliver` 5. (The spec allowed RabbitMQ too; the compose file fixes NATS.)
- **MinIO** for object storage.
- **Postgres** for the `images` table.
- All three reached through Toxiproxy.

## Wiring

`client → upload-api → {MinIO, Postgres, NATS}` and `NATS → thumb-worker → {MinIO, Postgres}`. One to three worker replicas in Compose.

## Configuration

- upload-api prefix `UPLOAD`, worker prefix `THUMB`. Shared settings use absolute names (`env:"/NATS_URL"`): `DATABASE_URL`, `NATS_URL`, `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`.
- S3 access key and secret, DB URL: `secret`, delivered via `_FILE` in Compose.
- `THUMB_CONCURRENCY`, `THUMB_JOB_TIMEOUT` (default 30 s), `THUMB_STOP_TIMEOUT` (default 25 s).

## Checks

Run the common checks C1 to C13 first, then these.

**T1. SIGTERM mid-job.** Upload 200 images at once. When 10 jobs are in progress on a worker, send SIGTERM to it.

- Expected: the worker stops pulling new jobs immediately; in-flight jobs finish if they fit the stop budget and are acked; jobs that cannot finish are **not** acked (or are explicitly nacked) so another replica gets them; after the run, every image is `ready` exactly once in the DB and no job is lost. Count: uploads = ready + failed, and failed = 0.

**T2. SIGKILL mid-job.** Same as T1 with `KILL`.

- Expected: unacked jobs are redelivered after `AckWait`; final state is identical to T1. Duplicated work is fine, lost work is not.

**T3. Poison message.** Upload a file with a valid JPEG header and a corrupt body that makes the decoder panic.

- Expected: the panic is recovered **per job**, logged with stack and image ID, the job is nacked; after 5 attempts it is dead-lettered and the row is `failed`. The worker process never restarts because of it.
- Watch: if the jobs run via `app.Go` or a bare `RunFunc`, a job panic shuts down the whole worker. Record what per-job isolation had to be built.

**T4. Queue outage.** `docker pause` NATS for 60 s under upload load, then unpause.

- Expected: upload-api returns 503 for new uploads (or buffers to a bounded outbox) and never returns 202 for a job that was not published; workers reconnect without a restart; readiness reflects the outage; nothing is lost after unpause.

**T5. Object storage slow.** 5 s latency on MinIO.

- Expected: job timeouts fire, jobs are nacked and retried, no goroutines leak, worker stays responsive to SIGTERM.

**T6. Backpressure.** Upload 5000 images in one minute with 1 worker at concurrency 2.

- Expected: worker memory stays bounded (it does not prefetch thousands of jobs); queue depth grows and is visible on `/metrics`; nothing times out in the queue just because of prefetch.

**T7. Worker scale-down during load.** Scale workers 3 → 1 during T6.

- Expected: same guarantees as T1 on each removed replica.

## Missing-feature candidates

A consumer loop service with "stop fetching, finish in-flight, then return" semantics; per-job panic recovery; a bounded worker pool tied to the app lifecycle; an admin HTTP server separate from the main one; readiness that aggregates dependency health.

## Suspects to confirm

- `RunFunc` cancels its context on Stop, which is the only shutdown signal. A consumer that wants "stop fetching now but finish in-flight jobs" needs two signals (stop intake, then hard deadline). Record how two-phase shutdown was achieved.
- Stop timeout returns an error, but the `RunFunc` goroutine keeps running after its Stop times out; with `app.Main` the process exits right away, so any job still running at that point is killed mid-write. Check MinIO for partial objects.

## Contract with the checks

`docker-compose.yml`, `scenario.mk` and `checks/` are fixed. Read them before writing code: they decide the binary names (`cmd/upload-api`, `cmd/thumb-worker`), ports, env values and secrets. Beyond the spec above, the checks rely on:

- `UPLOAD_ADMIN_ADDR`, `THUMB_ADMIN_ADDR`: the admin servers of the fault-injection contract (`harness/README.md`). `UPLOAD_HTTP_ADDR`, `UPLOAD_MAX_UPLOAD_BYTES`.
- `THUMB_EXTRA_WORK` (a duration, 2s in Compose): extra time added to every job, standing in for the CPU a real photo takes, so jobs stay in flight long enough to signal a worker mid-job.
- Poison trigger: Go's image decoders return errors on corrupt input instead of panicking. With `THUMB_DEBUG_FAULTS=true`, an upload whose bytes contain `GWT-POISON-PANIC` must make the worker's decode step panic. T3 also uploads a plain corrupt JPEG that fails with a decode error.
- Dead letters go to the subject `thumbs.dlq` (stream `THUMBS_DLQ`) and the row becomes `failed` with a reason.
- If JetStream does not acknowledge a publish in time, upload-api answers 503 and removes the row and the original.
- `thumb-worker-2` and `-3` are in the compose profile `scale`: the common checks run against one worker and the T checks start the others.
- MinIO is built from Go source by `scenario.mk`; `make build` picks it up.
