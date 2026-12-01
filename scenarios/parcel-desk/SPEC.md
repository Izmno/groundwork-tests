# Scenario 1: Parcel Desk

One HTTP API on Postgres. The simplest scenario, and the baseline for graceful HTTP shutdown. Read `SPEC-COMMON.md` at the repo root first.

## Use case

A small courier company tracks parcels. Depot staff register parcels and scan them at each hop; customers look up their parcel by tracking code; the finance team downloads a CSV export of every parcel delivered in a month.

## Requirements

- `POST /parcels` creates a parcel (sender, recipient, weight in grams, destination postcode) and returns a tracking code like `PD-7K3Q-92XM`. Weight must be 1 to 30000 g, postcode must be 4 digits. Respond 422 with field errors otherwise.
- `POST /parcels/{code}/scans` appends a scan event (`depot`, `status` in `received|in_transit|out_for_delivery|delivered|returned`). Status transitions are validated; `delivered` is terminal.
- `GET /parcels/{code}` returns the parcel with its full scan history, in under 50 ms p99 at 200 rps.
- `GET /exports/delivered?month=2026-10` **streams** a CSV of every delivered parcel in that month. With seed data this is about 2 million rows and takes 30 to 60 s to stream. It must not buffer the whole file in memory.
- `GET /healthz` (liveness) and `GET /readyz` (readiness) for the orchestrator.
- Every request is logged as one JSON line with method, path, status, duration, request ID.

## Services

- **parcel-api**: one Go binary. Services registered in this order: Postgres pool, migrations (as a `BeforeStart` hook or a service), HTTP server, a small `RunFunc` that refreshes a materialized view of daily counts every 60 s.

## Backing pieces

- **Postgres 16**, reached through Toxiproxy. Tables `parcels`, `scans`. Seed script inserts 2M delivered parcels for October 2026.

## Wiring

`load → parcel-api :8080 → toxiproxy :15432 → postgres :5432`

## Configuration (prefix `PARCEL`)

- `PARCEL_HTTP_ADDR` (default `:8080`), `PARCEL_HTTP_READ_HEADER_TIMEOUT`, `PARCEL_HTTP_WRITE_TIMEOUT` (must be long enough for the export, which is itself a finding to discuss)
- `PARCEL_DB_URL` required, secret, also via `PARCEL_DB_URL_FILE`
- `PARCEL_DB_MAX_CONNS` (default 20), `PARCEL_DB_CONNECT_TIMEOUT`
- `PARCEL_LOG_LEVEL` (slog.Level), `PARCEL_LOG_FORMAT` (`json|text`)
- `PARCEL_DRAIN_DELAY` (default 5s), `PARCEL_STOP_TIMEOUT` (default 20s)
- Use `conf.Strict()`.

## Checks

Run the common checks C1 to C13 first, then these.

**P1. SIGTERM mid request stream.** 200 rps on lookups and creates. Send SIGTERM.

- Expected: `/readyz` turns 503 within 250 ms of the signal; for the drain delay, new requests are still served; then the listener closes; every request accepted before the listener closed gets a full response; the load generator sees **zero** connection resets or 5xx; exit 0 within drain + stop timeout.

**P2. SIGTERM during a long export.** Start the CSV export, wait 10 s, send SIGTERM.

- Expected for a mature app: one of two documented behaviours, chosen by config: (a) the export finishes if it fits in the stop budget, or (b) the stream is cut cleanly and the log says how many rows were sent and why. Never a silently truncated CSV that looks complete. The export query's DB connection is released before the pool closes.
- Watch: does stopping the pool before the HTTP server (wrong registration order) deadlock or panic? How easy was it to get the order right?

**P3. Database down at startup.** Stop Postgres, start parcel-api.

- Expected: the service retries the connection with backoff for a configured time, logs each attempt at a sensible level, stays not-ready, and either connects when Postgres returns or exits non-zero after the limit. SIGTERM during the retry exits promptly (see C5).

**P4. Database fails during a long request.** During the export, use Toxiproxy `reset_peer` on the DB link.

- Expected: the export ends with a logged error including request ID and rows sent; the response is terminated so the client can tell it failed (no clean EOF); the process keeps running; the pool recovers when the link comes back; `/readyz` reflects DB health if the service chose to tie readiness to it.

**P5. Database latency.** Add 2 s latency on the DB link for 60 s under load.

- Expected: per-request DB timeouts fire (no request hangs longer than its budget); 503 or 504 with a clear body; no goroutine pile-up (check goroutine count before, during, after); full recovery within 5 s after latency is removed.

**P6. DB pool exhaustion.** Set `PARCEL_DB_MAX_CONNS=2`, run 5 concurrent exports plus lookup load.

- Expected: lookups fail fast or queue with a bounded wait instead of hanging; this is logged; nothing deadlocks on shutdown.

**P7. Load test.** Ramp to 1000 rps of mixed traffic for 5 minutes.

- Expected: record latency percentiles, memory, goroutines. Not a groundwork test as such, but note any lifecycle code on the hot path (e.g. `app.Logger(ctx)` lookups).

## What we expect the agent to have to write (missing-feature candidates)

Record whether each of these was needed and how big it was: an `http.Server` service with `Shutdown` on stop; `/healthz` and `/readyz` handlers wired to `app.State()`; request logging middleware with request IDs; a panic-recovery middleware that logs through `slog`; a DB connection retry loop; logger construction from `LOG_LEVEL`/`LOG_FORMAT`.

## Suspects to confirm

- `WithDrainDelay` uses a plain timer that cannot be interrupted: canceling the `Run` context during the drain does nothing until it elapses.
- There is no built-in way for a handler to know the app is draining except polling `app.State()`; long-running handlers (the export) have no shutdown signal other than the request context, which `http.Server.Shutdown` does not cancel.

## Contract with the checks

`docker-compose.yml` and `checks/` are fixed. Read both before writing code: they decide the binary name (`cmd/parcel-api`), ports, env values and secrets. Beyond the spec above, the checks rely on:

- `PARCEL_ADMIN_ADDR`: the admin server of the fault-injection contract (`harness/README.md`).
- `PARCEL_DB_CONNECT_RETRY`: how long startup keeps retrying the database (P3).
- `PARCEL_EXPORT_ON_SHUTDOWN`: P2's choice between behaviour (a) `finish` and (b) `cut`.
- `PARCEL_DEBUG_POOL_FIRST=true` (with `PARCEL_DEBUG_FAULTS=true`): register the pool so it stops before the HTTP server, to observe the wrong order in P2.
- The checks load `db/seed.sql` after parcel-api has applied its migrations, so the migrations must create the tables the seed expects. Read the seed for the schema.
- The export checks read the CSV at 4 MB/s, so an export takes about 45 seconds.
- Quick runs: `GWT_REPEAT=n` (runs of P1 to P6, default 3), `GWT_P7=0` skips the load test, `GWT_KEEP=1` leaves the stack up.
