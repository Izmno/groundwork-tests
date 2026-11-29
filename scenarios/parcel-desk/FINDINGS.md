## Bugs

Already known from the canary run ([runs/2026-11-29-canary.md](2026-11-29-canary.md)) and seen again here; not repeated in detail:

- **C5, SIGTERM during startup.** Reproduced by C5 and by P3 (c): with Postgres down, parcel-api sits in the pool's connect retry inside `Start`; SIGTERM kills it with exit 2 after about 200ms, and the admin server that already started is never stopped. The retry loop honours its context, but that context is never canceled by a signal. This is the most visible consequence of C5 in a real service: "database down at deploy time" is exactly when an operator sends SIGTERM.
- **C13, `WithStartTimeout` cancels every `RunFunc`.** parcel-api's materialized-view refresher is a `RunFunc`; with `PARCEL_START_TIMEOUT` set it stops right after startup and nothing is logged. The HTTP server would be hit too if its `BaseContext` used the start context directly; parcel-api uses `context.WithoutCancel(ctx)` for that reason.
- **C8, C9, C10, C11** behave as in the canary (see the check results above).

New in this scenario:

1. **The drain delay cannot be interrupted (S1, suspect confirmed).** `stopAll` waits on a bare `time.NewTimer(drainDelay).C`. Once a shutdown started (here: a `RunFunc` failure), canceling the context passed to `Run` 200ms into a 3s drain changes nothing: `Run` returns 2.8s after the cancel. Only a second OS signal (C6) gets out of it, by exiting the process without stopping anything. Minimal reproduction:

   ```go
   a := app.New(app.WithoutSignals(), app.WithDrainDelay(3*time.Second))
   a.Add(app.RunFunc("fails", func(ctx context.Context) error {
       time.Sleep(100 * time.Millisecond)
       return errors.New("boom")
   }))
   ctx, cancel := context.WithCancel(context.Background())
   go func() {
       for a.State() != app.StateDraining { time.Sleep(5 * time.Millisecond) }
       time.Sleep(200 * time.Millisecond)
       cancel() // Run still returns ~3s after it started draining
   }()
   _ = a.Run(ctx)
   ```

2. **A Stop that misses its deadline is abandoned, and the next service is stopped while it still runs.** `stopOne` returns as soon as the stop context expires, without waiting for the `Stop` goroutine. Reverse-order stopping is the only guarantee groundwork gives about dependencies, and it silently stops holding after a timeout: the pool's `Stop` (which blocks in `pgxpool.Close` until every connection is released) can start while the HTTP server's `Stop` is still closing connections and waiting for handlers. parcel-api avoids this only because its own `Stop` methods watch the deadline and return before it (`httpServer.Stop` keeps a 1s margin; `database.Stop` races `pool.Close` against the context). P2 (d) shows the shape of the problem with the order reversed on purpose: the pool's Stop blocks for the whole 20s stop timeout behind the export's connection (`stop failed ... context deadline exceeded`), groundwork moves on to the API server while `pgxpool.Close` is still pending on its goroutine, and the export then finishes against a pool that is half closed. Shutdown took 29 to 33s after SIGTERM in the three runs, past the 30s grace period (the checks send the signal with `docker kill`, so nothing SIGKILLed it; Kubernetes would have). Found by reading `app/lifecycle.go` while building the HTTP adapter; not reduced to a minimal reproduction in this run.

## Missing features

- **A drain signal for handlers (S2, suspect confirmed).** There is no channel, hook or context that tells a handler the app is draining or stopping. parcel-api needed two separate mechanisms: polling `App.State()` on every request to send `Connection: close` during the drain (without it P1 saw EOFs and resets on keep-alive connections that `Shutdown` closed under in-flight requests), and `http.Server.RegisterOnShutdown` to cut exports in `cut` mode (P2 b). The request context is no help: `Shutdown` does not cancel it, and a start-context-derived base context is canceled at the wrong times (when Stop begins, or right after startup with a start timeout, C13). Proposal: `app.Draining(ctx) <-chan struct{}` (closed when the app leaves `StateRunning`) and `app.Stopping(ctx) <-chan struct{}`, usable from any context derived from the service context.
- **An HTTP server service that gets long requests right.** The canary needed a 35-line adapter; Parcel Desk needed 95 lines because a correct Stop for streaming responses is more than `Shutdown(ctx)`: keep a margin from the stop deadline, `Close` what is left, then wait for handlers to return so they release pool connections before the pool stops. Proposal: `apphttp.Server(name, *http.Server, apphttp.Options{CloseMargin, ConnectionCloseWhileDraining})` in an integration module, returning a Service.
- **A total shutdown budget (C11), now with a concrete cost.** With the spec's defaults (5s drain, 20s stop timeout) a single slow export already uses 25 of the 30s grace period; any second slow Stop (the pool in P2 d) pushes the process past it. groundwork cannot warn about this because it has no notion of the orchestrator's grace period. Proposal as in the canary report: `app.WithShutdownTimeout(d)` bounding drain + hooks + stops, with per-service timeouts capped by what is left.
- **Retry with backoff for startup dependencies.** Every service with a database will write the same loop: ping, log at WARN with attempt and next delay, back off, give up after a limit, honour the context. Proposal: `app.Retry(ctx, app.Backoff{Initial, Max, Limit}, fn)` that logs through the app logger. It only becomes useful once C5 is fixed, because the context it honours is never canceled today.
- **Periodic jobs.** The view refresher is a ticker loop inside a `RunFunc`. Proposal: `app.Every(name, interval, fn)` with jitter and "log and continue" on error, which would also be the natural place to fix C8 for this kind of worker.
- **Request logging, request IDs and panic recovery middleware** (82 lines). Same proposal as the canary: an `apphttp` module. Handler panics on the API and admin servers are logged as JSON with the stack only because of this middleware; without it they go through `http.Server.ErrorLog`.
- **Enum values in `conf`.** `PARCEL_LOG_FORMAT` (json|text) and `PARCEL_EXPORT_ON_SHUTDOWN` (finish|cut) each needed a named type with `UnmarshalText`. It works (bad values are reported with every other problem, C2 b), but the generated docs then say `type: main.ExportMode` and do not list the allowed values. Proposal: a `conf:"oneof=json|text"` flag, rendered in `Markdown` and `DotEnv`.

## Friction

- **Migrations have no good place.** `BeforeStart` hooks run before any service starts, so a migration hook cannot use the pool service; `AfterStart` runs after the HTTP server is already serving. parcel-api registers migrations as a service with a no-op `Stop`, between the pool and the HTTP server. An "after service X started" hook, or documentation recommending the service pattern, would help.
- **Getting the registration order right is the only defense, and it is easy to get wrong.** Registering the pool before the HTTP server is what makes the export release its connection before the pool closes. With the order reversed (P2 d) nothing warns: the pool's Stop blocks behind the running export for its whole stop timeout. A `DependsOn` or a startup log line with the resulting stop order would make mistakes visible.
- **`http.Server.WriteTimeout` vs. long exports.** `PARCEL_HTTP_WRITE_TIMEOUT` must cover the longest export (default 5m), which removes write-timeout protection from every other endpoint. The fix is per handler (`http.ResponseController.SetWriteDeadline`), not groundwork's to make, but an `apphttp` module could document it.
- **"Shutdown returned" does not mean "the client got the bytes".** In P2 (c) the export finished on the server in all three runs (all 2,000,000 rows written, `Shutdown` returned, exit 0), yet the slow client was short by 14 to 32 MB: the data was still in socket and docker-proxy buffers when the container stopped. The client could tell (no completion trailer), so this is not a silent truncation, but "finish the export if it fits" needs a margin for bytes in flight. Kubernetes has the same effect when the pod's network namespace is torn down.
- **`pgxpool.Close` has no context.** It blocks until every acquired connection is released, so a pool Service must run it on a goroutine and race it against the stop deadline.
- **Empty `PARCEL_DB_URL` (C2 d).** `required` means present, so `PARCEL_DB_URL=` passes `conf`. pgx then falls back to libpq defaults and the service retries ``user=root database=`` on `/var/run/postgresql/.s.PGSQL.5432` until `DB_CONNECT_RETRY` runs out, logging errors about a database nobody configured. A `notempty` flag would have stopped it at load time, as the canary report already suggests.
- **A config error is printed through the default text logger**, before the JSON logger exists (same as the canary), so the multi-line problem list arrives as one line with `\n` escapes.
