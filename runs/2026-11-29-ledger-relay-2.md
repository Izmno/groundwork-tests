# Run 2026-11-29 (second): ledger-relay

## Summary

- Scenario: ledger-relay
- groundwork: `v0.0.0-20261129063027-704c0c200a62`
- Go: go1.26.0
- Started: 2026-11-29T11:40:36Z

Results: 47 pass, 24 fail, 0 partial, 12 observed, 0 error, 0 skipped.

Second run of Ledger Relay, and the first done the way a scheduled run will be: the service code from the first run was deleted and the four binaries were written again from the Notion spec, against the same groundwork commit (`704c0c2`; groundwork main has not moved since the first run). The groundwork picture did not change. All six known `app` bugs (C5, C8, C9, C10, C11, C13) reproduced on all three services, and both suspects of this scenario were confirmed again in 3 of 3 runs: a `FromCloser` producer whose flush blocks is abandoned at the stop deadline with no way to see it (L8), and a relay whose last batch fails during shutdown still exits 0 (L9). Registration order alone gave the right stop order in the combined binary (L4), and getting it wrong was again close to invisible (L4b: exit 0, 0 to 3 failed requests). Money stayed correct after every check (ledger net equals totals net, outbox fully sent). Two things are new. First, the re-implemented consumer applied events out of order after the broker was frozen (L8: 43, 67 and 68 cumulative order violations), because it relied on "max ack pending equals the fetch batch" to keep redeliveries in order, and JetStream delivered messages to pull requests the client had already abandoned during the pause. That is a bug in this run's service, not in groundwork, and it is the kind of thing only a fresh implementation finds. Second, L7 went from Partial to Pass only because this implementation hard-coded the variable names into its `Validate` messages; doing so made the combined binary print the wrong names (`RELAY_BATCH_SIZE` for what is `LEDGER_RELAY_BATCH_SIZE`), which is the friction the first run predicted, now observed.

## How this run was done

- **Scenario choice.** The plan's chunk 6 says to pick the scenario run least recently. Every scenario was first run on 2026-11-29; Ledger Relay's run started earliest (09:31Z), so it was picked.
- **Fresh implementation.** `cmd/` and `internal/` were deleted and rewritten from the Notion spec page, the harness contract (`harness/README.md`) and what the fixed checks require (endpoints, log messages, `/stats` fields, variable names). The old service code was not read. The compose file, schema, secrets and checks were kept unchanged.
- **groundwork.** Commit `704c0c2`, the same as the first run: main has not changed since.
- **Checks.** One full `make check S=ledger-relay` (24 minutes on a 4-CPU container), with every scenario check repeated 3 times (`GWT_REPEAT` default) and the common checks once, as in the first run. L8 was then run once more in isolation to trace the order violations.

## Compared with the first run

| Check | First run | This run | Why it changed |
| --- | --- | --- | --- |
| Totals | 45 pass, 24 fail, 2 partial, 12 observed | 47 pass, 24 fail, 0 partial, 12 observed | L7 |
| C1 to C13 (3 services) | 6 known bugs on every service | same, same timings | groundwork unchanged |
| L1 SIGTERM during a burst | Pass 3/3, exit 0 in ~0.2s | Pass 3/3, exit 0 in 0.18 to 0.26s | - |
| L2 Crash between publish and mark | Pass 3/3 | Pass 3/3 (5, 12, 20 rows redelivered and absorbed) | - |
| L3 Broker partition | Pass 3/3, 20 to 22 failed attempts | Pass 3/3, 17 failed attempts, one log line each way | backoff tuning |
| L4 / L4b stop order | Pass 3/3 / exit 0 with 0 to 3 errors | identical | - |
| L5 Consumer DB failure | Pass 3/3, 7 attempts | Pass 3/3, 7 attempts | - |
| L6 Idempotency under concurrency | Pass 3/3 | Pass 3/3 | - |
| L7 Config validation | Partial (validation problems did not name variables) | Pass | this run hard-coded variable names in `Validate` messages; wrong in the combined binary (see Friction) |
| L8 FromCloser flush | Fail, suspect confirmed, 0 order violations | Fail, suspect confirmed, **43 / 67 / 68 order violations** | service bug in the new consumer (see Bugs) |
| L9 Flush failure exit code | Fail, suspect confirmed, exit 0 | identical | - |
| `Validate` runs twice | found (new bug) | not triggered | config shaped differently |

## Check results

| Check | Target | Status | Observed |
| --- | --- | --- | --- |
| C1 Clean start and stop | ledger-api | Pass | exit 0 after 279ms; start order [admin ledger-db api debug-worker]; stop order [debug-worker api ledger-db admin]; goroutines at exit 4 |
| C1 Clean start and stop | relay-1 | Pass | exit 0 after 290ms; start order [admin ledger-db nats-producer relay debug-worker]; stop order [debug-worker relay nats-producer ledger-db admin]; goroutines... |
| C1 Clean start and stop | totals-consumer | Pass | exit 0 after 995ms; start order [admin totals-db nats consumer api debug-worker]; stop order [debug-worker api consumer nats totals-db admin]; goroutines at ... |
| C2 (a) required variable unset | ledger-api | Pass | exited=true code=1 after 4ms; names variable=true; services started=false |
| C2 (b) every problem in one error | ledger-api | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | ledger-api | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | ledger-api | Observed | exited with code 1 after 5ms; services started=true |
| C2 (a) required variable unset | relay-1 | Pass | exited=true code=1 after 3ms; names variable=true; services started=false |
| C2 (b) every problem in one error | relay-1 | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | relay-1 | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | relay-1 | Observed | exited with code 1 after 3ms; services started=true |
| C2 (a) required variable unset | totals-consumer | Pass | exited=true code=1 after 4ms; names variable=true; services started=false |
| C2 (b) every problem in one error | totals-consumer | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | totals-consumer | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | totals-consumer | Observed | exited with code 1 after 4ms; services started=true |
| C3 Secrets never leak | ledger-api | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 1 secrets |
| C3 Secrets never leak | relay-1 | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets |
| C3 Secrets never leak | totals-consumer | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets |
| C4 Config documentation is current | ledger-api | Pass | both match |
| C4 Config documentation is current | relay-1 | Pass | both match |
| C4 Config documentation is current | totals-consumer | Pass | both match |
| C5 SIGTERM during startup | ledger-api | Fail | exit 2 after 317ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C5 SIGTERM during startup | relay-1 | Fail | exit 2 after 288ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C5 SIGTERM during startup | totals-consumer | Fail | exit 2 after 368ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C6 Double signal | ledger-api | Pass | exit 1 191ms after the second signal; logged=true; load: 170 requests, statuses map[0:10 200:160], transport errors map[refused:8 reset:2], dropped 0, p50 1m... |
| C6 Double signal | relay-1 | Pass | exit 1 165ms after the second signal; logged=true; load: 0 requests, statuses map[], transport errors map[], dropped 0, p50 0s p95 0s p99 0s |
| C6 Double signal | totals-consumer | Pass | exit 1 219ms after the second signal; logged=true; load: 172 requests, statuses map[0:12 200:160], transport errors map[eof:1 refused:10 reset:1], dropped 0,... |
| C7 (a) handler panic | ledger-api | Pass | response 0 (err Post "http://localhost:19090/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | ledger-api | Pass | exit 1 after 215ms (wait err none); stack in JSON=true; services stopped=[debug-worker api ledger-db admin] |
| C7 (c) bare goroutine panic | ledger-api | Observed | exit 2 after 255ms (wait err none); raw crash dump=true; services stopped=[] |
| C7 (a) handler panic | relay-1 | Pass | response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | relay-1 | Pass | exit 1 after 184ms (wait err none); stack in JSON=true; services stopped=[debug-worker relay nats-producer ledger-db admin] |
| C7 (c) bare goroutine panic | relay-1 | Observed | exit 2 after 181ms (wait err none); raw crash dump=true; services stopped=[] |
| C7 (a) handler panic | totals-consumer | Pass | response 0 (err Post "http://localhost:19093/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | totals-consumer | Pass | exit 1 after 1.053s (wait err none); stack in JSON=true; services stopped=[debug-worker api consumer nats totals-db admin] |
| C7 (c) bare goroutine panic | totals-consumer | Observed | exit 2 after 236ms (wait err none); raw crash dump=true; services stopped=[] |
| C8 A worker that quietly exits | ledger-api | Fail | after 5s: running=true, ready=true |
| C8 A worker that quietly exits | relay-1 | Fail | after 5s: running=true, ready=true |
| C8 A worker that quietly exits | totals-consumer | Fail | after 5s: running=true, ready=true |
| C9 Failure during shutdown | ledger-api | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C9 Failure during shutdown | relay-1 | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C9 Failure during shutdown | totals-consumer | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C10 Start timeout leak | ledger-api | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C10 Start timeout leak | relay-1 | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C10 Start timeout leak | totals-consumer | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C11 Shutdown budget vs grace period | ledger-api | Fail | 4 slow services + 5s drain: exit 137 after 30.348s |
| C11 Shutdown budget vs grace period | relay-1 | Fail | 4 slow services + 5s drain: exit 137 after 30.331s |
| C11 Shutdown budget vs grace period | totals-consumer | Fail | 4 slow services + 5s drain: exit 137 after 30.34s |
| C12 Drain delay on a failure | ledger-api | Observed | exit 1 after 5.201s; drain delay applied=true |
| C12 Drain delay on a failure | relay-1 | Observed | exit 1 after 5.187s; drain delay applied=true |
| C12 Drain delay on a failure | totals-consumer | Observed | exit 1 after 6.024s; drain delay applied=true |
| C13 RunFunc survives a start timeout | ledger-api | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| C13 RunFunc survives a start timeout | relay-1 | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| C13 RunFunc survives a start timeout | totals-consumer | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| L1 SIGTERM on the relay during a burst (run 1/3) | relay-1 | Pass | exit 0 after 178ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non... |
| L1 SIGTERM on the relay during a burst (run 2/3) | relay-1 | Pass | exit 0 after 263ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non... |
| L1 SIGTERM on the relay during a burst (run 3/3) | relay-1 | Pass | exit 0 after 232ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non... |
| L2 Crash between publish and mark (run 1/3) | relay-1 | Pass | relay-1 exit 137 after publishing 5 rows; duplicate deliveries absorbed by the consumer: 5; new order violations: 0; settled in 566ms: outbox 48863 (unsent 0... |
| L2 Crash between publish and mark (run 2/3) | relay-1 | Pass | relay-1 exit 137 after publishing 12 rows; duplicate deliveries absorbed by the consumer: 12; new order violations: 0; settled in 578ms: outbox 52860 (unsent... |
| L2 Crash between publish and mark (run 3/3) | relay-1 | Pass | relay-1 exit 137 after publishing 20 rows; duplicate deliveries absorbed by the consumer: 20; new order violations: 0; settled in 583ms: outbox 56859 (unsent... |
| L3 Broker partition (run 1/3) | relay-1 | Pass | unsent rows 10s into the partition 1002, at 58s 5806; API 0 non-2xx of 9000; relay-1 failed attempts during the partition 17, logged 'failing' 1 time(s), 'su... |
| L3 Broker partition (run 2/3) | relay-1 | Pass | unsent rows 10s into the partition 1008, at 58s 5812; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 17, logged 'failing' 1 time(s), 'su... |
| L3 Broker partition (run 3/3) | relay-1 | Pass | unsent rows 10s into the partition 1004, at 58s 5807; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 17, logged 'failing' 1 time(s), 'su... |
| L4 Stop ordering in the combined binary (run 1/3) | ledger-combined | Pass | exit 0 after 251ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4 Stop ordering in the combined binary (run 2/3) | ledger-combined | Pass | exit 0 after 212ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4 Stop ordering in the combined binary (run 3/3) | ledger-combined | Pass | exit 0 after 236ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4b Wrong registration order in the combined binary (run 1/3) | ledger-combined | Observed | exit 0 after 214ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4b Wrong registration order in the combined binary (run 2/3) | ledger-combined | Observed | exit 0 after 240ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4b Wrong registration order in the combined binary (run 3/3) | ledger-combined | Observed | exit 0 after 224ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L5 Consumer DB failure (run 1/3) | totals-consumer | Pass | apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxi... |
| L5 Consumer DB failure (run 2/3) | totals-consumer | Pass | apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxi... |
| L5 Consumer DB failure (run 3/3) | totals-consumer | Pass | apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxi... |
| L6 Duplicate idempotency keys under concurrency (run 1/3) | ledger-api | Pass | first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777) |
| L6 Duplicate idempotency keys under concurrency (run 2/3) | ledger-api | Pass | first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777) |
| L6 Duplicate idempotency keys under concurrency (run 3/3) | ledger-api | Pass | first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777) |
| L7 Config validation (RELAY_BROKERS also set) | relay | Pass | exit 1 (err exit status 1); header "2 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=true, hint=true |
| L7 Config validation (RELAY_BROKERS missing, the typo replaced it) | relay | Pass | exit 1 (err exit status 1); header "3 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=true, hint=true |
| L8 FromCloser producer flush during stop (run 1/3) | relay-1 | Fail | exit 1 after 20.209s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 114757 (unsent 0), processed 114757 (duplica... |
| L8 FromCloser producer flush during stop (run 2/3) | relay-1 | Fail | exit 1 after 20.206s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 116035 (unsent 0), processed 116035 (duplica... |
| L8 FromCloser producer flush during stop (run 3/3) | relay-1 | Fail | exit 1 after 20.211s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 117312 (unsent 0), processed 117312 (duplica... |
| L9 Relay flush failure during stop sets the exit code (run 1/3) | relay-1 | Fail | exit 0 after 2.413s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 117739 (unsent 0), processed 117739 (duplic... |
| L9 Relay flush failure during stop sets the exit code (run 2/3) | relay-1 | Fail | exit 0 after 2.379s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118165 (unsent 0), processed 118165 (duplic... |
| L9 Relay flush failure during stop sets the exit code (run 3/3) | relay-1 | Fail | exit 0 after 2.41s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118594 (unsent 0), processed 118594 (duplica... |

### C1 Clean start and stop (ledger-api)

- **Status:** Pass (took 279ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 279ms; start order [admin ledger-db api debug-worker]; stop order [debug-worker api ledger-db admin]; goroutines at exit 4

```text
{"time":"2026-11-29T11:40:43.270403057Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:40:43.270788976Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:40:43.270803851Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:40:43.278338979Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:40:43.278357977Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:40:43.278445502Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:40:43.278451813Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:40:43.278455922Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:40:43.278713355Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T11:40:43.597133716Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:40:43.597172162Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:40:43.597200093Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:40:43.597204168Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:40:43.59731006Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:40:43.597331633Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:40:43.597522733Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:40:43.597527086Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:40:43.597569969Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:40:43.597573273Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:40:43.597577544Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C1 Clean start and stop (relay-1)

- **Status:** Pass (took 290ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 290ms; start order [admin ledger-db nats-producer relay debug-worker]; stop order [debug-worker relay nats-producer ledger-db admin]; goroutines at exit 4

```text
{"time":"2026-11-29T11:43:19.079765772Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:43:19.079925066Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:43:19.079932885Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:43:19.085652493Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:43:19.085683102Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:43:19.085686795Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:43:19.085688773Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:43:19.085701607Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:43:19.085703369Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:19.085705811Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:19.085842356Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:43:19.397005227Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:43:19.397066443Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:43:19.397086642Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:43:19.397089351Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:43:19.397090021Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:43:19.397112388Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:43:19.397120041Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:43:19.397169495Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:43:19.397238999Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:43:19.39733623Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:43:19.397339603Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:43:19.397342797Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:43:19.397487007Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:43:19.397493236Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:43:19.397610688Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:43:19.397616028Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:43:19.397620956Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C1 Clean start and stop (totals-consumer)

- **Status:** Pass (took 995ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 995ms; start order [admin totals-db nats consumer api debug-worker]; stop order [debug-worker api consumer nats totals-db admin]; goroutines at exit 4

```text
{"time":"2026-11-29T11:45:50.541536543Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:45:50.541938541Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:45:50.542028491Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T11:45:50.550147832Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T11:45:50.550169135Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T11:45:50.550173158Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T11:45:50.550175198Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T11:45:50.550185713Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T11:45:50.550187611Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:45:50.550219041Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:45:50.550220992Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:45:50.550223803Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:45:50.550439604Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T11:45:50.881438513Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:45:50.88151946Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:45:50.881558494Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:45:50.881633707Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:45:50.881822643Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:45:50.881833855Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T11:45:51.554680561Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T11:45:51.554711274Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T11:45:51.554865513Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T11:45:51.55489561Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T11:45:51.554893038Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:45:51.555396112Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T11:45:51.555413435Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:45:51.555494296Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:45:51.555500191Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:45:51.55550584Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C2 (a) required variable unset (ledger-api)

- **Status:** Pass (took 4ms)
- **Expected:** non-zero exit before any service starts; the message names LEDGER_DB_DSN
- **Observed:** exited=true code=1 after 4ms; names variable=true; services started=false

```text
2026/11/29 11:40:44 ERROR exiting err="conf: 1 problem\n  - LEDGER_DB_DSN (DB.DSN): required variable is not set"
```

### C2 (b) every problem in one error (ledger-api)

- **Status:** Pass (took 4ms)
- **Expected:** one error that lists all of [LEDGER_DB_DSN LEDGER_DB_MAX_CONNS LEDGER_STOP_TIMEOUT]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 11:40:44 ERROR exiting err="conf: 3 problems\n  - LEDGER_DB_MAX_CONNS (DB.MaxConns): cannot parse \"many\" as int32: strconv.ParseInt: parsing \"many\": invalid syntax\n  - LEDGER_STOP_TIMEOUT (StopTimeout): cannot parse \"soon\" as time.Duration: time: invalid duration \"soon\"\n  - LEDGER_DB_DSN (DB.DSN): required variable is not set"
```

### C2 (c) typo under the prefix (ledger-api)

- **Status:** Pass (took 5ms)
- **Expected:** Strict mode rejects LEDGER_IDEMPOTENCY_TTLL with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 11:40:44 ERROR exiting err="conf: 1 problem\n  - LEDGER_IDEMPOTENCY_TTLL: unknown variable; did you mean LEDGER_IDEMPOTENCY_TTL?"
```

### C2 (d) required variable empty (ledger-api)

- **Status:** Observed (took 5ms)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 5ms; services started=true

```text
{"time":"2026-11-29T11:40:44.020566059Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:40:44.020829897Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:40:44.020851396Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:40:44.021640994Z","level":"ERROR","msg":"start failed","service":"ledger-db","err":"start ledger-db: ledger-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T11:40:44.021659746Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:40:44.021728472Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:40:44.021782407Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:40:44.021786868Z","level":"INFO","msg":"exit","goroutines":2,"err":"start ledger-db: ledger-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T11:40:44.021791268Z","level":"ERROR","msg":"exiting","err":"start ledger-db: ledger-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
```

### C2 (a) required variable unset (relay-1)

- **Status:** Pass (took 3ms)
- **Expected:** non-zero exit before any service starts; the message names RELAY_BROKERS
- **Observed:** exited=true code=1 after 3ms; names variable=true; services started=false

```text
2026/11/29 11:43:19 ERROR exiting err="conf: 1 problem\n  - RELAY_BROKERS (Relay.Brokers): required variable is not set"
```

### C2 (b) every problem in one error (relay-1)

- **Status:** Pass (took 3ms)
- **Expected:** one error that lists all of [RELAY_BROKERS RELAY_POLL_INTERVAL RELAY_BATCH_SIZE]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 11:43:19 ERROR exiting err="conf: 3 problems\n  - RELAY_POLL_INTERVAL (Relay.PollInterval): cannot parse \"often\" as time.Duration: time: invalid duration \"often\"\n  - RELAY_BATCH_SIZE (Relay.BatchSize): cannot parse \"big\" as int: strconv.ParseInt: parsing \"big\": invalid syntax\n  - RELAY_BROKERS (Relay.Brokers): required variable is not set"
```

### C2 (c) typo under the prefix (relay-1)

- **Status:** Pass (took 2ms)
- **Expected:** Strict mode rejects RELAY_BROKER with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 11:43:19 ERROR exiting err="conf: 1 problem\n  - RELAY_BROKER: unknown variable; did you mean RELAY_BROKERS?"
```

### C2 (d) required variable empty (relay-1)

- **Status:** Observed (took 3ms)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 3ms; services started=true

```text
{"time":"2026-11-29T11:43:19.809066905Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:43:19.809182043Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:43:19.809193606Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:43:19.809767102Z","level":"ERROR","msg":"start failed","service":"ledger-db","err":"start ledger-db: ledger-db: failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T11:43:19.809787775Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:43:19.809844532Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:43:19.809855244Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:43:19.809858675Z","level":"INFO","msg":"exit","goroutines":5,"err":"start ledger-db: ledger-db: failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T11:43:19.809862444Z","level":"ERROR","msg":"exiting","err":"start ledger-db: ledger-db: failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
```

### C2 (a) required variable unset (totals-consumer)

- **Status:** Pass (took 4ms)
- **Expected:** non-zero exit before any service starts; the message names TOTALS_DB_DSN
- **Observed:** exited=true code=1 after 4ms; names variable=true; services started=false

```text
2026/11/29 11:45:51 ERROR exiting err="conf: 1 problem\n  - TOTALS_DB_DSN (DB.DSN): required variable is not set"
```

### C2 (b) every problem in one error (totals-consumer)

- **Status:** Pass (took 4ms)
- **Expected:** one error that lists all of [TOTALS_DB_DSN TOTALS_ACK_WAIT TOTALS_FETCH_BATCH]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 11:45:52 ERROR exiting err="conf: 3 problems\n  - TOTALS_ACK_WAIT (Consumer.AckWait): cannot parse \"a while\" as time.Duration: time: invalid duration \"a while\"\n  - TOTALS_FETCH_BATCH (Consumer.FetchBatch): cannot parse \"lots\" as int: strconv.ParseInt: parsing \"lots\": invalid syntax\n  - TOTALS_DB_DSN (DB.DSN): required variable is not set"
```

### C2 (c) typo under the prefix (totals-consumer)

- **Status:** Pass (took 3ms)
- **Expected:** Strict mode rejects TOTALS_DURABEL with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 11:45:52 ERROR exiting err="conf: 1 problem\n  - TOTALS_DURABEL: unknown variable; did you mean TOTALS_DURABLE?"
```

### C2 (d) required variable empty (totals-consumer)

- **Status:** Observed (took 4ms)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 4ms; services started=true

```text
{"time":"2026-11-29T11:45:52.010448894Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:45:52.010623772Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:45:52.010636842Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T11:45:52.011167541Z","level":"ERROR","msg":"start failed","service":"totals-db","err":"start totals-db: totals-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T11:45:52.011185035Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:45:52.011256586Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:45:52.011267852Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:45:52.011271051Z","level":"INFO","msg":"exit","goroutines":5,"err":"start totals-db: totals-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T11:45:52.011275128Z","level":"ERROR","msg":"exiting","err":"start totals-db: totals-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
```

### C3 Secrets never leak (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 1 secrets

### C3 Secrets never leak (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets

### C3 Secrets never leak (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets

### C4 Config documentation is current (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C4 Config documentation is current (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C4 Config documentation is current (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C5 SIGTERM during startup (ledger-api)

- **Status:** Fail (took 317ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 317ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T11:40:49.225158377Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:40:49.225562877Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:40:49.225655514Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:40:49.236083223Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:40:49.236158261Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:40:49.236323825Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:40:49.236339513Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:40:49.236346094Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:40:49.236360031Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C5 SIGTERM during startup (relay-1)

- **Status:** Fail (took 288ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 288ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T11:43:24.516987118Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:43:24.51737604Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:43:24.517538409Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:43:24.525259159Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:43:24.525272367Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:43:24.525274757Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:43:24.525276705Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:43:24.525288933Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:43:24.52529061Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:24.52529801Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:24.525299904Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C5 SIGTERM during startup (totals-consumer)

- **Status:** Fail (took 368ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 368ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T11:45:58.605620679Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:45:58.605832809Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:45:58.60583907Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T11:45:58.612409667Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T11:45:58.61257865Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T11:45:58.612596214Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T11:45:58.612605726Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T11:45:58.612649125Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T11:45:58.612668566Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:45:58.613152707Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:45:58.6131897Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:45:58.613203322Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:45:58.613225643Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C6 Double signal (ledger-api)

- **Status:** Pass (took 191ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 191ms after the second signal; logged=true; load: 170 requests, statuses map[0:10 200:160], transport errors map[refused:8 reset:2], dropped 0, p50 1ms p95 1ms p99 3ms

```text
{"time":"2026-11-29T11:40:58.063445312Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:40:58.063648029Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:40:58.063673228Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:40:58.070205965Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:40:58.07022569Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:40:58.070271611Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:40:58.070283271Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:40:58.070301121Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:40:58.070556007Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T11:41:00.383125911Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:41:00.383150342Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T11:41:01.493137244Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C6 Double signal (relay-1)

- **Status:** Pass (took 165ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 165ms after the second signal; logged=true; load: 0 requests, statuses map[], transport errors map[], dropped 0, p50 0s p95 0s p99 0s

```text
{"time":"2026-11-29T11:43:33.363649354Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:43:33.363890236Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:43:33.363988455Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:43:33.371141781Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:43:33.371167403Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:43:33.371171782Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:43:33.371174428Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:43:33.371191412Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:43:33.371193957Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:33.371197281Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:33.371438817Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:43:35.696673147Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:43:35.69670722Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T11:43:36.805277439Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C6 Double signal (totals-consumer)

- **Status:** Pass (took 219ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 219ms after the second signal; logged=true; load: 172 requests, statuses map[0:12 200:160], transport errors map[eof:1 refused:10 reset:1], dropped 0, p50 1ms p95 2ms p99 3ms

```text
{"time":"2026-11-29T11:46:08.268012312Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:46:08.268101523Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T11:46:08.277168829Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T11:46:08.277239017Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T11:46:08.277251518Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T11:46:08.277266674Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T11:46:08.277295181Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T11:46:08.277711232Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:46:08.278082672Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:46:08.278524778Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:46:08.278738207Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:46:08.279406533Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T11:46:10.381784871Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:46:10.381816451Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T11:46:11.500257107Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C7 (a) handler panic (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19090/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T11:41:04.092537903Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:41:04.092739938Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:41:04.092758061Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:41:04.101758817Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:41:04.101779346Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:41:04.101830653Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:41:04.101839311Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:41:04.101844489Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:41:04.102160853Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T11:41:04.301651863Z","level":"ERROR","msg":"handler panic","method":"POST","path":"/debug/panic","panic":"debug: injected handler panic","stack":"goroutine 50 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\nmain.run.NewHTTPServer.Recover.func1.1()\n\tgithub.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform/platform.go:97 +0x89\npanic({0x8e6360?, 0x9f4960?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4b80?, 0x0?}, 0x0?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x1defb87da480?, {0x9fe200?, 0x1defb8a30000?}, 0x40ee49?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x1defb87da300?, {0x9fe200, 0x1defb8a30000}, 0x1defb8a26000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x10?, {0x9fe200, 0x1defb8a30000}, 0x1defb8a26000)\n\tnet/http/server.go:2828 +0x1c7\nmain.run.NewHTTPServer.Recover.func1({0x9fe200?, 0x1defb8a30000?}, 0x4b0273?)\n\tgithub.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform/platform.go:101 +0x5e\nnet/http.HandlerFunc.ServeHTTP(0x4812f9?, {0x9fe200?, 0x1defb8a30000?}, 0x1defb8904b68?)\n\tnet/http/server.go:2286 +0x29\nnet/http.serverHandler.ServeHTTP({0x1defb8a04040?}, {0x9fe200?, 0x1defb8a30000?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x1defb8a1e000, {0x9ff598, 0x1defb8902120})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 21\n\tnet/http/server.go:3464 +0x485\n"}
```

### C7 (b) app.Go panic (ledger-api)

- **Status:** Pass (took 215ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 215ms (wait err none); stack in JSON=true; services stopped=[debug-worker api ledger-db admin]

```text
{"time":"2026-11-29T11:41:07.491668758Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:41:07.492016445Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T11:41:07.692753217Z","level":"ERROR","msg":"service failure","err":"service background panicked: debug: injected app.Go panic","stack":"goroutine 53 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\ngithub.com/Izmno/groundwork/app.catch.func1()\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:74 +0x4a\npanic({0x8e6360?, 0x9f4980?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func3.1()\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:120 +0x25\ngithub.com/Izmno/groundwork/app.catch({0x9c8f43?, 0x0?}, 0x0?)\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:77 +0x62\ngithub.com/Izmno/groundwork/app.Go.func1()\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:54 +0x35\ncreated by github.com/Izmno/groundwork/app.Go in goroutine 51\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:53 +0x90\n"}
{"time":"2026-11-29T11:41:07.692828857Z","level":"INFO","msg":"shutdown requested","reason":"failure"}
{"time":"2026-11-29T11:41:07.692837322Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:41:07.692850906Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:41:07.692853858Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:41:07.692933587Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:41:07.692937805Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:41:07.692993049Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:41:07.693005798Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:41:07.693051854Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:41:07.693057383Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:41:07.693062032Z","level":"INFO","msg":"exit","goroutines":7,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T11:41:07.693067943Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (ledger-api)

- **Status:** Observed (took 255ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 255ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T11:41:09.976653191Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:41:09.976662523Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:41:09.976819601Z","level":"INFO","msg":"running","services":4}
panic: debug: injected bare goroutine panic

goroutine 12 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 10
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C7 (a) handler panic (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T11:43:39.165118565Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:43:39.165301542Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:43:39.165307787Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:43:39.171254724Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:43:39.171278091Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:43:39.171281311Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:43:39.171283437Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:43:39.171288919Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:43:39.171328926Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:39.171332841Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:39.171640664Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:43:39.369164902Z","level":"ERROR","msg":"handler panic","method":"POST","path":"/debug/panic","panic":"debug: injected handler panic","stack":"goroutine 13 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\nmain.run.NewHTTPServer.Recover.func2.1()\n\tgithub.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform/platform.go:97 +0x89\npanic({0x9301e0?, 0xa51a70?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0xcb80?, 0x0?}, 0x0?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x1bde3a98e180?, {0xa5b8c0?, 0x1bde3aaa40f0?}, 0x40ee49?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x1bde3a98e0c0?, {0xa5b8c0, 0x1bde3aaa40f0}, 0x1bde3aaacc80)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x10?, {0xa5b8c0, 0x1bde3aaa40f0}, 0x1bde3aaacc80)\n\tnet/http/server.go:2828 +0x1c7\nmain.run.NewHTTPServer.Recover.func2({0xa5b8c0?, 0x1bde3aaa40f0?}, 0x4b0393?)\n\tgithub.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform/platform.go:101 +0x5e\nnet/http.HandlerFunc.ServeHTTP(0x481399?, {0xa5b8c0?, 0x1bde3aaa40f0?}, 0x1bde3a7bcb68?)\n\tnet/http/server.go:2286 +0x29\nnet/http.serverHandler.ServeHTTP({0x1bde3a7b7d00?}, {0xa5b8c0?, 0x1bde3aaa40f0?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x1bde3a7f8900, {0xa5ccb8, 0x1bde3a93a180})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 19\n\tnet/http/server.go:3464 +0x485\n"}
```

### C7 (b) app.Go panic (relay-1)

- **Status:** Pass (took 184ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 184ms (wait err none); stack in JSON=true; services stopped=[debug-worker relay nats-producer ledger-db admin]

```text
{"time":"2026-11-29T11:43:42.950147532Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:43:42.950228113Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:43:42.950249389Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:43:42.950253368Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:43:42.950281783Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:43:42.950367261Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:43:42.950371707Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:43:42.950376019Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:43:42.950449482Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:43:42.950453605Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:43:42.950908257Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:43:42.951638934Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:43:42.951684127Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:43:42.951755463Z","level":"INFO","msg":"exit","goroutines":3,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T11:43:42.951777755Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (relay-1)

- **Status:** Observed (took 181ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 181ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T11:43:45.310781538Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:45.310784309Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:45.31133808Z","level":"INFO","msg":"running","services":5}
panic: debug: injected bare goroutine panic

goroutine 30 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 28
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C7 (a) handler panic (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19093/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T11:46:15.006097299Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T11:46:15.012452992Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T11:46:15.012500057Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T11:46:15.012505069Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T11:46:15.012508122Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T11:46:15.01253429Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T11:46:15.012538003Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:46:15.012586175Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:46:15.012618492Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:46:15.012634403Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:46:15.012893718Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T11:46:15.209119547Z","level":"ERROR","msg":"handler panic","method":"POST","path":"/debug/panic","panic":"debug: injected handler panic","stack":"goroutine 39 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\nmain.run.NewHTTPServer.Recover.func2.1()\n\tgithub.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform/platform.go:97 +0x89\npanic({0x930780?, 0xa53bc0?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x7b80?, 0x0?}, 0x0?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x31ad76d22840?, {0xa5d830?, 0x31ad76dcad20?}, 0x40ee49?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x31ad76d226c0?, {0xa5d830, 0x31ad76dcad20}, 0x31ad76ecd180)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x10?, {0xa5d830, 0x31ad76dcad20}, 0x31ad76ecd180)\n\tnet/http/server.go:2828 +0x1c7\nmain.run.NewHTTPServer.Recover.func2({0xa5d830?, 0x31ad76dcad20?}, 0x4b0353?)\n\tgithub.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform/platform.go:101 +0x5e\nnet/http.HandlerFunc.ServeHTTP(0x481359?, {0xa5d830?, 0x31ad76dcad20?}, 0x31ad76d07b68?)\n\tnet/http/server.go:2286 +0x29\nnet/http.serverHandler.ServeHTTP({0x31ad76ed0240?}, {0xa5d830?, 0x31ad76dcad20?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x31ad76d36bd0, {0xa5ebe8, 0x31ad76e0c780})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 14\n\tnet/http/server.go:3464 +0x485\n"}
```

### C7 (b) app.Go panic (totals-consumer)

- **Status:** Pass (took 1.053s)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 1.053s (wait err none); stack in JSON=true; services stopped=[debug-worker api consumer nats totals-db admin]

```text
{"time":"2026-11-29T11:46:19.597814266Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:46:19.59781798Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:46:19.597888086Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:46:19.59789545Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T11:46:20.405161006Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T11:46:20.405184845Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T11:46:20.405283888Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T11:46:20.405287597Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T11:46:20.405337831Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T11:46:20.405340676Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:46:20.405360902Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:46:20.405532421Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:46:20.405537782Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:46:20.405542986Z","level":"INFO","msg":"exit","goroutines":4,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T11:46:20.405552061Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (totals-consumer)

- **Status:** Observed (took 236ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 236ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T11:46:23.639873908Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:46:23.639876857Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:46:23.640353845Z","level":"INFO","msg":"running","services":6}
panic: debug: injected bare goroutine panic

goroutine 65 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 31
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C8 A worker that quietly exits (ledger-api)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T11:41:12.784822806Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:41:12.784916475Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:41:12.784969471Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:41:12.785053041Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:41:12.785155895Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:41:12.785412295Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T11:41:12.982154658Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T11:41:12.982451302Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C8 A worker that quietly exits (relay-1)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T11:43:48.004540155Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:43:48.004543021Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:43:48.004557897Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:43:48.004560322Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:48.004564451Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:48.005196687Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:43:48.200205537Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T11:43:48.200236983Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C8 A worker that quietly exits (totals-consumer)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T11:46:27.037942079Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T11:46:27.037946234Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:46:27.038023726Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:46:27.038037104Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:46:27.03808586Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:46:27.038548503Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T11:46:27.242043741Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T11:46:27.242166346Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C9 Failure during shutdown (ledger-api)

- **Status:** Fail (took 3.706s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T11:41:29.538976427Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:41:29.539190968Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T11:41:29.855209046Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:41:29.855293367Z","level":"INFO","msg":"draining","delay":"4s"}
{"time":"2026-11-29T11:41:30.861893791Z","level":"ERROR","msg":"service failure","err":"debug: injected failure via app.Fail"}
{"time":"2026-11-29T11:41:33.856076986Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:41:33.856147145Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:41:33.856151621Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:41:33.856218839Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:41:33.856222987Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:41:33.856354951Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:41:33.856361244Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:41:33.85650131Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:41:33.856522579Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:41:33.856527338Z","level":"INFO","msg":"exit","goroutines":5,"err":null}
```

### C9 Failure during shutdown (relay-1)

- **Status:** Fail (took 3.745s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T11:44:04.070905863Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:44:04.070937992Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:44:04.071019505Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:44:04.071031618Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:44:04.07104122Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:44:04.071043658Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:44:04.071066446Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:44:04.07116683Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:44:04.071170797Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:44:04.0711754Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:44:04.071232937Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:44:04.071249612Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:44:04.071322639Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:44:04.071327658Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:44:04.071332105Z","level":"INFO","msg":"exit","goroutines":6,"err":null}
```

### C9 Failure during shutdown (totals-consumer)

- **Status:** Fail (took 4.41s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T11:46:44.538995218Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:46:44.539083333Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:46:44.539156456Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:46:44.539450938Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:46:44.539552431Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T11:46:45.262613663Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T11:46:45.262637346Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T11:46:45.262749756Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T11:46:45.262825547Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T11:46:45.262816227Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:46:45.263066842Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T11:46:45.263152581Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:46:45.263305329Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:46:45.263397086Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:46:45.26340512Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### C10 Start timeout leak (ledger-api)

- **Status:** Fail (took 10.22s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T11:41:36.380770818Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:41:36.380772979Z","level":"INFO","msg":"starting","service":"debug-late-start"}
{"time":"2026-11-29T11:41:38.381201888Z","level":"ERROR","msg":"start failed","service":"debug-late-start","err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T11:41:38.381242193Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:41:38.381256264Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:41:38.381260165Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:41:38.38146355Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:41:38.38147214Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:41:38.381582185Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:41:38.381584634Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:41:38.381618943Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:41:38.381622036Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:41:38.381626471Z","level":"INFO","msg":"exit","goroutines":3,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T11:41:41.383131389Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T11:41:46.384769465Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C10 Start timeout leak (relay-1)

- **Status:** Fail (took 10.212s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T11:44:08.763105357Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:44:08.763111196Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:44:08.76311441Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:44:08.76314117Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:44:08.763337423Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:44:08.763355929Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:44:08.763361594Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:44:08.763471861Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:44:08.76351096Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:44:08.76352307Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:44:08.763739656Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:44:08.76380733Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:44:08.763813652Z","level":"INFO","msg":"exit","goroutines":2,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T11:44:11.764001252Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T11:44:16.767094989Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C10 Start timeout leak (totals-consumer)

- **Status:** Fail (took 10.214s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T11:46:49.887622714Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:46:49.88772813Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:46:49.887731585Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T11:46:49.887736174Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T11:46:49.88773897Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T11:46:49.887812286Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T11:46:49.887815283Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T11:46:49.887851746Z","level":"WARN","msg":"broker disconnected","err":""}
{"time":"2026-11-29T11:46:49.888110654Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T11:46:49.888163702Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:46:49.888245485Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:46:49.888272688Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:46:49.88828386Z","level":"INFO","msg":"exit","goroutines":2,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T11:46:52.890381475Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T11:46:57.891223819Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C11 Shutdown budget vs grace period (ledger-api)

- **Status:** Fail (took 30.348s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.348s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T11:42:19.106756464Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:42:19.106769645Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T11:42:19.106772045Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T11:42:19.106773527Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T11:42:19.1067749Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T11:42:19.106776495Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T11:42:19.106778267Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T11:42:19.106779658Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:42:19.1067811Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:42:19.107052958Z","level":"INFO","msg":"running","services":8}
{"time":"2026-11-29T11:42:19.44340449Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:42:19.443429167Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T11:42:24.447707337Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:42:39.451130189Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T11:42:39.451163408Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C11 Shutdown budget vs grace period (relay-1)

- **Status:** Fail (took 30.331s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.331s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T11:44:49.200093185Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T11:44:49.200095595Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T11:44:49.200097473Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T11:44:49.200099028Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T11:44:49.200100664Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T11:44:49.200102229Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T11:44:49.200103827Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:44:49.200106011Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:44:49.200351322Z","level":"INFO","msg":"running","services":9}
{"time":"2026-11-29T11:44:49.565322159Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:44:49.565351286Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T11:44:54.565863841Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:44:54.565924687Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:45:09.575576702Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T11:45:09.57560334Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C11 Shutdown budget vs grace period (totals-consumer)

- **Status:** Fail (took 30.34s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.34s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T11:47:30.652976147Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:47:30.652978332Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T11:47:30.652979703Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T11:47:30.652981583Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T11:47:30.652983431Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T11:47:30.652984972Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T11:47:30.65298666Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T11:47:30.652988008Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:47:30.652989585Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:47:30.653169927Z","level":"INFO","msg":"running","services":10}
{"time":"2026-11-29T11:47:30.990383343Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T11:47:30.990421225Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T11:47:35.991596129Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T11:47:51.00304592Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T11:47:51.003079312Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C12 Drain delay on a failure (ledger-api)

- **Status:** Observed (took 5.201s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.201s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
```

### C12 Drain delay on a failure (relay-1)

- **Status:** Observed (took 5.187s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.187s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
```

### C12 Drain delay on a failure (totals-consumer)

- **Status:** Observed (took 6.024s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 6.024s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
readyz +    6s  0 Get "http://localhost:19093/readyz": dial tcp 127.0.0.1:19093: connect: connection refused
```

### C13 RunFunc survives a start timeout (ledger-api)

- **Status:** Fail (took 10.021s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T11:43:04.987341473Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:43:04.987709805Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:43:04.987720545Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:43:04.997097728Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:43:04.997115163Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:43:04.997183713Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:43:04.997261894Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:43:04.997321833Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:43:04.997598711Z","level":"INFO","msg":"running","services":4}
```

### C13 RunFunc survives a start timeout (relay-1)

- **Status:** Fail (took 10.035s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T11:45:34.706016951Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T11:45:34.7062107Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:45:34.706229759Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T11:45:34.71381645Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T11:45:34.71384864Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:45:34.713862913Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:45:34.713867025Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:45:34.713875941Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:45:34.713877356Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:45:34.71388152Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:45:34.714005315Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:45:34.714185478Z","level":"INFO","msg":"running","services":5}
```

### C13 RunFunc survives a start timeout (totals-consumer)

- **Status:** Fail (took 10.15s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T11:48:17.863034889Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T11:48:17.863119686Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T11:48:17.869195686Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T11:48:17.869215623Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T11:48:17.869230182Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T11:48:17.869240406Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T11:48:17.869253432Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T11:48:17.86925554Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T11:48:17.869305138Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T11:48:17.869307217Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:48:17.86932337Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:48:17.869445973Z","level":"INFO","msg":"running","services":6}
```

### L1 SIGTERM on the relay during a burst (run 1/3) (relay-1)

- **Status:** Pass (took 178ms)
- **Expected:** relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds
- **Observed:** exit 0 after 178ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non-2xx of 14962; settled in 552ms: outbox 14962 (unsent 0), processed 14962 (duplicate deliveries 0), order violations 0, ledger net 37485715, totals net 37485715 (err none)

```text
14962 requests, statuses map[201:14962], transport errors map[], dropped 0, p50 3ms p95 5ms p99 8ms
{"time":"2026-11-29T11:48:33.965357082Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:48:33.965366712Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:48:44.305863301Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:48:44.305890776Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:48:44.305923072Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:48:44.305926277Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:48:44.305940448Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:48:44.305943822Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:48:44.305955078Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:48:44.306111122Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:48:44.306114533Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:48:44.306118126Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:48:44.306262922Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:48:44.306266973Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:48:44.306306221Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:48:44.306308666Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:48:44.306312102Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L1 SIGTERM on the relay during a burst (run 2/3) (relay-1)

- **Status:** Pass (took 263ms)
- **Expected:** relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds
- **Observed:** exit 0 after 263ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non-2xx of 14954; settled in 564ms: outbox 29916 (unsent 0), processed 29916 (duplicate deliveries 0), order violations 0, ledger net 74849303, totals net 74849303 (err none)

```text
14954 requests, statuses map[201:14954], transport errors map[], dropped 0, p50 3ms p95 6ms p99 10ms
{"time":"2026-11-29T11:49:08.232410472Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:49:08.232414887Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:49:18.669274945Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:49:18.66947795Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:49:18.669600692Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:49:18.669614718Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:49:18.669633681Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:49:18.669637912Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:49:18.66966439Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:49:18.669772902Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:49:18.669778429Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:49:18.669783188Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:49:18.669902455Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:49:18.669928702Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:49:18.669995618Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:49:18.670032222Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:49:18.670038907Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L1 SIGTERM on the relay during a burst (run 3/3) (relay-1)

- **Status:** Pass (took 232ms)
- **Expected:** relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds
- **Observed:** exit 0 after 232ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non-2xx of 14948; settled in 573ms: outbox 44864 (unsent 0), processed 44864 (duplicate deliveries 0), order violations 0, ledger net 112244338, totals net 112244338 (err none)

```text
14948 requests, statuses map[201:14948], transport errors map[], dropped 0, p50 3ms p95 5ms p99 10ms
{"time":"2026-11-29T11:49:42.173930162Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:49:42.173934416Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:49:52.745417508Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:49:52.745456742Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:49:52.745564948Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:49:52.745584355Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:49:52.745639346Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:49:52.745660214Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:49:52.745678658Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:49:52.745801733Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:49:52.745903893Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:49:52.745907477Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:49:52.7460703Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:49:52.746078367Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:49:52.746595005Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:49:52.74660324Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:49:52.746608879Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L2 Crash between publish and mark (run 1/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds
- **Observed:** relay-1 exit 137 after publishing 5 rows; duplicate deliveries absorbed by the consumer: 5; new order violations: 0; settled in 566ms: outbox 48863 (unsent 0), processed 48863 (duplicate deliveries 5), order violations 0, ledger net 122062495, totals net 122062495 (err none); load 0 non-2xx of 3999

```text
{"time":"2026-11-29T11:50:16.377828596Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:50:16.377881293Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:50:16.378216405Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:50:16.378270618Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:50:16.378796304Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:50:19.633146315Z","level":"WARN","msg":"debug: batch published, freezing before marking it sent","rows":5}
```

### L2 Crash between publish and mark (run 2/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds
- **Observed:** relay-1 exit 137 after publishing 12 rows; duplicate deliveries absorbed by the consumer: 12; new order violations: 0; settled in 578ms: outbox 52860 (unsent 0), processed 52860 (duplicate deliveries 17), order violations 0, ledger net 132064494, totals net 132064494 (err none); load 0 non-2xx of 3997

```text
{"time":"2026-11-29T11:50:40.078372518Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:50:40.078378449Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:50:40.078380409Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:50:40.078383586Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:50:40.079057526Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:50:43.549075847Z","level":"WARN","msg":"debug: batch published, freezing before marking it sent","rows":12}
```

### L2 Crash between publish and mark (run 3/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds
- **Observed:** relay-1 exit 137 after publishing 20 rows; duplicate deliveries absorbed by the consumer: 20; new order violations: 0; settled in 583ms: outbox 56859 (unsent 0), processed 56859 (duplicate deliveries 37), order violations 0, ledger net 141957348, totals net 141957348 (err none); load 0 non-2xx of 3999

```text
{"time":"2026-11-29T11:51:04.809095282Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T11:51:04.809100408Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T11:51:04.809101624Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T11:51:04.809178967Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T11:51:04.80987681Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T11:51:08.647332053Z","level":"WARN","msg":"debug: batch published, freezing before marking it sent","rows":20}
```

### L3 Broker partition (run 1/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds
- **Observed:** unsent rows 10s into the partition 1002, at 58s 5806; API 0 non-2xx of 9000; relay-1 failed attempts during the partition 17, logged 'failing' 1 time(s), 'succeeding again' 1 time(s), 'broker disconnected' 1 time(s); backlog drained and applied 23s after reconnect; new order violations 0; outbox 65859 (unsent 0), processed 65859 (duplicate deliveries 37), order violations 0, ledger net 164575353, totals net 164575353 (err none)

```text
9000 requests, statuses map[201:9000], transport errors map[], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T11:51:40.168600376Z","level":"WARN","msg":"broker disconnected","err":"EOF"}
{"time":"2026-11-29T11:51:40.269085299Z","level":"ERROR","msg":"relay batches failing","err":"publish: nats: outbound buffer limit exceeded"}
{"time":"2026-11-29T11:52:38.524370593Z","level":"INFO","msg":"broker reconnected"}
{"time":"2026-11-29T11:52:42.041819565Z","level":"INFO","msg":"relay batches succeeding again","failed_attempts":17,"after":"1m1.773s"}
```

### L3 Broker partition (run 2/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds
- **Observed:** unsent rows 10s into the partition 1008, at 58s 5812; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 17, logged 'failing' 1 time(s), 'succeeding again' 1 time(s), 'broker disconnected' 1 time(s); backlog drained and applied 23s after reconnect; new order violations 0; outbox 74858 (unsent 0), processed 74858 (duplicate deliveries 37), order violations 0, ledger net 187193932, totals net 187193932 (err none)

```text
8999 requests, statuses map[201:8999], transport errors map[], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T11:53:15.318189668Z","level":"WARN","msg":"broker disconnected","err":"EOF"}
{"time":"2026-11-29T11:53:15.359022784Z","level":"ERROR","msg":"relay batches failing","err":"publish: nats: outbound buffer limit exceeded"}
{"time":"2026-11-29T11:54:13.580110003Z","level":"INFO","msg":"broker reconnected"}
{"time":"2026-11-29T11:54:16.720231334Z","level":"INFO","msg":"relay batches succeeding again","failed_attempts":17,"after":"1m1.361s"}
```

### L3 Broker partition (run 3/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds
- **Observed:** unsent rows 10s into the partition 1004, at 58s 5807; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 17, logged 'failing' 1 time(s), 'succeeding again' 1 time(s), 'broker disconnected' 1 time(s); backlog drained and applied 22s after reconnect; new order violations 0; outbox 83857 (unsent 0), processed 83857 (duplicate deliveries 37), order violations 0, ledger net 209795507, totals net 209795507 (err none)

```text
8999 requests, statuses map[201:8999], transport errors map[], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T11:54:50.131558062Z","level":"WARN","msg":"broker disconnected","err":"EOF"}
{"time":"2026-11-29T11:54:50.206038284Z","level":"ERROR","msg":"relay batches failing","err":"publish: nats: outbound buffer limit exceeded"}
{"time":"2026-11-29T11:55:48.387106226Z","level":"INFO","msg":"broker reconnected"}
{"time":"2026-11-29T11:55:51.826166031Z","level":"INFO","msg":"relay batches succeeding again","failed_attempts":17,"after":"1m1.62s"}
```

### L4 Stop ordering in the combined binary (run 1/3) (ledger-combined)

- **Status:** Pass (took 251ms)
- **Expected:** stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds
- **Observed:** exit 0 after 251ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 86299 (unsent 0), processed 86299 (duplicate deliveries 37), order violations 0, ledger net 215829517, totals net 215829517 (err none)

```text
2820 requests, statuses map[0:378 201:2442], transport errors map[eof:8 refused:360 reset:10], dropped 0, p50 2ms p95 3ms p99 5ms
{"time":"2026-11-29T11:56:16.765421881Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:56:16.765424932Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:56:25.11098913Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:56:25.111074232Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:56:25.111080556Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:56:25.113043516Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:56:25.113222329Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:56:25.119457011Z","level":"INFO","msg":"relay: in-flight batch completed during shutdown","rows":1}
{"time":"2026-11-29T11:56:25.119478714Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:56:25.119485572Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:56:25.11958825Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:56:25.119741752Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:56:25.119750486Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:56:25.119791507Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:56:25.120595283Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:56:25.120807413Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:56:25.121290596Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:56:25.121330557Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:56:25.121423281Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L4 Stop ordering in the combined binary (run 2/3) (ledger-combined)

- **Status:** Pass (took 212ms)
- **Expected:** stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds
- **Observed:** exit 0 after 212ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 88737 (unsent 0), processed 88737 (duplicate deliveries 37), order violations 0, ledger net 221936890, totals net 221936890 (err none)

```text
2804 requests, statuses map[0:366 201:2438], transport errors map[eof:4 refused:355 reset:7], dropped 0, p50 2ms p95 4ms p99 6ms
{"time":"2026-11-29T11:56:34.728886083Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:56:34.728890059Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:56:43.061132436Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:56:43.061152194Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:56:43.061162612Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:56:43.06116625Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:56:43.062605571Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:56:43.062755979Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:56:43.062770251Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:56:43.062772286Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:56:43.062788761Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:56:43.063511558Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:56:43.063525799Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:56:43.063530793Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:56:43.064885761Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:56:43.064903891Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:56:43.065150288Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:56:43.065156913Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:56:43.065189079Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L4 Stop ordering in the combined binary (run 3/3) (ledger-combined)

- **Status:** Pass (took 236ms)
- **Expected:** stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds
- **Observed:** exit 0 after 236ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 91168 (unsent 0), processed 91168 (duplicate deliveries 37), order violations 0, ledger net 228041174, totals net 228041174 (err none)

```text
2803 requests, statuses map[0:372 201:2431], transport errors map[eof:7 refused:358 reset:7], dropped 0, p50 2ms p95 4ms p99 6ms
{"time":"2026-11-29T11:56:52.699930579Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:56:52.699933785Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:57:01.00411824Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:57:01.004139267Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:57:01.004143483Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:57:01.004440339Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:57:01.012169814Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:57:01.012198326Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:57:01.012223349Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:57:01.012227491Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:57:01.01224334Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:57:01.012353225Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:57:01.012368712Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:57:01.012373159Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:57:01.012575926Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:57:01.012595215Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:57:01.012642773Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:57:01.012659499Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:57:01.01269342Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L4b Wrong registration order in the combined binary (run 1/3) (ledger-combined)

- **Status:** Observed (took 214ms)
- **Expected:** with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable
- **Observed:** exit 0 after 214ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 93605 (unsent 0), processed 93605 (duplicate deliveries 37), order violations 0, ledger net 234017616, totals net 234017616 (err none)

```text
2806 requests, statuses map[0:369 201:2437], transport errors map[eof:7 refused:358 reset:4], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T11:57:10.691543757Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:57:10.691545822Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:57:19.028819177Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:57:19.028840632Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:57:19.028848566Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:57:19.028851941Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:57:19.030117501Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:57:19.030364647Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:57:19.03086499Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:57:19.030956817Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:57:19.031142024Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:57:19.031212284Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:57:19.0314052Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:57:19.031516959Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:57:19.031690909Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:57:19.031849968Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:57:19.031963962Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:57:19.03202156Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:57:19.032052268Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L4b Wrong registration order in the combined binary (run 2/3) (ledger-combined)

- **Status:** Observed (took 240ms)
- **Expected:** with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable
- **Observed:** exit 0 after 240ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 1; 5xx responses after SIGTERM 1; outbox 96043 (unsent 0), processed 96043 (duplicate deliveries 37), order violations 0, ledger net 240193570, totals net 240193570 (err none)

```text
2813 requests, statuses map[0:374 201:2438 503:1], transport errors map[eof:7 other:1 refused:362 reset:4], dropped 0, p50 2ms p95 3ms p99 5ms
{"time":"2026-11-29T11:57:28.651129741Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:57:28.651131684Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:57:36.985027534Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:57:36.985049562Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T11:57:36.985057899Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:57:36.985060691Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:57:36.988874458Z","level":"ERROR","msg":"request failed","step":"begin","err":"closed pool"}
{"time":"2026-11-29T11:57:36.989128887Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:57:36.989150358Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:57:36.989482562Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:57:36.989489823Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:57:36.989496152Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:57:36.989498524Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:57:36.989507691Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:57:36.989591357Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:57:36.989596822Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:57:36.989600037Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:57:36.989762403Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:57:36.989829816Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:57:36.989845799Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L4b Wrong registration order in the combined binary (run 3/3) (ledger-combined)

- **Status:** Observed (took 224ms)
- **Expected:** with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable
- **Observed:** exit 0 after 224ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 3; 5xx responses after SIGTERM 3; outbox 98479 (unsent 0), processed 98479 (duplicate deliveries 37), order violations 0, ledger net 246239189, totals net 246239189 (err none)

```text
2805 requests, statuses map[0:366 201:2436 503:3], transport errors map[eof:7 refused:354 reset:5], dropped 0, p50 2ms p95 3ms p99 4ms
{"time":"2026-11-29T11:57:46.595739084Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T11:57:46.595741721Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T11:57:54.924525158Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T11:57:54.924626872Z","level":"INFO","msg":"relay: in-flight batch completed during shutdown","rows":2}
{"time":"2026-11-29T11:57:54.924643915Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T11:57:54.924648815Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T11:57:54.925609162Z","level":"ERROR","msg":"request failed","step":"begin","err":"closed pool"}
{"time":"2026-11-29T11:57:54.929814667Z","level":"ERROR","msg":"request failed","step":"begin","err":"closed pool"}
{"time":"2026-11-29T11:57:54.934270431Z","level":"ERROR","msg":"request failed","step":"begin","err":"closed pool"}
{"time":"2026-11-29T11:57:54.934905657Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T11:57:54.934969234Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T11:57:54.935576708Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T11:57:54.935725146Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T11:57:54.935744062Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T11:57:54.935747005Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T11:57:54.935755614Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T11:57:54.935835077Z","level":"INFO","msg":"producer closed"}
{"time":"2026-11-29T11:57:54.935837932Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T11:57:54.935840435Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T11:57:54.935996372Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T11:57:54.936058358Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T11:57:54.936065737Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L5 Consumer DB failure (run 1/3) (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds
- **Observed:** apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxic was removed; new order violations 0; API 0 non-2xx of 5000; outbox 103479 (unsent 0), processed 103479 (duplicate deliveries 37), order violations 0, ledger net 258908304, totals net 258908304 (err none)

```text
{"time":"2026-11-29T11:58:13.990057805Z","level":"ERROR","msg":"totals apply failing","err":"timeout: context deadline exceeded"}
{"time":"2026-11-29T11:58:46.971914973Z","level":"INFO","msg":"totals apply succeeding again","failed_attempts":7,"after":"32.982s"}
```

### L5 Consumer DB failure (run 2/3) (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds
- **Observed:** apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxic was removed; new order violations 0; API 0 non-2xx of 4999; outbox 108478 (unsent 0), processed 108478 (duplicate deliveries 37), order violations 0, ledger net 271261425, totals net 271261425 (err none)

```text
{"time":"2026-11-29T11:59:08.248228947Z","level":"ERROR","msg":"totals apply failing","err":"timeout: context deadline exceeded"}
{"time":"2026-11-29T11:59:41.191154299Z","level":"INFO","msg":"totals apply succeeding again","failed_attempts":7,"after":"32.943s"}
```

### L5 Consumer DB failure (run 3/3) (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds
- **Observed:** apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxic was removed; new order violations 0; API 0 non-2xx of 5000; outbox 113478 (unsent 0), processed 113478 (duplicate deliveries 38), order violations 0, ledger net 283741690, totals net 283741690 (err none)

```text
{"time":"2026-11-29T12:00:02.517799083Z","level":"ERROR","msg":"totals apply failing","err":"timeout: context deadline exceeded"}
{"time":"2026-11-29T12:00:35.499074444Z","level":"INFO","msg":"totals apply succeeding again","failed_attempts":7,"after":"32.981s"}
```

### L6 Duplicate idempotency keys under concurrency (run 1/3) (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** exactly one charge; the other 49 are identical replays or 409s
- **Observed:** first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777)

### L6 Duplicate idempotency keys under concurrency (run 2/3) (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** exactly one charge; the other 49 are identical replays or 409s
- **Observed:** first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777)

### L6 Duplicate idempotency keys under concurrency (run 3/3) (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** exactly one charge; the other 49 are identical replays or 409s
- **Observed:** first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777)

### L7 Config validation (RELAY_BROKERS also set) (relay)

- **Status:** Pass (took 0s)
- **Expected:** one error listing all three problems, naming each variable, with a did-you-mean RELAY_BROKERS hint
- **Observed:** exit 1 (err exit status 1); header "2 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=true, hint=true

```text
2026/11/29 12:00:56 ERROR exiting err="conf: 2 problems\n  - RELAY (Relay): RELAY_POLL_INTERVAL: poll interval 1ms is below the 10ms minimum\nRELAY_BATCH_SIZE: batch size 5000 is outside 1..1000\n  - RELAY_BROKER: unknown variable; did you mean RELAY_BROKERS?"
```

### L7 Config validation (RELAY_BROKERS missing, the typo replaced it) (relay)

- **Status:** Pass (took 0s)
- **Expected:** one error listing all three problems, naming each variable, with a did-you-mean RELAY_BROKERS hint
- **Observed:** exit 1 (err exit status 1); header "3 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=true, hint=true

```text
2026/11/29 12:00:56 ERROR exiting err="conf: 3 problems\n  - RELAY_BROKERS (Relay.Brokers): required variable is not set\n  - RELAY (Relay): RELAY_POLL_INTERVAL: poll interval 1ms is below the 10ms minimum\nRELAY_BATCH_SIZE: batch size 5000 is outside 1..1000\n  - RELAY_BROKER: unknown variable; did you mean RELAY_BROKERS?"
```

### L8 FromCloser producer flush during stop (run 1/3) (relay-1)

- **Status:** Fail (took 20.209s)
- **Expected:** the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost
- **Observed:** exit 1 after 20.209s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 114757 (unsent 0), processed 114757 (duplicate deliveries 43), order violations 43, ledger net 286925599, totals net 286925599 (err none)
- **Suspect:** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**

```text
{"time":"2026-11-29T12:01:00.558552765Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T12:01:00.558577186Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T12:01:06.403922804Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T12:01:06.403990034Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T12:01:06.404002016Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T12:01:11.40764225Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: context canceled"}
{"time":"2026-11-29T12:01:11.40771512Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T12:01:11.407724053Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T12:01:11.40777401Z","level":"INFO","msg":"producer flushing","pending_acks":5}
{"time":"2026-11-29T12:01:26.419120238Z","level":"ERROR","msg":"stop failed","service":"nats-producer","err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T12:01:26.419157479Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T12:01:26.4193479Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T12:01:26.419366759Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T12:01:26.419498037Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T12:01:26.419503086Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T12:01:26.419510495Z","level":"INFO","msg":"exit","goroutines":10,"err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T12:01:26.41952012Z","level":"ERROR","msg":"exiting","err":"stop nats-producer: context deadline exceeded"}
```

### L8 FromCloser producer flush during stop (run 2/3) (relay-1)

- **Status:** Fail (took 20.206s)
- **Expected:** the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost
- **Observed:** exit 1 after 20.206s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 116035 (unsent 0), processed 116035 (duplicate deliveries 48), order violations 67, ledger net 290070167, totals net 290070167 (err none)
- **Suspect:** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**

```text
{"time":"2026-11-29T12:02:03.34585443Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T12:02:03.34586039Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T12:02:09.066138073Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T12:02:09.066270851Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T12:02:09.06635648Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T12:02:14.067586829Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: context canceled"}
{"time":"2026-11-29T12:02:14.067672451Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T12:02:14.067679898Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T12:02:14.067700255Z","level":"INFO","msg":"producer flushing","pending_acks":5}
{"time":"2026-11-29T12:02:29.079059506Z","level":"ERROR","msg":"stop failed","service":"nats-producer","err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T12:02:29.079093826Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T12:02:29.079313982Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T12:02:29.079362994Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T12:02:29.082470688Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T12:02:29.082496302Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T12:02:29.082505814Z","level":"INFO","msg":"exit","goroutines":11,"err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T12:02:29.082516606Z","level":"ERROR","msg":"exiting","err":"stop nats-producer: context deadline exceeded"}
```

### L8 FromCloser producer flush during stop (run 3/3) (relay-1)

- **Status:** Fail (took 20.211s)
- **Expected:** the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost
- **Observed:** exit 1 after 20.211s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 117312 (unsent 0), processed 117312 (duplicate deliveries 53), order violations 68, ledger net 293258515, totals net 293258515 (err none)
- **Suspect:** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**

```text
{"time":"2026-11-29T12:03:05.890172013Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T12:03:05.89017824Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T12:03:11.916656839Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T12:03:11.916711147Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T12:03:11.916733973Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T12:03:16.919660012Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: context canceled"}
{"time":"2026-11-29T12:03:16.919721159Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T12:03:16.919728516Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T12:03:16.919752884Z","level":"INFO","msg":"producer flushing","pending_acks":5}
{"time":"2026-11-29T12:03:31.923021252Z","level":"ERROR","msg":"stop failed","service":"nats-producer","err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T12:03:31.923049387Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T12:03:31.923194452Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T12:03:31.92320121Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T12:03:31.923393318Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T12:03:31.923406335Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T12:03:31.923487611Z","level":"INFO","msg":"exit","goroutines":10,"err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T12:03:31.923511931Z","level":"ERROR","msg":"exiting","err":"stop nats-producer: context deadline exceeded"}
```

### L9 Relay flush failure during stop sets the exit code (run 1/3) (relay-1)

- **Status:** Fail (took 2.413s)
- **Expected:** a relay whose final batch fails during stop makes the process exit non-zero
- **Observed:** exit 0 after 2.413s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 117739 (unsent 0), processed 117739 (duplicate deliveries 158), order violations 68, ledger net 294341229, totals net 294341229 (err none)
- **Suspect:** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

```text
{"time":"2026-11-29T12:04:15.560568733Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T12:04:15.560589499Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T12:04:15.56059185Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T12:04:17.807750861Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T12:04:17.807833519Z","level":"ERROR","msg":"service failure","err":"relay: in-flight batch failed during shutdown: publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T12:04:17.807855858Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T12:04:17.807862328Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T12:04:17.807951746Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T12:04:17.807954804Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T12:04:17.807993967Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T12:04:17.807998881Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T12:04:17.80804661Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T12:04:17.80844328Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T12:04:17.808664425Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L9 Relay flush failure during stop sets the exit code (run 2/3) (relay-1)

- **Status:** Fail (took 2.379s)
- **Expected:** a relay whose final batch fails during stop makes the process exit non-zero
- **Observed:** exit 0 after 2.379s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118165 (unsent 0), processed 118165 (duplicate deliveries 213), order violations 68, ledger net 295377324, totals net 295377324 (err none)
- **Suspect:** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

```text
{"time":"2026-11-29T12:04:31.731389367Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T12:04:31.731551823Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T12:04:31.731555529Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T12:04:33.951197653Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T12:04:33.951253227Z","level":"ERROR","msg":"service failure","err":"relay: in-flight batch failed during shutdown: publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T12:04:33.951270705Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T12:04:33.951276447Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T12:04:33.951400931Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T12:04:33.951435432Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T12:04:33.951778908Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T12:04:33.951791953Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T12:04:33.951866483Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T12:04:33.951870126Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T12:04:33.951875344Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L9 Relay flush failure during stop sets the exit code (run 3/3) (relay-1)

- **Status:** Fail (took 2.41s)
- **Expected:** a relay whose final batch fails during stop makes the process exit non-zero
- **Observed:** exit 0 after 2.41s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118594 (unsent 0), processed 118594 (duplicate deliveries 318), order violations 68, ledger net 296455707, totals net 296455707 (err none)
- **Suspect:** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

```text
{"time":"2026-11-29T12:04:48.595678618Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T12:04:48.595707499Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T12:04:48.595712132Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T12:04:50.820029989Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T12:04:50.820079677Z","level":"ERROR","msg":"service failure","err":"relay: in-flight batch failed during shutdown: publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T12:04:50.82009539Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T12:04:50.820100884Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T12:04:50.82021077Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T12:04:50.820214168Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T12:04:50.820260702Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T12:04:50.82027289Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T12:04:50.820319657Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T12:04:50.82032441Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T12:04:50.820673446Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

## Suspects

- **C5 (ledger-api):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C5 (relay-1):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C5 (totals-consumer):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C8 (ledger-api):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C8 (relay-1):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C8 (totals-consumer):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C9 (ledger-api):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C9 (relay-1):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C9 (totals-consumer):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C10 (ledger-api):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C10 (relay-1):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C10 (totals-consumer):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C11 (ledger-api):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C11 (relay-1):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C11 (totals-consumer):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C13 (ledger-api):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **C13 (relay-1):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **C13 (totals-consumer):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **L8 (relay-1):** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**
- **L8 (relay-1):** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**
- **L8 (relay-1):** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**
- **L9 (relay-1):** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**
- **L9 (relay-1):** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**
- **L9 (relay-1):** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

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

## Extra-code ledger

Non-business code in the re-implemented binaries (1,409 lines in total in `cmd/` and `internal/`). The fault-injection contract and the checks are not counted. Line counts are approximate.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/platform/platform.go` | `HTTPServer` adapter (listen in Start, Serve with `app.Fail`, `Shutdown` in Stop, `ErrorLog` to slog) | 40 | groundwork (`app` or an `apphttp` module); third time written |
| `internal/platform/platform.go` | `Recover` middleware: handler panic as one JSON line with the stack | 18 | groundwork (with the HTTP service) |
| `internal/platform/platform.go` | `Admin`: `/healthz`, `/readyz` from `app.State()` plus named checks | 25 | groundwork |
| `internal/platform/platform.go` | `Lifecycle` config and `Setup` applying it to the App built by `app.Main` | 25 | groundwork (config-aware `Main`) |
| `internal/platform/platform.go` | `DB` config and `Pool` service (lazy pool built in `main`, ping in Start, Close in Stop, DSN parse errors scrubbed) | 50 | integration module (`groundwork/pgx`) |
| `internal/platform/platform.go` | `Broker` config and `Connect` (retry forever, no reconnect buffer, disconnect/reconnect logs), `NATSCheck` | 45 | integration module (`groundwork/nats`) |
| `internal/platform/platform.go` | `Flapper`: log once on failure, once on recovery with attempt count | 30 | groundwork (logging helper) |
| `internal/platform/platform.go` | `Backoff`, `Sleep(ctx, d)` | 30 | groundwork (`retry`) |
| `internal/relay/relay.go` | `Validate` with hand-written variable names | 12 | groundwork (`conf` field errors) |
| `internal/relay/relay.go` | Shutdown-aware batch context (`WithoutCancel`, `AfterFunc`, timer, `RELAY_SHUTDOWN_GRACE`) | 14 | groundwork (stop-requested signal for `RunFunc`) |
| `internal/relay/relay.go` | `Producer.Close`: wait for async acks, close, wrapped in `FromCloser` | 10 | integration module; needs a context-aware closer |
| `internal/relay/relay.go` | Relay loop scaffolding (stream ensure, backoff, state logging, shutdown outcome logging) | 45 | service |
| `internal/totals/consumer.go` | Consumer loop scaffolding (setup with retry, fetch, retry-in-place with `InProgress`, stop on shutdown) | 60 | service |
| `cmd/totals-consumer/main.go` | `closer` adapter for `nats.Conn.Close()` | 4 | groundwork (`FromCloseFunc`) |
| `cmd/*/main.go` (4) | Registration order planned by hand as reverse stop order | 4 × 3 | groundwork (stop dependencies or a logged stop plan) |

About 420 lines of non-business code (first run: about 520), of which about 300 are candidates for groundwork or an integration module. The difference is mostly packaging (one `platform.go` instead of five files, no jitter, no bounded pool close), not a different need.
