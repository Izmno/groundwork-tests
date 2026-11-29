## Bugs

Bugs already described in `runs/2026-11-29-canary.md` were reproduced on all three services and are not repeated here: SIGTERM during startup (C5), `RunFunc` returning nil leaves a zombie app (C8), failure during shutdown exits 0 (C9), timed-out `Start` leaks (C10), no total shutdown budget (C11), and `WithStartTimeout` cancels every `RunFunc` (C13). L9 below is C9 seen from a real service.

1. **`conf` runs a promoted `Validate` twice (new, found while building L7).** When a config struct embeds another struct that has `Validate() error`, the method is promoted to the outer type. `conf` records the outer struct as a validator group (it now "has" `Validate`) and the embedded field as another, so the same problems appear twice and the problem count is doubled. The workaround in this scenario is a named field with `env:",inline"`, which does not promote the method. Minimal reproduction:

   ```go
   type Relay struct {
       BatchSize int `default:"100"`
   }
   func (r Relay) Validate() error {
       if r.BatchSize > 1000 { return errors.New("batch size too large") }
       return nil
   }
   type Config struct {
       Relay `env:",inline"` // embedded: Validate is promoted to Config
   }
   _, err := conf.Load[Config](conf.FromMap(map[string]string{"BATCH_SIZE": "5000"}))
   fmt.Println(err)
   // conf: 2 problems
   //   - Relay: batch size too large
   //   - Config: batch size too large
   ```

   Observed in this run with `RELAY_BATCH_SIZE=5000 RELAY_POLL_INTERVAL=1ms RELAY_BROKER=...`: `conf: 3 problems`, two of them the identical `RELAY (Config): batch size 5000 is outside 1..1000 / poll interval 1ms is below 10ms`. Fix: skip the root (or any parent) group when its `Validate` is a promoted method of an embedded field that is already a group, or only call the method on the type that declares it.

2. **A relay whose final flush fails during stop exits 0 (L9, suspect confirmed, 3 of 3 runs).** With the broker frozen (`docker pause nats`) and a 3s publish timeout, SIGTERM arrives while a batch waits for acks. The relay's `RunFunc` returns `relay: in-flight batch failed during shutdown: publish ack: ...`; `RunFunc` passes it to `app.Fail`, groundwork logs `service failure`, and the process exits 0 after about 2.3s. No money was lost (the batch rolled back and was republished), but an orchestrator cannot tell a failed flush from a clean stop. The cause is the one behind C9, plus one more: `runner.Stop` returns nil even when the function returned a non-cancellation error after Stop canceled it, so the error cannot reach `Run` as a stop error either. Minimal reproduction:

   ```go
   a := app.New(app.WithoutSignals())
   a.Add(app.RunFunc("relay", func(ctx context.Context) error {
       <-ctx.Done()
       return errors.New("final flush failed") // during Stop
   }))
   ctx, cancel := context.WithCancel(context.Background())
   time.AfterFunc(100*time.Millisecond, cancel)
   fmt.Println(a.Run(ctx)) // <nil>; ERROR service failure err="final flush failed" is only logged
   ```

   Proposal: `runner.Stop` returns the function's error when it is not `context.Canceled`, so it joins the stop errors `Run` already returns.

3. **`FromCloser` cannot bound a blocking `Close` (L8, suspect confirmed, 3 of 3 runs).** The relay's producer is an `io.Closer` whose `Close` waits for outstanding async publish acks, then closes the connection. With the broker frozen and a 120s publish timeout, `Close` started with 5 or 6 acks pending and never returned; groundwork abandoned it at the 15s stop deadline (`stop nats-producer: context deadline exceeded`), the process exited 1 after about 20s, and the `Close` goroutine was still running when the process exited. The flush was cut short and nothing in the producer could react to the deadline. Exit 1 here comes from the stop error, which is good, but the producer had no way to log what it dropped or to fall back to a hard close. Minimal reproduction:

   ```go
   block := make(chan struct{})
   a := app.New(app.WithoutSignals(), app.WithStopTimeout(time.Second))
   a.Add(app.FromCloser("producer", closerFunc(func() error { <-block; return nil })))
   ctx, cancel := context.WithCancel(context.Background())
   time.AfterFunc(100*time.Millisecond, cancel)
   fmt.Println(a.Run(ctx)) // after 1s: stop producer: context deadline exceeded; Close still blocked
   ```

   Proposal: `app.FromContextCloser(name, func(ctx context.Context) error)` (or detect `interface{ Close(context.Context) error }` / `Shutdown(ctx)` in `FromCloser`) so the component sees the deadline.

## Missing features

- **A way to see, or declare, stop dependencies (L4, L4b).** Registration order produced the right stop order in the combined binary (api, relay, nats-producer, ledger-db, admin) in 3 of 3 runs, so the mechanism works. The problem is that getting it wrong is almost undetectable: with the DB pool registered last it stopped first, the relay's last batch still completed (pgxpool's `Close` waits for checked-out connections), the API answered 0 to 3 requests with 503, and the process exited 0 in all three runs. Every binary here carries a comment explaining that it registers in reverse. Proposal, cheapest first: log the planned stop order once at startup (`stop order: api, relay, nats-producer, ledger-db, admin`); an optional `app.After(dep Service)`-style dependency on `Add` that is checked when `Run` starts.
- **A context-aware closer adapter** (see bug 3): `FromContextCloser`, plus a `FromCloseFunc(name, func())` for clients like `nats.Conn` and `pgxpool.Pool` whose `Close` returns nothing (this scenario wrote a `closerFunc` and a pool service for that).
- **Retry with backoff that honours the app context (L3, L5).** Both the relay and the consumer needed exponential backoff with jitter, a context-aware sleep and a retry loop (`internal/platform/retry.go`, about 50 lines). Proposal: a small `groundwork/retry` package: `retry.Do(ctx, fn, retry.Backoff(min, max))`.
- **Logging that deduplicates repeated failures (L3, L5).** The spec asks for one log line per state change, not per attempt. The `StateLogger` written here did that: in L3, 20 to 22 failed attempts during a 60s partition produced exactly one "failing" and one "succeeding again" line, with attempt count and downtime. About 58 lines that every service with a dependency will want. Proposal: `logx.StateChange(logger, name)` or a slog handler that collapses repeats.
- **"Finish the current unit of work" for `RunFunc` (L1, L8, L9).** A relay batch must survive the cancellation that starts shutdown, bounded by its own budget, then roll back. That took `WithoutCancel`, `AfterFunc` and a timer. A `RunFunc` variant that gives the function a "stop requested" signal separate from a hard deadline would make this one line.
- **Already listed by the canary and needed again here:** an `http.Server` service (written a second time, about 50 lines), readiness and health handlers built from `app.State()` and named checks (about 30 lines), config-driven app options for `app.Main` (about 34 lines).
- **Leader or singleton helper: not needed.** `FOR UPDATE SKIP LOCKED` with a per-card head-of-line rule let both relay replicas run safely with per-card ordering; no leader election was required.

## Friction

- **`Validate` problems cannot name their variables.** The relay's `Validate` returns `errors.Join(batchErr, pollErr)`, which becomes one problem labelled `RELAY (Relay)` whose message spans two lines without the `  - ` bullet, so L7's "one error listing all three problems" is only partly met (Partial). `conf` lets `Validate` return a `*conf.Error` with per-variable problems, but the validator would have to hard-code `RELAY_BATCH_SIZE`, and the same struct is `LEDGER_RELAY_BATCH_SIZE` in the combined binary. A helper such as `conf.FieldError("BatchSize", err)` that `Load` resolves to the full variable name would fix it.
- **`FromCloser` forces connecting outside the lifecycle.** It "adapts an already-open io.Closer", so the NATS connection is opened in `main` before `Run`: before the start timeout applies, before signal handling, and with no `Start` to fail. The services used `RetryOnFailedConnect` so the connect cannot block, which hides a broker that is down at boot until readiness is checked.
- **A process cannot SIGKILL itself as PID 1.** Not a groundwork issue, but worth knowing for the contract: the first L2 attempt had the relay send itself SIGKILL, which the kernel ignores for PID 1 in a container without an init; the relay hung instead of crashing. The harness now freezes the relay after publish and SIGKILLs the container from outside.
- **`required` means present, again.** C2(d) for each service: an empty `*_DB_DSN` passes `conf` and the service exits 1 three seconds later when the DB ping gives up. For `RELAY_BROKERS=` an empty slice would pass too. `notempty` would catch both at load time.
- **The relay's `RunFunc` loses its own shutdown error twice over.** Even with a correct exit code from `Run`, `runner.Stop` returns nil, so a stop-time failure is only visible as a log line (see bug 2).
