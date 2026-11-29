## Bugs

1. **`WithStartTimeout` silently stops every `RunFunc` worker (C13).** `startOne` wraps the start context in `context.WithTimeout` and cancels it when `Start` returns. `runner.Start` derives its run context from that context, so the worker's context is canceled immediately after startup. The worker returns `context.Canceled`, which `RunFunc` treats as a normal stop, so nothing is logged and the app stays `running` with no worker. Any service that keeps the start context for later use is affected the same way. Minimal reproduction:

   ```go
   a := app.New(app.WithoutSignals(), app.WithStartTimeout(time.Minute))
   a.Add(app.RunFunc("w", func(ctx context.Context) error {
       <-ctx.Done()
       log.Println("worker canceled:", context.Cause(ctx)) // prints right after startup
       return ctx.Err()
   }))
   _ = a.Run(context.Background())
   ```

2. **SIGTERM during startup kills the process without stopping anything (C5).** The signal handler is installed only after every service started, so a SIGTERM while a `Start` blocks uses Go's default behaviour: immediate exit 2, no `Stop` calls for services that already started, no log line. Canceling the context passed to `Run` does not help either: services start under `context.WithoutCancel(ctx)`, so a blocking `Start` never sees it.

3. **A failure during shutdown is lost and the process exits 0 (C9).** A worker failure during the drain delay is logged as `service failure`, but `Run` already chose its shutdown reason and returns nil. `app.Main` exits 0, so the orchestrator sees a clean exit.

4. **A `Start` that times out keeps running and its resources leak (C10).** With `WithStartTimeout(2s)` and a `Start` that takes 5s, startup fails as expected, but the `Start` goroutine keeps going, opens its listener at 5s and nothing ever calls `Stop` on it. With `app.Main` the process usually exits first, but tests, embedded apps or a retry loop around `Run` would leak.

5. **A `RunFunc` that returns nil leaves a zombie app (C8).** The app logs a warning and stays in `StateRunning`, so readiness keeps saying ready with no worker. There is no option to treat an early return as a failure.

## Missing features

- **Total shutdown budget (C11).** Stop timeouts are per service and the drain delay is extra, so four slow services and a 5s drain take 65s and the container is SIGKILLed at 30s. Proposal: `app.WithShutdownTimeout(d)` that bounds drain + hooks + all stops, and a startup warning when the configured worst case exceeds it.
- **An `http.Server` service.** Every service will need the same 30-line adapter: listen in `Start` so port errors fail startup, `Serve` on a goroutine with `app.Fail` on unexpected errors, `Shutdown(ctx)` in `Stop`, `ErrorLog` routed to slog. Proposal: `app.HTTPServer(name string, srv *http.Server)` (or an `apphttp` integration module).
- **Health and readiness handlers.** `/readyz` from `app.State()` plus dependency checks is the same in every service. Proposal: `app.ReadinessHandler(a, checks...)` and a liveness handler.
- **Logger setup from config.** Every service builds a JSON `slog` handler from a level variable before anything else. A small `conf`-friendly logging struct would remove it.

## Friction

- `app.Main` builds the `App` from options before `fn` runs, but config is loaded inside `fn`, so options that depend on config (timeouts, drain delay, logger) must be applied by hand with `opt(a)`. Either `Main` should take a config-loading step, or `App` should expose setters.
- A config error happens before the JSON logger exists, so `app.Main` logs it through the default text handler with escaped newlines (`err="conf: 1 problem\n  - CANARY_API_TOKEN ..."`). The multi-line, one-error-for-everything message that `conf` builds becomes hard to read exactly when it matters.
- `required` means "present", so `CANARY_REDIS_ADDR=` (empty) passes config and the service starts and never becomes ready (C2d). A `notempty` flag would catch this at load time.
- Registration order is the only way to control stop order. The canary had to register the admin server first so readiness stays observable during shutdown; that needs to be planned up front because there is no way to insert a service before others.
