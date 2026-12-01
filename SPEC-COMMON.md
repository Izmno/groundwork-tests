# Common spec for every scenario

This file and `scenarios/<name>/SPEC.md` are the source of truth for the scenarios. They were copied from the project's Notion Tests pages on 2026-12-01; Notion now holds only the discussion about them (planned changes, new scenarios, how the scenarios compare in the issues they produce). Change a spec here, in a PR.

The scenarios were written against groundwork at commit 704c0c2 (first version: `conf`, `app`, `app/apptest`).

## Purpose

A coding agent picks a scenario, builds its services from scratch with groundwork, and runs the checks against them. The goal is not a green build. The goal is to find out **where groundwork failed in its mission** and **what code the agent had to write that the library could have shipped**. Every run ends in a findings report.

## Scenarios

They are ordered roughly from simple to complex.

1. **Parcel Desk** (`scenarios/parcel-desk`): a single HTTP API on Postgres, with streaming exports. Graceful HTTP shutdown, slow startup, DB outage mid-request.
2. **Thumbnailer** (`scenarios/thumbnailer`): upload API, queue, worker pool, object storage. At-least-once processing, poison messages, worker crashes, shutdown mid-job.
3. **Ledger Relay** (`scenarios/ledger-relay`): transactional outbox, relay, consumer. Ordering of stop, crash between commit and publish, idempotency, partitions.
4. **Price Board** (`scenarios/price-board`): read-heavy cached API with a slow upstream and scheduled refresh jobs. Degradation, timeouts, cron-style jobs during shutdown, secret rotation.
5. **Live Feed** (`scenarios/live-feed`): SSE gateway with thousands of long-lived connections fed by Redis pub/sub. Draining long-lived connections, readiness, fan-out under load.

`scenarios/canary` is not a scenario: it is a minimal hand-written service that tests the harness itself.

## Ground rules for the implementing agent

- Use `conf` for **all** configuration and `app` for **all** process lifecycle. Do not bypass them, even when it would be easier. If you have to bypass them, that is a finding.
- Any other dependency is allowed (pgx, a Redis client, a NATS client, OpenTelemetry, etc.). Record every one in the report, with a sentence on why it was needed.
- Keep an **extra-code ledger**: every piece of non-business code you wrote (HTTP server wrapper, health handler, retry loop, logger setup, signal handling, shutdown sequencing, metrics, tracing glue). Note its file, line count, and whether you think it belongs in groundwork, in a groundwork integration module, or in the service.
- Build each service as a separate Go binary with its own `main` using `app.Main`. Run the stack with Docker Compose so the checks can kill, pause and partition containers.
- Do not fix groundwork during a run. Work around problems in the service and write them down.
- Every service follows the fault-injection contract in `harness/README.md`.
- Do not change `checks/`, `harness/`, `docker-compose.yml` or the specs. They are the test; the run fails if they change.

## Standard harness

So results are comparable between runs, use the same tools each time unless a scenario says otherwise. `harness/` implements all of this.

- **Orchestration**: Docker Compose. Each service container has `stop_grace_period: 30s` to mimic Kubernetes' default `terminationGracePeriodSeconds`.
- **Signals**: `docker kill -s TERM <svc>`, `docker kill -s INT`, a second `TERM` within 1s, and `docker kill -s KILL` for crash tests.
- **Network faults**: [Toxiproxy](https://github.com/Shopify/toxiproxy) between every service and every backing piece (latency, timeout, reset_peer, bandwidth, slicer). `docker network disconnect` for full partitions. `docker pause` to freeze a dependency without closing sockets.
- **Load**: the harness's Go load generator (`harness/load`). Record request rate, error rate, p50/p95/p99 latency.
- **Observability**: JSON logs to stdout, collected per container.
- **Readiness**: a probe that polls `/readyz` every 250 ms and logs each transition with a timestamp, to compare against the shutdown timeline.

## Common checks (run in every scenario)

These target groundwork itself. Scenario specs add their own checks on top. `harness/common` implements them.

**C1. Clean start and stop.** Start the stack, wait for ready, send SIGTERM to each service with no traffic.

- Expected: services log start in registration order and stop in reverse; process exits 0 well within the grace period; no goroutine leaks reported by a final `runtime.NumGoroutine` log or `goleak`-style check.

**C2. Missing and invalid configuration.** Start each service with (a) a required variable unset, (b) a malformed duration/int, (c) a typo in a variable name under the prefix, (d) a required variable set to the empty string.

- Expected: the process exits non-zero before opening any port or connection; one error message lists **every** problem; (c) is reported when Strict mode is on, with a "did you mean" hint.
- Watch: (d) is accepted by design (`required` means present, not non-zero). Note whether this caused a confusing downstream failure (e.g. connecting to an empty DSN) and whether a `nonzero`/`notempty` flag would have helped.

**C3. Secrets never leak.** Mark DSNs, API keys and tokens `secret`. Provide one via `NAME_FILE`. Trigger a config error, a startup failure and a runtime failure that involves the secret.

- Expected: no secret value appears in any log line, error, panic message, or `Explain` output. `_FILE` works with a trailing newline.

**C4. Config documentation.** Generate `Markdown` and `DotEnv` for each service (`make docs S=<scenario>` writes `cmd/<svc>/CONFIG.md` and `cmd/<svc>/.env.example`; they go into the run zip, not into git).

- Expected: output matches what `Load` actually reads; a new engineer could run the service from `.env.example` alone.

**C5. SIGTERM during startup.** Make a dependency slow (Toxiproxy latency 20s on the DB) so `Start` blocks, then send SIGTERM while the service is still starting.

- Expected for a mature app: startup is aborted promptly, already-started services are stopped in reverse, exit is non-zero or zero but **graceful**, within the grace period.
- Suspect: groundwork installs its signal handler only after every service has started, and the start context is derived with `context.WithoutCancel`, so neither a signal nor canceling the `Run` context aborts a blocking `Start`. Expect the process to be killed by the default signal disposition with no stop calls. Confirm and record.

**C6. Double signal.** Send SIGTERM, then a second SIGTERM 1s later while requests are in flight.

- Expected: second signal forces exit 1, and this is logged. Note whether in-flight work was lost and whether the behaviour is documented clearly enough.

**C7. Panic in a request handler and in a background goroutine.** Add a debug endpoint that panics, and a debug trigger that panics in a goroutine started (a) with `app.Go` and (b) with a bare `go`.

- Expected: handler panic does not kill the process and is logged as structured JSON with the stack; `app.Go` panic shuts down gracefully with the stack in the logs and exit 1; bare `go` panic crashes the process (Go semantics). Record how much code was needed to get handler panics into the app's `slog` logger instead of `net/http`'s `ErrorLog`.

**C8. A worker that quietly exits.** Make a `RunFunc` worker return `nil` early (e.g. its input channel is closed by a bug).

- Expected for a mature app: either the app shuts down, or readiness goes false, so the orchestrator notices.
- Suspect: groundwork logs a warning and keeps the app in `StateRunning`, so the process looks healthy with a dead worker. Confirm and record.

**C9. Failure during shutdown.** Start a graceful shutdown with SIGTERM, then make a worker return an error or panic during the drain delay or while stopping.

- Expected: the failure is logged with its stack and the process exits non-zero.
- Suspect: `Run` stops reading the failure channel after the shutdown reason is chosen, so a failure during drain is logged but `Run` returns nil and the process exits 0. Confirm and record.

**C10. Start timeout leak.** Set `WithStartTimeout(2s)` and make one `Start` take 5s and then succeed.

- Expected: startup fails with a timeout, and whatever that `Start` eventually opened is closed.
- Suspect: the timed-out `Start` keeps running on its goroutine; if it succeeds later, nothing ever calls `Stop` on it (open listener, open pool). Confirm by checking for an open port or connection after the failed start.

**C11. Shutdown budget vs. grace period.** Register 4 services, each with the default 15s stop timeout, each slow to stop, plus a 5s drain delay.

- Expected for a mature app: total shutdown fits the orchestrator's 30s grace period, or the app warns at startup that it cannot.
- Suspect: timeouts are per service with no total budget, so worst case is 5 + 4×15 = 65s and the container gets SIGKILLed. Record whether a global shutdown deadline is needed.

**C12. Drain delay on a failure.** Configure a 10s drain delay. Trigger a fatal failure (e.g. a worker returns an error).

- Expected: think about what a mature app wants here. Waiting 10s while a broken service keeps receiving traffic may be wrong; skipping the drain may drop requests. Record what groundwork does (it currently drains on any shutdown after reaching running) and which behaviour the scenario wanted.

**C13. RunFunc survives a start timeout.** (Added after the first canary run on 2026-11-29.) Configure `WithStartTimeout(30s)`, wait for ready, then make a `RunFunc` worker fail.

- Expected: the worker is still running and its failure shuts the app down.
- Suspect: `startOne` derives the start context with `context.WithTimeout` and cancels it as soon as `Start` returns. `RunFunc` derives its run context from that start context, so with any start timeout every `RunFunc` worker is canceled right after startup and exits silently.

Several suspects above were confirmed and have since been fixed in groundwork (see the closed issues on [Izmno/groundwork](https://github.com/Izmno/groundwork/issues?q=is%3Aissue)). The checks stay: a fixed suspect should now pass.

## Findings report

Each run writes `out/report.md` (see `RUNBOOK.md`), with these sections.

- **Summary**: scenario, groundwork commit, Go version, run date, model, one-paragraph verdict.
- **Check results**: for each check, Pass / Fail / Partial, with evidence (log excerpt, timeline, load summary).
- **Bugs**: groundwork did something wrong. Include a minimal reproduction that does not need the scenario stack.
- **Missing features**: code from the extra-code ledger that should move into groundwork or an integration module, with a proposed API sketch.
- **Friction**: anything confusing, undocumented, or easy to misuse, even if it worked in the end.
- **Extra-code ledger**: the full table (file, lines, purpose, belongs in: groundwork / integration / service).
- **Suspects**: for every "Suspect" listed in the specs, Confirmed / Refuted, with evidence.

Filing the findings as issues on Izmno/groundwork is a separate step (roadmap item T2), not part of a run.
