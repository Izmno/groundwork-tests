## Bugs

The common checks reproduced every lifecycle bug from the canary run on both services, with the same evidence. They are described with reproductions in [runs/2026-11-29-canary.md](2026-11-29-canary.md#bugs) and not repeated here:

- C13 `WithStartTimeout` silently stops every `RunFunc` worker (canary bug 1).
- C5 SIGTERM during startup exits 2 without stopping anything (canary bug 2).
- C9 a failure during shutdown is lost and the process exits 0 (canary bug 3).
- C10 a timed-out `Start` keeps running and leaks what it opens (canary bug 4).
- C8 a `RunFunc` that returns nil leaves a zombie app (canary bug 5).

What this scenario adds is how those bugs bite a real service:

1. **C13 forced every long-lived goroutine in the scenario off the start context.** The worker pool's fetch loop and the HTTP servers keep the context passed to `Start` (they need it for `app.Fail` and `app.Logger`). With `THUMB_START_TIMEOUT` set, a loop derived from it would stop right after startup and the worker would sit `ready` with no consumer, which is exactly the outage T1 to T7 test for. The scenario uses `context.WithoutCancel(ctx)` in `HTTPServer.Start` and `Pool.Start`. Nothing in the groundwork docs tells a service author to do this; the `Service` doc says Start "must return once the service is ready to work. The work itself continues on goroutines owned by the service", which reads as if the start context is the natural parent for those goroutines.
2. **`RunFunc` keeps running after its Stop times out (suspect, confirmed by code reading).** `runner.Stop` returns `ctx.Err()` at the deadline and leaves the goroutine running; `app.Main` then exits the process, killing any job mid-write. The scenario avoided this with its own pool, which cancels jobs 2s before the Stop deadline so they nack (T1 b: 6 jobs nacked, exit 0 after 3.2s). The run therefore could not observe partial objects from this path; T2 (SIGKILL, the same effect as an exit mid-job) found no partial thumbnails because S3 PUTs are atomic and the row only becomes `ready` after all three uploads, so a killed job leaves at most an incomplete set of sizes that the redelivered job overwrites. A service writing to a non-atomic sink (a file, a multi-row update without a transaction) would be corrupted.

## Missing features

- **A consumer-loop service with two-phase stop (T1, T7).** `RunFunc` has one signal: its context is canceled on Stop. A queue consumer needs "stop fetching now, finish in-flight jobs, then cancel what is left before the deadline". The scenario wrote `internal/platform/pool.go` (188 lines) for it. Sketch:

  ```go
  app.Workers("thumb-pool", app.WorkerConfig{
      Concurrency: 8,
      // Fetch blocks until up to n jobs are available or ctx (intake) ends.
      Fetch:  func(ctx context.Context, n int) ([]Job, error),
      // Handle gets a context canceled only at the hard deadline.
      Handle: func(ctx context.Context, j Job),
      // How long before the Stop deadline in-flight jobs are canceled.
      CancelMargin: 2 * time.Second,
  })
  ```

  It should expose `InFlight()` and a readiness check (intake open, loop alive), recover panics per job, and only fetch as many jobs as there are free slots (T6: no prefetch, ack pending never above the concurrency, heap flat at about 106 MB while the backlog grew to 4950).
- **Per-job panic recovery (T3).** groundwork already has `PanicError` with a stack, but the `catch` helper is unexported, so the worker wrote its own `recover` with `debug.Stack()`. Exporting it (`app.Recover(name, fn) error`) would let a job fail with a `*PanicError` without involving `app.Go`, which shuts the whole process down.
- **Readiness that aggregates dependency checks (T4).** The canary asked for `app.ReadinessHandler(a, checks...)`. This scenario shows it needs per-check deadlines that do not trust the client: while NATS was paused, `nats.Conn.IsConnected` blocked on the connection lock, so a sequential handler hung past the probe timeout. The scenario's handler runs checks in parallel and stops waiting at 800 ms.
- **Waiting for dependencies in Start.** Each dependency service retries its first connection with backoff for up to `*_DEPENDENCY_WAIT` (60s) so the stack can start in any order. A small `app.WaitFor(ctx, name, limit, fn)` would remove 22 lines per service and log consistently.
- **A per-binary default for an embedded config struct.** Both services share a lifecycle struct, but the spec wants a 25s stop timeout on the worker and groundwork's 15s on the API. `conf` has no way to override an embedded struct's default from the parent, so the worker repeats the three fields. Either a `conf.Default("STOP_TIMEOUT", "25s")` option or an `app.Config` struct whose defaults can be set in code before `LoadInto` (which `conf` already supports) would do.
- **Total shutdown budget (C11).** Same as the canary. It matters more here: the spec sets `THUMB_STOP_TIMEOUT=25s` to fit a 30s grace period, and the pool is only one of six services, each with its own full budget.

## Friction

- **Stop order is registration order, and that order now carries meaning in three directions.** The admin server must be first (stops last, readiness stays observable), the dependencies next, the pool after them (stops before Postgres, MinIO and NATS so in-flight jobs can still ack and write), and debug services last. It worked, but nothing in the API states the intent; a reordering refactor would silently break T1.
- **Per-service stop deadlines are usable.** The pool plans its hard cancel from `ctx.Deadline()` in Stop, which works because groundwork gives each service its own deadline. Worth documenting as a supported pattern.
- **`StopTimouter` is misspelt** (`Timouter`). It is exported, so fixing it later is a breaking change.
- **Absolute names and `_FILE` worked well.** `env:"/DATABASE_URL"` in a shared struct gave both binaries the same variable, `DATABASE_URL_FILE` worked for the absolute name, and `config dotenv` lists the absolute variables next to the prefixed ones. Strict mode only checks prefixed names, so a typo such as `DATABSE_URL` is not caught; the missing required variable is reported instead, which is good enough here.
- **`required` accepts an empty `DATABASE_URL` (C2 d).** pgx then parses `""` as "connect to localhost with defaults", so the service retried Postgres for 60s instead of failing at config time. A `notempty` flag would have caught it.

## Not groundwork

Behaviour of the scenario's own design that the run surfaced, recorded so later runs can compare:

- **Ambiguous publishes during the NATS outage (T4).** 290 uploads got 503 because JetStream did not acknowledge within 2s, and the API removed their rows. Most of those publishes sat in nats.go's reconnect buffer and reached the stream after unpause; the worker skipped them because their row was gone. Nothing was lost and no 202 lacked a job, but a design without the "skip unknown rows" rule would have processed deleted uploads.
- **Readiness timeouts under a frozen dependency.** The harness probe times out after 250 ms (its interval); the scenario's readiness answers within 800 ms. During the NATS pause the timeline therefore alternates between 503 and timeouts. Both count as not ready.
