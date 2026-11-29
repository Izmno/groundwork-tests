## Bugs

Nothing new in groundwork. Every groundwork bug below was already in the first Ledger Relay run (`runs/2026-11-29-ledger-relay.md`) and is confirmed again here with a fresh implementation; the minimal reproductions in that report still apply, since groundwork main is unchanged.

1. **A relay whose final flush fails during stop exits 0 (L9, confirmed 3 of 3).** `relay: in-flight batch failed during shutdown: publish ack: ...` is returned from the `RunFunc`, groundwork logs `service failure`, the process exits 0 after about 2.4s. Same as the first run (2.2 to 2.3s).
2. **`FromCloser` cannot bound a blocking `Close` (L8, confirmed 3 of 3).** `Close` started with 5 pending acks each time, never returned, and was abandoned at the 15s stop deadline; exit 1 after 20.2s (5s relay shutdown grace + 15s). Identical to the first run.
3. **`conf` runs a promoted `Validate` twice: not reproduced, because not triggered.** This implementation nested the relay config as a named field with `env:",inline"` from the start, so no method was promoted. The bug is still in groundwork (no change since the first run); this run simply did not walk into it. Worth knowing: whether a run finds this bug depends on how the agent happens to shape its config struct.
4. **Six `app` bugs from the canary, again on all three services:** C5, C8, C9, C10, C11, C13, same timings to within a few ms.

### Service bug found by this run (not a groundwork issue)

**The consumer applied events out of order after a broker freeze (L8: 43, 67, 68 cumulative order violations; L1 to L7 and the first run: 0).** Reproduced once more in isolation (29 violations) and traced: the stream itself was in order (for `card-0373`, stream sequence 533 carries outbox 529 and 1240 carries outbox 1237), but the consumer first applied 1237 and only applied 529 thirty seconds later, the `AckWait`. While NATS was paused the consumer's 1s fetches timed out on the client; when NATS resumed it served those stale pull requests, so messages were delivered to fetches nobody was reading any more. They counted as pending, the next fetches got later messages, and the lost ones came back only after `AckWait`. The design assumption, shared with the first run's README, that "max ack pending equals the fetch batch, so a redelivered batch is always the oldest one" is false under a broker freeze. The first implementation used the same assumption and got 0 violations, most likely by timing. A correct consumer needs per-card sequencing it can check (for example the previous outbox id per card in the envelope, with a delayed `Nak` for an event that arrives early), or `MaxAckPending: 1`. Not fixed in this run, so the report shows what a fresh implementation actually did.

## Missing features

Same list as the first run, and the second implementation needed each item again, which is the strongest signal this run adds:

- **HTTP server service and readiness from `app.State()` plus named checks.** Written for the third time across scenarios (canary, first run, this run), about 75 lines here.
- **Logging once per state change.** This run's `Flapper` (about 30 lines) is the same idea as the first run's `StateLogger`; in L3 it produced exactly one "failing" and one "succeeding again" line for 17 failed attempts, in L5 one line for 7 attempts.
- **Backoff and a context-aware sleep** (about 30 lines). Same as the first run, without jitter this time.
- **"Finish the current unit of work" for `RunFunc`.** Again built from `WithoutCancel`, `AfterFunc` and a timer, with a made-up `RELAY_SHUTDOWN_GRACE` because the function cannot see its stop deadline.
- **Context-aware closer / `FromCloseFunc`.** Again needed: the producer's `Close` cannot see the stop deadline, and `nats.Conn.Close` has no error return so it needed a two-line adapter.
- **A way to see or declare stop dependencies.** Both implementations ended up with the same registration order and the same comment explaining it.
- **Config-driven app options for `app.Main`.** Both implementations apply logger and timeouts to the App after `app.Main` built it.

## Friction

- **`Validate` errors cannot name their variable (observed concretely this time).** The relay's `Validate` names `RELAY_POLL_INTERVAL` and `RELAY_BATCH_SIZE` in its messages, which makes L7 pass, but the same struct in `ledger-combined` is read from `LEDGER_RELAY_*`, and with `LEDGER_RELAY_BATCH_SIZE=5000` the binary reports `LEDGER_RELAY (Relay): RELAY_BATCH_SIZE: batch size 5000 is outside 1..1000`: the wrong name, next to the right one in conf's own label. `conf` knows the full name; a `conf.FieldError("BatchSize", err)` it resolves would fix both binaries.
- **`errors.Join` from `Validate` is one problem.** Two validation failures came out as one bullet whose second line has no `  - ` prefix, and the header counts it once (`conf: 3 problems` for four problems). Splitting a joined error into problems would match how `Load` reports everything else.
- **`FromCloser` forces connecting outside the lifecycle.** Same as the first run: NATS is connected in `main` with `RetryOnFailedConnect` so the closer is "already open".
- **The pool is created before `Start` so registration order does not matter for wiring.** Both implementations had to separate "construct" (in `main`, so every service can hold a pointer) from "start" (ping) to make the wrong-order variant even run.
- **`required` means present.** C2 (d): an empty `*_DB_DSN` passes `conf`; this time pgx turned the empty DSN into a local socket attempt and the process exited 1 within 5ms, versus 3s in the first run, so the downstream symptom depends on the driver's defaults.

## Notes on the run itself

- The harness writes `runs/<date>-<scenario>.md`, so a second run of a scenario on the same day overwrites the first report. This report was saved as `runs/2026-11-29-ledger-relay-2.md` by hand. A run counter or time in the file name would fix it (harness change, not made in this run).
- The scenario's checks fix log messages, `/stats` field names, debug endpoints and config variable names, so a fresh implementation converges on the first one's shape (same service names, same log lines, same counters). That is necessary for the checks to run, but it limits how independent a re-implementation can be; the differences that remain (config struct shape, `Validate` messages, consumer flow control) are exactly where this run's results differed.
