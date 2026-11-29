## Bugs

Known bugs from the canary run (`runs/2026-11-29-canary.md`) are not repeated here; the common-check results above show which of them this scenario hits again (C5, C8, C9, C10, C13). Two of them matter more here than in the canary:

- **C13 would silently kill both schedulers.** price-board's refresh and snapshot schedulers are `RunFunc` workers. With `PRICE_START_TIMEOUT` set to anything, both are canceled right after startup and nothing is logged: the replica keeps serving from Redis until the data expires 15 minutes later, then answers 404 for every station. The service avoids it only by leaving the start timeout at 0.
- **C8 hides a dead scheduler.** If the refresh loop returned early, the replica would stay ready with no refresh. Data ages but readiness never changes; only the `price_data_age_seconds` gauge shows it.

New in this run:

1. **The generated `.env.example` does not run (C4 b).** `conf.DotEnv` writes `NAME=` for every optional variable without a default. `conf` then treats the empty value as set and fails to parse it for non-string types. Copying `.env.example` and filling in only the required values fails with 7 problems (`PRICE_LOG_LEVEL`, `PRICE_START_TIMEOUT`, `PRICE_DEBUG_*`), for example `cannot parse "" as time.Duration`. Minimal reproduction:

   ```go
   type C struct{ Level slog.Level; Wait time.Duration }
   out, _ := conf.DotEnv[C](conf.Prefix("X"))          // "X_LEVEL=\n" and "X_WAIT=\n"
   env := parseDotEnv(out)                             // {"X_LEVEL": "", "X_WAIT": ""}
   _, err := conf.Load[C](conf.Prefix("X"), conf.FromMap(env)) // 2 problems
   ```

   Either `DotEnv` should comment out variables with no default (`# X_WAIT=`), or an empty value for a non-string field should count as unset.

## Missing features

- **A scheduled-job service (B1, B2).** Both jobs needed the same scaffolding: a loop on a ticker or a time-of-day timer, a manual trigger, a no-overlap guard with a log line for skipped ticks, and waiting for the in-flight run on Stop (83 lines). Proposal:

  ```go
  a.Add(app.Every("refresh", 2*time.Minute, refresh, app.RunAtStart(), app.SkipIfRunning()))
  a.Add(app.Daily("snapshot", app.TimeOfDay(2, 0), loc, snapshot))
  job.Trigger() // run now, on the job's goroutine
  ```

- **Tell services that shutdown has begun (B1).** Service contexts are canceled only after the drain delay, and `BeforeStop` hooks also run after it. A job that should stop at the next page boundary as soon as SIGTERM arrives (so the lock is released and another replica takes over while this one still serves traffic) has to poll `a.State() >= app.StateDraining`. Proposal: `app.ShuttingDown(ctx) <-chan struct{}` on the service context, closed when shutdown is requested, before the drain.
- **Secret reload for `_FILE` (B5).** `conf` reads `NAME_FILE` once at `Load` and does not expose the path it read, so rotation needed a 55-line re-reader plus `os.Getenv("PRICE_PARTNER_KEY_FILE")` behind conf's back. Proposal: a `conf.Secret` field type (or `conf:"secret,reload"`) whose `Get()` re-reads the file when it changes, or at least `Binding.File` in `conf.Inspect` so the service can find the path.
- **Built-in `*time.Location` decoder (B6).** It is one `time.LoadLocation` call, but every service that schedules in local time needs it, and it needs `time/tzdata` in scratch or Alpine images. A time-of-day type is more debatable.
- **Rate-limited error logging (B3).** Without it a 2-minute Redis outage at 1,000 rps would have logged about 120,000 identical lines. The service's 28-line limiter brought that to 72 lines with a `suppressed` count. A `slog.Handler` wrapper keyed on message would serve every service.
- **Dependency checks in readiness.** As in the canary: `/readyz` from `app.State()` is written by hand. Here the interesting part was choosing **not** to include Redis in readiness; a readiness helper should make "degraded but serving" expressible (for example checks that only report, versus checks that gate).
- **Total shutdown budget (S2, C11).** price-board registers 7 services; with the default 15s stop timeout and a 5s drain the worst case is 110s against a 30s grace period. The real services stop in milliseconds, so this only bites when a dependency hangs, which is exactly when it matters.

## Friction

- `CONFIG.md` and `.env.example` do not mention that secret fields also accept `NAME_FILE`. The partner key's description had to say it by hand.
- Custom types appear in `CONFIG.md` by their Go name (`main.TimeOfDay`), which means nothing to an operator. A way to give a decoder a display name or format hint (`HH:MM`) would help.
- `app.Main` builds the App before config is loaded, so timeouts, drain delay and the logger are applied with `opt(a)` (same as the canary).
- Registration order is the only way to express stop order. price-board needs schedulers to stop before the Redis client (to release their locks) and the admin server to stop last, so the `Add` calls are ordered with a comment explaining why.
- `app.Logger(ctx)` exists, but there is no way to get the app's logger outside a service context, so the logger is threaded through constructors as well.

## Repeat runs

The scenario checks (B0 to B8, C4 b, S1, S2) ran three times: once one by one while building the checks, once as a batch, and once inside the full run above. The common checks ran once; they target groundwork and match the canary run.

- **B3** passed in two of three runs. In the batch run 5 of 113,334 requests during the outage got a 503: most likely stations whose warm-up read hit a Redis timeout, so they never reached that replica's LRU. That is the documented behaviour (the LRU only holds what was read), not a groundwork issue.
- **B4** is marked Fail in the full run because of a bug in the check: the refresh completed, but the check expected the age gauge to stay near its old value, while the service counts age from the start of the last complete refresh (49 s run, 50 s age). The check was fixed after the run and B4 then passed three times in a row (the refresh failed as a whole each time, after 26 to 41 s, with the age gauge growing). With 30% errors and 10% timeouts, 3 attempts per page are too few for 30 pages to all succeed; that is service tuning.
- Every other scenario check gave the same status in all three runs.
