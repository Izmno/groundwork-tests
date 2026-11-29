# Run 2026-11-29: ledger-relay

## Summary

- Scenario: ledger-relay
- groundwork: `v0.0.0-20261129063027-704c0c200a62`
- Go: go1.26.0
- Started: 2026-11-29T09:31:23Z

Results: 45 pass, 24 fail, 2 partial, 12 observed, 0 error, 0 skipped.

The money stayed correct in every run: after each of the 27 scenario check runs (L1 to L9, three times each, about 118,000 events), the sum of card balance changes equalled the sum of merchant totals, every outbox row was marked sent, every event was applied exactly once (up to 310 redelivered duplicates were absorbed) and no card's events were applied out of order. Those guarantees come from the service's SQL and broker design, not from groundwork. Groundwork's part held up where the happy path is concerned: registration order alone produced the right stop order in the combined binary (L4), SIGTERM on a relay mid-burst was clean in about 0.2s (L1), and `conf` reported every config problem in one error with a did-you-mean hint (L7). It failed on both suspects this scenario was written for. A producer registered with `FromCloser` whose flush blocks cannot be bounded from its side and is simply abandoned at the stop deadline (L8, confirmed). A relay whose final batch fails during shutdown is logged as a service failure but the process exits 0 (L9, confirmed), so an orchestrator cannot tell a lost flush from a clean stop. Getting the registration order wrong is nearly invisible: the DB pool stopped first, the process still exited 0, and the only trace was 0 to 3 failed requests and as many ERROR lines (L4b). The common checks reproduced the six known `app` bugs from the canary run (C5, C8, C9, C10, C11, C13) on all three services, and the run found one new `conf` bug: a `Validate` method promoted through an embedded config struct runs twice.

## Check results

| Check | Target | Status | Observed |
| --- | --- | --- | --- |
| C1 Clean start and stop | ledger-api | Pass | exit 0 after 322ms; start order [admin ledger-db api debug-worker]; stop order [debug-worker api ledger-db admin]; goroutines at exit 4 |
| C1 Clean start and stop | relay-1 | Pass | exit 0 after 289ms; start order [admin ledger-db nats-producer relay debug-worker]; stop order [debug-worker relay nats-producer ledger-db admin]; goroutines... |
| C1 Clean start and stop | totals-consumer | Pass | exit 0 after 983ms; start order [admin totals-db nats consumer api debug-worker]; stop order [debug-worker api consumer nats totals-db admin]; goroutines at ... |
| C2 (a) required variable unset | ledger-api | Pass | exited=true code=1 after 4ms; names variable=true; services started=false |
| C2 (b) every problem in one error | ledger-api | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | ledger-api | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | ledger-api | Observed | exited with code 1 after 3.006s; services started=true |
| C2 (a) required variable unset | relay-1 | Pass | exited=true code=1 after 3ms; names variable=true; services started=false |
| C2 (b) every problem in one error | relay-1 | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | relay-1 | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | relay-1 | Observed | exited with code 1 after 3.004s; services started=true |
| C2 (a) required variable unset | totals-consumer | Pass | exited=true code=1 after 3ms; names variable=true; services started=false |
| C2 (b) every problem in one error | totals-consumer | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | totals-consumer | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | totals-consumer | Observed | exited with code 1 after 3.005s; services started=true |
| C3 Secrets never leak | ledger-api | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 1 secrets |
| C3 Secrets never leak | relay-1 | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets |
| C3 Secrets never leak | totals-consumer | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets |
| C4 Config documentation is current | ledger-api | Pass | both match |
| C4 Config documentation is current | relay-1 | Pass | both match |
| C4 Config documentation is current | totals-consumer | Pass | both match |
| C5 SIGTERM during startup | ledger-api | Fail | exit 2 after 348ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C5 SIGTERM during startup | relay-1 | Fail | exit 2 after 295ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C5 SIGTERM during startup | totals-consumer | Fail | exit 2 after 351ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C6 Double signal | ledger-api | Pass | exit 1 200ms after the second signal; logged=true; load: 170 requests, statuses map[0:10 200:160], transport errors map[eof:1 refused:8 reset:1], dropped 0, ... |
| C6 Double signal | relay-1 | Pass | exit 1 164ms after the second signal; logged=true; load: 0 requests, statuses map[], transport errors map[], dropped 0, p50 0s p95 0s p99 0s |
| C6 Double signal | totals-consumer | Pass | exit 1 201ms after the second signal; logged=true; load: 170 requests, statuses map[0:10 200:160], transport errors map[eof:1 refused:9], dropped 0, p50 1ms ... |
| C7 (a) handler panic | ledger-api | Pass | response 0 (err Post "http://localhost:19090/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | ledger-api | Pass | exit 1 after 217ms (wait err none); stack in JSON=true; services stopped=[debug-worker api ledger-db admin] |
| C7 (c) bare goroutine panic | ledger-api | Observed | exit 2 after 210ms (wait err none); raw crash dump=true; services stopped=[] |
| C7 (a) handler panic | relay-1 | Pass | response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | relay-1 | Pass | exit 1 after 178ms (wait err none); stack in JSON=true; services stopped=[debug-worker relay nats-producer ledger-db admin] |
| C7 (c) bare goroutine panic | relay-1 | Observed | exit 2 after 166ms (wait err none); raw crash dump=true; services stopped=[] |
| C7 (a) handler panic | totals-consumer | Pass | response 0 (err Post "http://localhost:19093/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | totals-consumer | Pass | exit 1 after 1.002s (wait err none); stack in JSON=true; services stopped=[debug-worker api consumer nats totals-db admin] |
| C7 (c) bare goroutine panic | totals-consumer | Observed | exit 2 after 220ms (wait err none); raw crash dump=true; services stopped=[] |
| C8 A worker that quietly exits | ledger-api | Fail | after 5s: running=true, ready=true |
| C8 A worker that quietly exits | relay-1 | Fail | after 5s: running=true, ready=true |
| C8 A worker that quietly exits | totals-consumer | Fail | after 5s: running=true, ready=true |
| C9 Failure during shutdown | ledger-api | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C9 Failure during shutdown | relay-1 | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C9 Failure during shutdown | totals-consumer | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C10 Start timeout leak | ledger-api | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C10 Start timeout leak | relay-1 | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C10 Start timeout leak | totals-consumer | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C11 Shutdown budget vs grace period | ledger-api | Fail | 4 slow services + 5s drain: exit 137 after 30.317s |
| C11 Shutdown budget vs grace period | relay-1 | Fail | 4 slow services + 5s drain: exit 137 after 30.269s |
| C11 Shutdown budget vs grace period | totals-consumer | Fail | 4 slow services + 5s drain: exit 137 after 30.323s |
| C12 Drain delay on a failure | ledger-api | Observed | exit 1 after 5.204s; drain delay applied=true |
| C12 Drain delay on a failure | relay-1 | Observed | exit 1 after 5.171s; drain delay applied=true |
| C12 Drain delay on a failure | totals-consumer | Observed | exit 1 after 6.032s; drain delay applied=true |
| C13 RunFunc survives a start timeout | ledger-api | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| C13 RunFunc survives a start timeout | relay-1 | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| C13 RunFunc survives a start timeout | totals-consumer | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| L1 SIGTERM on the relay during a burst (run 1/3) | relay-1 | Pass | exit 0 after 209ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non... |
| L1 SIGTERM on the relay during a burst (run 2/3) | relay-1 | Pass | exit 0 after 226ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non... |
| L1 SIGTERM on the relay during a burst (run 3/3) | relay-1 | Pass | exit 0 after 225ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non... |
| L2 Crash between publish and mark (run 1/3) | relay-1 | Pass | relay-1 exit 137 after publishing 11 rows; duplicate deliveries absorbed by the consumer: 11; new order violations: 0; settled in 1.133s: outbox 48918 (unsen... |
| L2 Crash between publish and mark (run 2/3) | relay-1 | Pass | relay-1 exit 137 after publishing 20 rows; duplicate deliveries absorbed by the consumer: 20; new order violations: 0; settled in 1.11s: outbox 52917 (unsent... |
| L2 Crash between publish and mark (run 3/3) | relay-1 | Pass | relay-1 exit 137 after publishing 16 rows; duplicate deliveries absorbed by the consumer: 16; new order violations: 0; settled in 1.118s: outbox 56916 (unsen... |
| L3 Broker partition (run 1/3) | relay-1 | Pass | unsent rows 10s into the partition 1002, at 58s 5806; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 22, logged 'failing' 1 time(s), 'su... |
| L3 Broker partition (run 2/3) | relay-1 | Pass | unsent rows 10s into the partition 1007, at 58s 5811; API 0 non-2xx of 9000; relay-1 failed attempts during the partition 20, logged 'failing' 1 time(s), 'su... |
| L3 Broker partition (run 3/3) | relay-1 | Pass | unsent rows 10s into the partition 1006, at 58s 5810; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 21, logged 'failing' 1 time(s), 'su... |
| L4 Stop ordering in the combined binary (run 1/3) | ledger-combined | Pass | exit 0 after 238ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4 Stop ordering in the combined binary (run 2/3) | ledger-combined | Pass | exit 0 after 230ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4 Stop ordering in the combined binary (run 3/3) | ledger-combined | Pass | exit 0 after 250ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4b Wrong registration order in the combined binary (run 1/3) | ledger-combined | Observed | exit 0 after 256ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4b Wrong registration order in the combined binary (run 2/3) | ledger-combined | Observed | exit 0 after 212ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L4b Wrong registration order in the combined binary (run 3/3) | ledger-combined | Observed | exit 0 after 231ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIG... |
| L5 Consumer DB failure (run 1/3) | totals-consumer | Pass | apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxi... |
| L5 Consumer DB failure (run 2/3) | totals-consumer | Pass | apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxi... |
| L5 Consumer DB failure (run 3/3) | totals-consumer | Pass | apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxi... |
| L6 Duplicate idempotency keys under concurrency (run 1/3) | ledger-api | Pass | first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777) |
| L6 Duplicate idempotency keys under concurrency (run 2/3) | ledger-api | Pass | first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777) |
| L6 Duplicate idempotency keys under concurrency (run 3/3) | ledger-api | Pass | first 1, replays 49 (bodies identical=true), 409 0, other 0; balance moved by 777 (one charge is 777) |
| L7 Config validation (RELAY_BROKERS also set) | relay | Partial | exit 1 (err exit status 1); header "2 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=false, hint=... |
| L7 Config validation (RELAY_BROKERS missing, the typo replaced it) | relay | Partial | exit 1 (err exit status 1); header "3 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=false, hint=... |
| L8 FromCloser producer flush during stop (run 1/3) | relay-1 | Fail | exit 1 after 20.207s; pending acks at Close 6; Close returned=false; stop abandoned at the deadline=true; outbox 114811 (unsent 0), processed 114811 (duplica... |
| L8 FromCloser producer flush during stop (run 2/3) | relay-1 | Fail | exit 1 after 20.194s; pending acks at Close 6; Close returned=false; stop abandoned at the deadline=true; outbox 116087 (unsent 0), processed 116087 (duplica... |
| L8 FromCloser producer flush during stop (run 3/3) | relay-1 | Fail | exit 1 after 20.174s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 117363 (unsent 0), processed 117363 (duplica... |
| L9 Relay flush failure during stop sets the exit code (run 1/3) | relay-1 | Fail | exit 0 after 2.332s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 117788 (unsent 0), processed 117788 (duplic... |
| L9 Relay flush failure during stop sets the exit code (run 2/3) | relay-1 | Fail | exit 0 after 2.22s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118216 (unsent 0), processed 118216 (duplica... |
| L9 Relay flush failure during stop sets the exit code (run 3/3) | relay-1 | Fail | exit 0 after 2.304s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118643 (unsent 0), processed 118643 (duplic... |

### C1 Clean start and stop (ledger-api)

- **Status:** Pass (took 322ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 322ms; start order [admin ledger-db api debug-worker]; stop order [debug-worker api ledger-db admin]; goroutines at exit 4

```text
{"time":"2026-11-29T09:31:29.172040377Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:31:29.172315665Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:31:29.172359612Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:31:29.183823552Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:31:29.18389766Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:31:29.183948358Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:31:29.184007424Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:31:29.184051319Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:29.18426819Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T09:31:29.523361084Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:31:29.523461429Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:31:29.523503829Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:31:29.523509303Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:31:29.523592575Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:31:29.523614078Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:31:29.52395073Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:31:29.523957513Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:31:29.523999875Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:31:29.524015176Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:31:29.524021687Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C1 Clean start and stop (relay-1)

- **Status:** Pass (took 289ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 289ms; start order [admin ledger-db nats-producer relay debug-worker]; stop order [debug-worker relay nats-producer ledger-db admin]; goroutines at exit 4

```text
{"time":"2026-11-29T09:33:56.327733944Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:33:56.327903664Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:33:56.327909316Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:33:56.335575918Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:33:56.335598431Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:33:56.335602416Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:33:56.335605051Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:33:56.335621008Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:33:56.335623476Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:33:56.335627293Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:33:56.335891338Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:33:56.66298692Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:33:56.663077345Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:33:56.663095569Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:33:56.663107894Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:33:56.663110179Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:33:56.663217131Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:33:56.663239899Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:33:56.663256524Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:33:56.663428148Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:33:56.663432884Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:33:56.663436602Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:33:56.663414321Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:33:56.66347966Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:33:56.663482799Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:33:56.663543536Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:33:56.663548332Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:33:56.663552484Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C1 Clean start and stop (totals-consumer)

- **Status:** Pass (took 983ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 983ms; start order [admin totals-db nats consumer api debug-worker]; stop order [debug-worker api consumer nats totals-db admin]; goroutines at exit 4

```text
{"time":"2026-11-29T09:36:23.836622212Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:36:23.836742379Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:36:23.836746622Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T09:36:23.842961355Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T09:36:23.84297877Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:36:23.842981706Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:36:23.842983836Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T09:36:23.843000684Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T09:36:23.843003391Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:36:23.843033368Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:36:23.843035005Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:23.843038062Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:23.843298606Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:36:24.174809553Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:36:24.174838392Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:36:24.174876766Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:36:24.174881482Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:36:24.174954656Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:36:24.174965738Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T09:36:24.847925179Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T09:36:24.847952062Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:36:24.848115085Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:36:24.848134842Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T09:36:24.848222969Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T09:36:24.848228458Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:36:24.848183302Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:36:24.848327982Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:36:24.848333422Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:36:24.848339402Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C2 (a) required variable unset (ledger-api)

- **Status:** Pass (took 4ms)
- **Expected:** non-zero exit before any service starts; the message names LEDGER_DB_DSN
- **Observed:** exited=true code=1 after 4ms; names variable=true; services started=false

```text
2026/11/29 09:31:29 ERROR exiting err="conf: 1 problem\n  - LEDGER_DB_DSN (DBDSN): required variable is not set"
```

### C2 (b) every problem in one error (ledger-api)

- **Status:** Pass (took 3ms)
- **Expected:** one error that lists all of [LEDGER_DB_DSN LEDGER_STOP_TIMEOUT LEDGER_DB_MAX_CONNS]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:31:29 ERROR exiting err="conf: 3 problems\n  - LEDGER_DB_MAX_CONNS (DBMaxConns): cannot parse \"many\" as int: strconv.ParseInt: parsing \"many\": invalid syntax\n  - LEDGER_STOP_TIMEOUT (StopTimeout): cannot parse \"soon\" as time.Duration: time: invalid duration \"soon\"\n  - LEDGER_DB_DSN (DBDSN): required variable is not set"
```

### C2 (c) typo under the prefix (ledger-api)

- **Status:** Pass (took 4ms)
- **Expected:** Strict mode rejects LEDGER_IDEMPOTENCY_TTLL with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:31:29 ERROR exiting err="conf: 1 problem\n  - LEDGER_IDEMPOTENCY_TTLL: unknown variable; did you mean LEDGER_IDEMPOTENCY_TTL?"
```

### C2 (d) required variable empty (ledger-api)

- **Status:** Observed (took 3.006s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 3.006s; services started=true

```text
{"time":"2026-11-29T09:31:29.972591008Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:31:29.972820903Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:31:29.972869067Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:31:29.974030895Z","level":"WARN","msg":"ledger-db not reachable yet","err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:31:32.974054349Z","level":"ERROR","msg":"start failed","service":"ledger-db","err":"start ledger-db: ledger-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:31:32.974089918Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:31:32.974183277Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:31:32.974195411Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:31:32.974199602Z","level":"INFO","msg":"exit","goroutines":2,"err":"start ledger-db: ledger-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:31:32.974212543Z","level":"ERROR","msg":"exiting","err":"start ledger-db: ledger-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
```

### C2 (a) required variable unset (relay-1)

- **Status:** Pass (took 3ms)
- **Expected:** non-zero exit before any service starts; the message names RELAY_BROKERS
- **Observed:** exited=true code=1 after 3ms; names variable=true; services started=false

```text
2026/11/29 09:33:57 ERROR exiting err="conf: 1 problem\n  - RELAY_BROKERS (Relay.Brokers): required variable is not set"
```

### C2 (b) every problem in one error (relay-1)

- **Status:** Pass (took 3ms)
- **Expected:** one error that lists all of [RELAY_BROKERS RELAY_POLL_INTERVAL RELAY_BATCH_SIZE]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:33:57 ERROR exiting err="conf: 3 problems\n  - RELAY_BATCH_SIZE (Relay.BatchSize): cannot parse \"big\" as int: strconv.ParseInt: parsing \"big\": invalid syntax\n  - RELAY_POLL_INTERVAL (Relay.PollInterval): cannot parse \"often\" as time.Duration: time: invalid duration \"often\"\n  - RELAY_BROKERS (Relay.Brokers): required variable is not set"
```

### C2 (c) typo under the prefix (relay-1)

- **Status:** Pass (took 2ms)
- **Expected:** Strict mode rejects RELAY_BROKER with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:33:57 ERROR exiting err="conf: 1 problem\n  - RELAY_BROKER: unknown variable; did you mean RELAY_BROKERS?"
```

### C2 (d) required variable empty (relay-1)

- **Status:** Observed (took 3.004s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 3.004s; services started=true

```text
{"time":"2026-11-29T09:33:57.065060598Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:33:57.065209406Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:33:57.06522565Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:33:57.0659653Z","level":"WARN","msg":"ledger-db not reachable yet","err":"failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:34:00.065707996Z","level":"ERROR","msg":"start failed","service":"ledger-db","err":"start ledger-db: ledger-db: failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:34:00.065735127Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:34:00.065836417Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:34:00.065848247Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:34:00.065852964Z","level":"INFO","msg":"exit","goroutines":4,"err":"start ledger-db: ledger-db: failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:34:00.065865468Z","level":"ERROR","msg":"exiting","err":"start ledger-db: ledger-db: failed to connect to `user=ledger database=ledger`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
```

### C2 (a) required variable unset (totals-consumer)

- **Status:** Pass (took 3ms)
- **Expected:** non-zero exit before any service starts; the message names TOTALS_DB_DSN
- **Observed:** exited=true code=1 after 3ms; names variable=true; services started=false

```text
2026/11/29 09:36:25 ERROR exiting err="conf: 1 problem\n  - TOTALS_DB_DSN (DBDSN): required variable is not set"
```

### C2 (b) every problem in one error (totals-consumer)

- **Status:** Pass (took 3ms)
- **Expected:** one error that lists all of [TOTALS_DB_DSN TOTALS_ACK_WAIT TOTALS_FETCH_BATCH]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:36:25 ERROR exiting err="conf: 3 problems\n  - TOTALS_FETCH_BATCH (Totals.FetchBatch): cannot parse \"lots\" as int: strconv.ParseInt: parsing \"lots\": invalid syntax\n  - TOTALS_ACK_WAIT (Totals.AckWait): cannot parse \"a while\" as time.Duration: time: invalid duration \"a while\"\n  - TOTALS_DB_DSN (DBDSN): required variable is not set"
```

### C2 (c) typo under the prefix (totals-consumer)

- **Status:** Pass (took 3ms)
- **Expected:** Strict mode rejects TOTALS_DURABEL with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:36:25 ERROR exiting err="conf: 1 problem\n  - TOTALS_DURABEL: unknown variable; did you mean TOTALS_DURABLE?"
```

### C2 (d) required variable empty (totals-consumer)

- **Status:** Observed (took 3.005s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 3.005s; services started=true

```text
{"time":"2026-11-29T09:36:25.289979744Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:36:25.290127268Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:36:25.290162069Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T09:36:25.290702547Z","level":"WARN","msg":"totals-db not reachable yet","err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:36:28.290855433Z","level":"ERROR","msg":"start failed","service":"totals-db","err":"start totals-db: totals-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:36:28.290886792Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:36:28.291018949Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:36:28.291023543Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:36:28.291028Z","level":"INFO","msg":"exit","goroutines":4,"err":"start totals-db: totals-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:36:28.291041276Z","level":"ERROR","msg":"exiting","err":"start totals-db: totals-db: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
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

- **Status:** Fail (took 348ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 348ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:31:37.086462152Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:31:37.086801253Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:31:37.086880329Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:31:37.097091608Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:31:37.097113211Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:31:37.097155419Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:31:37.097159818Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:31:37.097171067Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:37.097174131Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C5 SIGTERM during startup (relay-1)

- **Status:** Fail (took 295ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 295ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:34:03.787681764Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:34:03.787891517Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:34:03.787909447Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:34:03.797973228Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:34:03.797992256Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:34:03.797995535Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:34:03.798001771Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:34:03.798019239Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:34:03.798021277Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:34:03.798031672Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:34:03.798211813Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C5 SIGTERM during startup (totals-consumer)

- **Status:** Fail (took 351ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 351ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:36:33.769164405Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:36:33.769511435Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:36:33.769519278Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T09:36:33.778179484Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T09:36:33.778197136Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:36:33.778200684Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:36:33.778202974Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T09:36:33.778219229Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T09:36:33.778221926Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:36:33.778252464Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:36:33.778284826Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:33.778287824Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:33.778289688Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C6 Double signal (ledger-api)

- **Status:** Pass (took 200ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 200ms after the second signal; logged=true; load: 170 requests, statuses map[0:10 200:160], transport errors map[eof:1 refused:8 reset:1], dropped 0, p50 1ms p95 1ms p99 2ms

```text
{"time":"2026-11-29T09:31:45.567973231Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:31:45.568163483Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:31:45.568181078Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:31:45.574459798Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:31:45.574492172Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:31:45.574543226Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:31:45.574594716Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:31:45.574630697Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:45.574929166Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T09:31:47.875099643Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:31:47.875124656Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:31:48.981951872Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C6 Double signal (relay-1)

- **Status:** Pass (took 164ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 164ms after the second signal; logged=true; load: 0 requests, statuses map[], transport errors map[], dropped 0, p50 0s p95 0s p99 0s

```text
{"time":"2026-11-29T09:34:12.158374645Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:34:12.158545786Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:34:12.158554009Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:34:12.166135187Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:34:12.166156394Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:34:12.166160281Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:34:12.166162531Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:34:12.1661757Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:34:12.166177863Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:34:12.166180524Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:34:12.166543519Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:34:14.456117988Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:34:14.456143198Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:34:15.564861618Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C6 Double signal (totals-consumer)

- **Status:** Pass (took 201ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 201ms after the second signal; logged=true; load: 170 requests, statuses map[0:10 200:160], transport errors map[eof:1 refused:9], dropped 0, p50 1ms p95 1ms p99 4ms

```text
{"time":"2026-11-29T09:36:43.157295524Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:36:43.157348427Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T09:36:43.164219423Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T09:36:43.164247934Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:36:43.164252355Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:36:43.164255272Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T09:36:43.164300585Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T09:36:43.164303882Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:36:43.164370297Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:36:43.164373177Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:43.164376695Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:43.164658045Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:36:45.462062723Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:36:45.462106413Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:36:46.565888156Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C7 (a) handler panic (ledger-api)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19090/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T09:31:50.844906344Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:31:50.845098916Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:31:50.84511685Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:31:50.8520816Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:31:50.852093565Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:31:50.85215296Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:31:50.852166932Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:31:50.852193184Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:50.852444213Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T09:31:51.054112892Z","level":"ERROR","msg":"http: panic serving 172.18.0.1:34956: debug: injected handler panic\ngoroutine 65 [running]:\nnet/http.(*conn).serve.func1()\n\tnet/http/server.go:1907 +0xbd\npanic({0x8e6540?, 0x9f50f0?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4cf909?, 0x7fdde5c32e00?}, 0x2000000000000?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x3bc2ae24c600?, {0x9fe440?, 0x3bc2ae2b8000?}, 0x3bc2ae40fb08?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x3bc2ae24c480?, {0x9fe440, 0x3bc2ae2b8000}, 0x3bc2ae2ae000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x4812f9?, {0x9fe440, 0x3bc2ae2b8000}, 0x3bc2ae2ae000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.serverHandler.ServeHTTP({0x3bc2ae2ac000?}, {0x9fe440?, 0x3bc2ae2b8000?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x3bc2ae2a6000, {0x9ff928, 0x3bc2ae382120})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 8\n\tnet/http/server.go:3464 +0x485"}
```

### C7 (b) app.Go panic (ledger-api)

- **Status:** Pass (took 217ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 217ms (wait err none); stack in JSON=true; services stopped=[debug-worker api ledger-db admin]

```text
{"time":"2026-11-29T09:31:53.723016224Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:53.723243317Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T09:31:53.92393691Z","level":"ERROR","msg":"service failure","err":"service background panicked: debug: injected app.Go panic","stack":"goroutine 10 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\ngithub.com/Izmno/groundwork/app.catch.func1()\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:74 +0x4a\npanic({0x8e6540?, 0x9f5110?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func3.1()\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:120 +0x25\ngithub.com/Izmno/groundwork/app.catch({0x9c93b5?, 0x0?}, 0x0?)\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:77 +0x62\ngithub.com/Izmno/groundwork/app.Go.func1()\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:54 +0x35\ncreated by github.com/Izmno/groundwork/app.Go in goroutine 30\n\tgithub.com/Izmno/groundwork@v0.0.0-20261129063027-704c0c200a62/app/runtime.go:53 +0x90\n"}
{"time":"2026-11-29T09:31:53.923993928Z","level":"INFO","msg":"shutdown requested","reason":"failure"}
{"time":"2026-11-29T09:31:53.924011218Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:31:53.924034975Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:31:53.924038862Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:31:53.92412734Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:31:53.924134793Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:31:53.924528756Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:31:53.924544871Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:31:53.926987255Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:31:53.927041671Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:31:53.92705754Z","level":"INFO","msg":"exit","goroutines":3,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:31:53.927144764Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (ledger-api)

- **Status:** Observed (took 210ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 210ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:31:55.909027128Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:31:55.909069112Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:55.909349299Z","level":"INFO","msg":"running","services":4}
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
{"time":"2026-11-29T09:34:17.332208734Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:34:17.332481613Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:34:17.332637047Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:34:17.33890979Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:34:17.338931458Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:34:17.338935389Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:34:17.33893793Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:34:17.338973038Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:34:17.338982547Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:34:17.338985205Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:34:17.339260644Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:34:17.536066302Z","level":"ERROR","msg":"http: panic serving 172.18.0.1:33424: debug: injected handler panic\ngoroutine 24 [running]:\nnet/http.(*conn).serve.func1()\n\tnet/http/server.go:1907 +0xbd\npanic({0x930140?, 0xa51bd0?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4d0f09?, 0x7faca2f37400?}, 0x2000000000000?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x3e6e36cc80c0?, {0xa5b2c0?, 0x3e6e36dac000?}, 0x3e6e36c27b08?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x3e6e36cc8000?, {0xa5b2c0, 0x3e6e36dac000}, 0x3e6e36da0280)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x481399?, {0xa5b2c0, 0x3e6e36dac000}, 0x3e6e36da0280)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.serverHandler.ServeHTTP({0x3e6e36c19bc0?}, {0xa5b2c0?, 0x3e6e36dac000?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x3e6e36c72990, {0xa5c7e8, 0x3e6e36bb6240})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 35\n\tnet/http/server.go:3464 +0x485"}
```

### C7 (b) app.Go panic (relay-1)

- **Status:** Pass (took 178ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 178ms (wait err none); stack in JSON=true; services stopped=[debug-worker relay nats-producer ledger-db admin]

```text
{"time":"2026-11-29T09:34:20.391495219Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:34:20.391497615Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:34:20.391501474Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:34:20.391504688Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:34:20.391515945Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:34:20.391618377Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:34:20.39160878Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:34:20.391630871Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:34:20.391634689Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:34:20.391696657Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:34:20.391803624Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:34:20.391878848Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:34:20.39193907Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:34:20.391947991Z","level":"INFO","msg":"exit","goroutines":4,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:34:20.391953392Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (relay-1)

- **Status:** Observed (took 166ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 166ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:34:22.235969235Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:34:22.235972157Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:34:22.236494604Z","level":"INFO","msg":"running","services":5}
panic: debug: injected bare goroutine panic

goroutine 55 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 53
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C7 (a) handler panic (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19093/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T09:36:49.442201283Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T09:36:49.449314272Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T09:36:49.449336432Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:36:49.449340575Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:36:49.449343012Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T09:36:49.449387719Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T09:36:49.449392495Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:36:49.449423908Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:36:49.44942754Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:49.449429748Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:49.449948603Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:36:49.644102819Z","level":"ERROR","msg":"http: panic serving 172.18.0.1:58034: debug: injected handler panic\ngoroutine 35 [running]:\nnet/http.(*conn).serve.func1()\n\tnet/http/server.go:1907 +0xbd\npanic({0x931660?, 0xa54a00?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4d0509?, 0x7fc99ab64e00?}, 0x2000000000000?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0xe0a53a34780?, {0xa5e140?, 0xe0a53bca000?}, 0xe0a53a0cb08?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0xe0a53a34600?, {0xa5e140, 0xe0a53bca000}, 0xe0a53bc6000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x481359?, {0xa5e140, 0xe0a53bca000}, 0xe0a53bc6000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.serverHandler.ServeHTTP({0xe0a53b9a100?}, {0xa5e140?, 0xe0a53bca000?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0xe0a53bc2000, {0xa5f628, 0xe0a53ae29f0})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 13\n\tnet/http/server.go:3464 +0x485"}
```

### C7 (b) app.Go panic (totals-consumer)

- **Status:** Pass (took 1.002s)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 1.002s (wait err none); stack in JSON=true; services stopped=[debug-worker api consumer nats totals-db admin]

```text
{"time":"2026-11-29T09:36:53.058487689Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:36:53.058490885Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:36:53.05854255Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:36:53.058553741Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T09:36:53.864500465Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T09:36:53.86452869Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:36:53.864695914Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:36:53.865201364Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:36:53.865217182Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T09:36:53.865480356Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T09:36:53.865665589Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:36:53.865869543Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:36:53.86599652Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:36:53.866051559Z","level":"INFO","msg":"exit","goroutines":3,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:36:53.866060909Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (totals-consumer)

- **Status:** Observed (took 220ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 220ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:36:56.693543795Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:56.693546835Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:56.693780852Z","level":"INFO","msg":"running","services":6}
panic: debug: injected bare goroutine panic

goroutine 52 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 48
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C8 A worker that quietly exits (ledger-api)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:31:58.192832493Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:31:58.192848534Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:31:58.192894651Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:31:58.192899412Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:31:58.192912595Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:31:58.193139592Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T09:31:58.393852574Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T09:31:58.393873358Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C8 A worker that quietly exits (relay-1)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:34:24.309830319Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:34:24.309832237Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:34:24.309845512Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:34:24.309847721Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:34:24.309851233Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:34:24.310003737Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:34:24.507923317Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T09:34:24.507945228Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C8 A worker that quietly exits (totals-consumer)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:36:59.730664099Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T09:36:59.730665982Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:36:59.73069897Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:36:59.730700815Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:59.730704019Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:59.730891979Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:36:59.923667038Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T09:36:59.923708567Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C9 Failure during shutdown (ledger-api)

- **Status:** Fail (took 3.687s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:32:09.764874246Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:32:09.765180083Z","level":"INFO","msg":"running","services":4}
{"time":"2026-11-29T09:32:10.064135077Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:32:10.064155058Z","level":"INFO","msg":"draining","delay":"4s"}
{"time":"2026-11-29T09:32:11.070481093Z","level":"ERROR","msg":"service failure","err":"debug: injected failure via app.Fail"}
{"time":"2026-11-29T09:32:14.066519612Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:32:14.066580521Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:32:14.06658534Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:32:14.066661834Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:32:14.066665539Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:32:14.066747154Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:32:14.066754037Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:32:14.067062184Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:32:14.067069289Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:32:14.067074539Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### C9 Failure during shutdown (relay-1)

- **Status:** Fail (took 3.633s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:34:40.109681675Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:34:40.109751673Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:34:40.109757217Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:34:40.109763642Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:34:40.109766668Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:34:40.109781439Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:34:40.109912622Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:34:40.109928913Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:34:40.109933617Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:34:40.109986108Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:34:40.110723496Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:34:40.110746601Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:34:40.111128173Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:34:40.111367954Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:34:40.111399989Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### C9 Failure during shutdown (totals-consumer)

- **Status:** Fail (took 4.409s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:37:16.882595673Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:37:16.88264931Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:37:16.8826537Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:37:16.882758401Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:37:16.882770558Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T09:37:17.599225117Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T09:37:17.599251004Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:37:17.599546318Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:37:17.599597105Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:37:17.59963456Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T09:37:17.59973851Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T09:37:17.599745889Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:37:17.59982266Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:37:17.599826502Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:37:17.599831158Z","level":"INFO","msg":"exit","goroutines":5,"err":null}
```

### C10 Start timeout leak (ledger-api)

- **Status:** Fail (took 10.202s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:32:16.183719904Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:32:16.183721949Z","level":"INFO","msg":"starting","service":"debug-late-start"}
{"time":"2026-11-29T09:32:18.184457756Z","level":"ERROR","msg":"start failed","service":"debug-late-start","err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:32:18.184517537Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:32:18.184542402Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:32:18.184546192Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:32:18.184687194Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:32:18.18470053Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:32:18.185029532Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:32:18.185083022Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:32:18.185190704Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:32:18.185209595Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:32:18.185214999Z","level":"INFO","msg":"exit","goroutines":4,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:32:21.186399675Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T09:32:26.189468472Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C10 Start timeout leak (relay-1)

- **Status:** Fail (took 10.187s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:34:44.043359135Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:34:44.043363446Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:34:44.04336571Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:34:44.043378685Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:34:44.043464697Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:34:44.043470751Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:34:44.043473868Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:34:44.043532401Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:34:44.043536013Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:34:44.043666247Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:34:44.043671497Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:34:44.043810058Z","level":"INFO","msg":"exit","goroutines":4,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:34:44.043594629Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:34:47.045790072Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T09:34:52.047239742Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C10 Start timeout leak (totals-consumer)

- **Status:** Fail (took 10.238s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:37:21.690274633Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:37:21.690360874Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:37:21.690363966Z","level":"INFO","msg":"stopping","service":"consumer"}
{"time":"2026-11-29T09:37:21.69037112Z","level":"INFO","msg":"stopped","service":"consumer"}
{"time":"2026-11-29T09:37:21.690373582Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:37:21.690470618Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:37:21.690477087Z","level":"INFO","msg":"stopping","service":"totals-db"}
{"time":"2026-11-29T09:37:21.690476829Z","level":"WARN","msg":"broker disconnected","err":null}
{"time":"2026-11-29T09:37:21.690523239Z","level":"INFO","msg":"stopped","service":"totals-db"}
{"time":"2026-11-29T09:37:21.69052671Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:37:21.690573548Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:37:21.69057953Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:37:21.690583365Z","level":"INFO","msg":"exit","goroutines":2,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:37:24.691371254Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T09:37:29.695291198Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C11 Shutdown budget vs grace period (ledger-api)

- **Status:** Fail (took 30.317s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.317s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:32:58.344774821Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:32:58.344782875Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:32:58.344789932Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:32:58.344796406Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:32:58.344804224Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:32:58.344848021Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:32:58.344881036Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:32:58.344895774Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:32:58.34490255Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:32:58.345511132Z","level":"INFO","msg":"running","services":8}
{"time":"2026-11-29T09:32:58.676844275Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:32:58.676881707Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:33:03.681115784Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:33:18.695260838Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:33:18.695306322Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C11 Shutdown budget vs grace period (relay-1)

- **Status:** Fail (took 30.269s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.269s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:35:24.174425587Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:35:24.174427051Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:35:24.174428346Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:35:24.174429583Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:35:24.17443083Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:35:24.174432127Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:35:24.174433438Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:35:24.174437941Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:35:24.174598361Z","level":"INFO","msg":"running","services":9}
{"time":"2026-11-29T09:35:24.493024816Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:35:24.493050444Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:35:29.494029401Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:35:29.494117466Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:35:44.508529281Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:35:44.508562391Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C11 Shutdown budget vs grace period (totals-consumer)

- **Status:** Fail (took 30.323s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.323s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:38:01.810932734Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:38:01.81094419Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:38:01.810946376Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:38:01.810947833Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:38:01.810949202Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:38:01.810950434Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:38:01.810952165Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:38:01.810953385Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:38:01.810955374Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:38:01.811428706Z","level":"INFO","msg":"running","services":10}
{"time":"2026-11-29T09:38:02.140956589Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:38:02.140991826Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:38:07.142015783Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:38:22.15636938Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:38:22.156401302Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C12 Drain delay on a failure (ledger-api)

- **Status:** Observed (took 5.204s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.204s; drain delay applied=true

```text
readyz +    0s  503 
readyz +    5s  0 Get "http://localhost:19090/readyz": EOF
```

### C12 Drain delay on a failure (relay-1)

- **Status:** Observed (took 5.171s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.171s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
```

### C12 Drain delay on a failure (totals-consumer)

- **Status:** Observed (took 6.032s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 6.032s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
readyz +    6s  0 Get "http://localhost:19093/readyz": dial tcp 127.0.0.1:19093: connect: connection refused
```

### C13 RunFunc survives a start timeout (ledger-api)

- **Status:** Fail (took 10.062s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:33:42.785029113Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:33:42.785268521Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:33:42.785335792Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:33:42.792703716Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:33:42.792753311Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:33:42.792815737Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:33:42.792878921Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:33:42.792918007Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:33:42.793094127Z","level":"INFO","msg":"running","services":4}
```

### C13 RunFunc survives a start timeout (relay-1)

- **Status:** Fail (took 10.128s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:36:08.715824511Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:36:08.716043451Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:36:08.716124192Z","level":"INFO","msg":"starting","service":"ledger-db"}
{"time":"2026-11-29T09:36:08.724062358Z","level":"INFO","msg":"started","service":"ledger-db"}
{"time":"2026-11-29T09:36:08.724074787Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:36:08.724086909Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:36:08.724089324Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:36:08.724095058Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:36:08.724096777Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:36:08.724101733Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:36:08.724189413Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:36:08.724300115Z","level":"INFO","msg":"running","services":5}
```

### C13 RunFunc survives a start timeout (totals-consumer)

- **Status:** Fail (took 10.093s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:38:47.947981556Z","level":"INFO","msg":"starting","service":"totals-db"}
{"time":"2026-11-29T09:38:47.954436051Z","level":"INFO","msg":"started","service":"totals-db"}
{"time":"2026-11-29T09:38:47.954525633Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:38:47.954588707Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:38:47.954664648Z","level":"INFO","msg":"starting","service":"consumer"}
{"time":"2026-11-29T09:38:47.954758526Z","level":"INFO","msg":"started","service":"consumer"}
{"time":"2026-11-29T09:38:47.954779159Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:38:47.954935052Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:38:47.955005988Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:38:47.955027539Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:38:47.955055011Z","level":"WARN","msg":"totals fetch failing","err":"ensure stream: context canceled"}
{"time":"2026-11-29T09:38:47.955486237Z","level":"INFO","msg":"running","services":6}
```

### L1 SIGTERM on the relay during a burst (run 1/3) (relay-1)

- **Status:** Pass (took 209ms)
- **Expected:** relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds
- **Observed:** exit 0 after 209ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non-2xx of 14978; settled in 1.598s: outbox 14978 (unsent 0), processed 14978 (duplicate deliveries 0), order violations 0, ledger net 37661858, totals net 37661858 (err none)

```text
14978 requests, statuses map[201:14978], transport errors map[], dropped 0, p50 2ms p95 4ms p99 6ms
{"time":"2026-11-29T09:39:03.128868465Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:39:03.128875976Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:39:13.498595752Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:39:13.498621331Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:39:13.498637622Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:39:13.498642502Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:39:13.498646506Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:39:13.49864957Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:39:13.498674003Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:39:13.498781602Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:39:13.498785023Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:39:13.498788134Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:39:13.49884442Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:39:13.49884822Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:39:13.498895288Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:39:13.498898454Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:39:13.498902262Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L1 SIGTERM on the relay during a burst (run 2/3) (relay-1)

- **Status:** Pass (took 226ms)
- **Expected:** relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds
- **Observed:** exit 0 after 226ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non-2xx of 14963; settled in 1.095s: outbox 29941 (unsent 0), processed 29941 (duplicate deliveries 0), order violations 0, ledger net 75003582, totals net 75003582 (err none)

```text
14963 requests, statuses map[201:14963], transport errors map[], dropped 0, p50 2ms p95 3ms p99 6ms
{"time":"2026-11-29T09:39:37.826303955Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:39:37.826307814Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:39:48.566807211Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:39:48.5668513Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:39:48.566859447Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:39:48.56700764Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:39:48.567017593Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:39:48.567020524Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:39:48.567091283Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:39:48.567329178Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:39:48.567342636Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:39:48.56734624Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:39:48.567878754Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:39:48.567893611Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:39:48.567989576Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:39:48.568116137Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:39:48.568129171Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L1 SIGTERM on the relay during a burst (run 3/3) (relay-1)

- **Status:** Pass (took 225ms)
- **Expected:** relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds
- **Observed:** exit 0 after 225ms; stop order [debug-worker relay nats-producer ledger-db admin]; in-flight batch completed=false, stopped between batches=true; load: 0 non-2xx of 14979; settled in 1.109s: outbox 44920 (unsent 0), processed 44920 (duplicate deliveries 0), order violations 0, ledger net 112470374, totals net 112470374 (err none)

```text
14979 requests, statuses map[201:14979], transport errors map[], dropped 0, p50 2ms p95 4ms p99 6ms
{"time":"2026-11-29T09:40:11.909161221Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:40:11.909168354Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:40:22.712167117Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:40:22.712188277Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:40:22.712196338Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:40:22.712199084Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:40:22.712205891Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:40:22.712208808Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:40:22.712220903Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:40:22.712393073Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:40:22.712436907Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:40:22.712440227Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:40:22.712479028Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:40:22.712531686Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:40:22.712620615Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:40:22.712623924Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:40:22.712638216Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L2 Crash between publish and mark (run 1/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds
- **Observed:** relay-1 exit 137 after publishing 11 rows; duplicate deliveries absorbed by the consumer: 11; new order violations: 0; settled in 1.133s: outbox 48918 (unsent 0), processed 48918 (duplicate deliveries 11), order violations 0, ledger net 122527394, totals net 122527394 (err none); load 0 non-2xx of 3998

```text
{"time":"2026-11-29T09:40:46.359040449Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:40:46.359111819Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:40:46.359116568Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:40:46.359119325Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:40:46.359695342Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:40:49.755275695Z","level":"WARN","msg":"debug: batch published, freezing before marking it sent","rows":11,"first_outbox_id":45510}
```

### L2 Crash between publish and mark (run 2/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds
- **Observed:** relay-1 exit 137 after publishing 20 rows; duplicate deliveries absorbed by the consumer: 20; new order violations: 0; settled in 1.11s: outbox 52917 (unsent 0), processed 52917 (duplicate deliveries 31), order violations 0, ledger net 132486700, totals net 132486700 (err none); load 0 non-2xx of 3999

```text
{"time":"2026-11-29T09:41:11.420756688Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:41:11.420955339Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:41:11.420966487Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:41:11.420970853Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:41:11.422516667Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:41:14.961335844Z","level":"WARN","msg":"debug: batch published, freezing before marking it sent","rows":20,"first_outbox_id":49528}
```

### L2 Crash between publish and mark (run 3/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds
- **Observed:** relay-1 exit 137 after publishing 16 rows; duplicate deliveries absorbed by the consumer: 16; new order violations: 0; settled in 1.118s: outbox 56916 (unsent 0), processed 56916 (duplicate deliveries 47), order violations 0, ledger net 142407007, totals net 142407007 (err none); load 0 non-2xx of 3999

```text
{"time":"2026-11-29T09:41:35.584571805Z","level":"INFO","msg":"starting","service":"relay"}
{"time":"2026-11-29T09:41:35.584607034Z","level":"INFO","msg":"started","service":"relay"}
{"time":"2026-11-29T09:41:35.584608862Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:41:35.584612065Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:41:35.584943426Z","level":"INFO","msg":"running","services":5}
{"time":"2026-11-29T09:41:38.788682864Z","level":"WARN","msg":"debug: batch published, freezing before marking it sent","rows":16,"first_outbox_id":53505}
```

### L3 Broker partition (run 1/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds
- **Observed:** unsent rows 10s into the partition 1002, at 58s 5806; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 22, logged 'failing' 1 time(s), 'succeeding again' 1 time(s), 'broker disconnected' 1 time(s); backlog drained and applied 23s after reconnect; new order violations 0; outbox 65915 (unsent 0), processed 65915 (duplicate deliveries 47), order violations 0, ledger net 164863628, totals net 164863628 (err none)

```text
8999 requests, statuses map[201:8999], transport errors map[], dropped 0, p50 3ms p95 3ms p99 5ms
{"time":"2026-11-29T09:42:09.919751234Z","level":"WARN","msg":"broker disconnected","err":"EOF"}
{"time":"2026-11-29T09:42:10.021187625Z","level":"WARN","msg":"relay batches failing","err":"publish: nats: outbound buffer limit exceeded"}
{"time":"2026-11-29T09:43:08.213443931Z","level":"INFO","msg":"broker reconnected"}
{"time":"2026-11-29T09:43:09.393307609Z","level":"INFO","msg":"relay batches succeeding again","failed_attempts":22,"down_for":"59.372s"}
```

### L3 Broker partition (run 2/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds
- **Observed:** unsent rows 10s into the partition 1007, at 58s 5811; API 0 non-2xx of 9000; relay-1 failed attempts during the partition 20, logged 'failing' 1 time(s), 'succeeding again' 1 time(s), 'broker disconnected' 1 time(s); backlog drained and applied 23s after reconnect; new order violations 0; outbox 74915 (unsent 0), processed 74915 (duplicate deliveries 47), order violations 0, ledger net 187445756, totals net 187445756 (err none)

```text
9000 requests, statuses map[201:9000], transport errors map[], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T09:43:43.311975335Z","level":"WARN","msg":"broker disconnected","err":"EOF"}
{"time":"2026-11-29T09:43:43.35674621Z","level":"WARN","msg":"relay batches failing","err":"publish: nats: outbound buffer limit exceeded"}
{"time":"2026-11-29T09:44:41.492930373Z","level":"INFO","msg":"broker reconnected"}
{"time":"2026-11-29T09:44:41.50394604Z","level":"INFO","msg":"relay batches succeeding again","failed_attempts":20,"down_for":"58.147s"}
```

### L3 Broker partition (run 3/3) (relay-1)

- **Status:** Pass (took 0s)
- **Expected:** outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds
- **Observed:** unsent rows 10s into the partition 1006, at 58s 5810; API 0 non-2xx of 8999; relay-1 failed attempts during the partition 21, logged 'failing' 1 time(s), 'succeeding again' 1 time(s), 'broker disconnected' 1 time(s); backlog drained and applied 23s after reconnect; new order violations 0; outbox 83914 (unsent 0), processed 83914 (duplicate deliveries 47), order violations 0, ledger net 210083318, totals net 210083318 (err none)

```text
8999 requests, statuses map[201:8999], transport errors map[], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T09:45:17.491433161Z","level":"WARN","msg":"broker disconnected","err":"EOF"}
{"time":"2026-11-29T09:45:17.543072806Z","level":"WARN","msg":"relay batches failing","err":"publish: nats: outbound buffer limit exceeded"}
{"time":"2026-11-29T09:46:15.640889137Z","level":"INFO","msg":"broker reconnected"}
{"time":"2026-11-29T09:46:17.266178504Z","level":"INFO","msg":"relay batches succeeding again","failed_attempts":21,"down_for":"59.723s"}
```

### L4 Stop ordering in the combined binary (run 1/3) (ledger-combined)

- **Status:** Pass (took 238ms)
- **Expected:** stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds
- **Observed:** exit 0 after 238ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 86353 (unsent 0), processed 86353 (duplicate deliveries 47), order violations 0, ledger net 216277713, totals net 216277713 (err none)

```text
2813 requests, statuses map[0:374 201:2439], transport errors map[eof:10 refused:356 reset:8], dropped 0, p50 2ms p95 3ms p99 5ms
{"time":"2026-11-29T09:46:42.906341305Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:46:42.90634508Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:46:51.243991125Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:46:51.244021651Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:46:51.244167581Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:46:51.244171974Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:46:51.252889727Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:46:51.253040607Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:46:51.253076015Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:46:51.253079195Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:46:51.253093488Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:46:51.253188439Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:46:51.253192501Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:46:51.253196195Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:46:51.253625383Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:46:51.253640936Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:46:51.253679277Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:46:51.253682899Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:46:51.253687254Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L4 Stop ordering in the combined binary (run 2/3) (ledger-combined)

- **Status:** Pass (took 230ms)
- **Expected:** stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds
- **Observed:** exit 0 after 230ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 88788 (unsent 0), processed 88788 (duplicate deliveries 47), order violations 0, ledger net 222388968, totals net 222388968 (err none)

```text
2807 requests, statuses map[0:372 201:2435], transport errors map[eof:10 refused:357 reset:5], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T09:47:00.911944822Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:47:00.91197172Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:47:09.238483308Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:47:09.238505731Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:47:09.238514353Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:47:09.238517633Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:47:09.238678627Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:47:09.238682128Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:47:09.238688718Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:47:09.23869102Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:47:09.23870119Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:47:09.238994449Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:47:09.239010073Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:47:09.239013939Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:47:09.24178489Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:47:09.24180712Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:47:09.241882104Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:47:09.241885063Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:47:09.241890984Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L4 Stop ordering in the combined binary (run 3/3) (ledger-combined)

- **Status:** Pass (took 250ms)
- **Expected:** stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds
- **Observed:** exit 0 after 250ms; stop order [api relay nats-producer ledger-db admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 91221 (unsent 0), processed 91221 (duplicate deliveries 47), order violations 0, ledger net 228400236, totals net 228400236 (err none)

```text
2810 requests, statuses map[0:377 201:2433], transport errors map[eof:12 other:1 refused:361 reset:3], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T09:47:18.10361512Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:47:18.103618463Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:47:26.416979157Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:47:26.417017638Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:47:26.417023117Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:47:26.417031496Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:47:26.421560067Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:47:26.421581496Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:47:26.421594731Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:47:26.421597512Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:47:26.421617484Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:47:26.422072742Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:47:26.422091449Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:47:26.42244982Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:47:26.422668446Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:47:26.422690159Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:47:26.422734506Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:47:26.422748773Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:47:26.422754602Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L4b Wrong registration order in the combined binary (run 1/3) (ledger-combined)

- **Status:** Observed (took 256ms)
- **Expected:** with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable
- **Observed:** exit 0 after 256ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 3; 5xx responses after SIGTERM 3; outbox 93656 (unsent 0), processed 93656 (duplicate deliveries 47), order violations 0, ledger net 234418974, totals net 234418974 (err none)

```text
2815 requests, statuses map[0:377 201:2435 503:3], transport errors map[eof:5 refused:361 reset:11], dropped 0, p50 3ms p95 4ms p99 6ms
{"time":"2026-11-29T09:47:36.230236147Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:47:36.230251261Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:47:44.572659903Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:47:44.57268887Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:47:44.572711502Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:47:44.572737791Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:47:44.575329784Z","level":"ERROR","msg":"request failed","err":"closed pool"}
{"time":"2026-11-29T09:47:44.578650995Z","level":"ERROR","msg":"request failed","err":"closed pool"}
{"time":"2026-11-29T09:47:44.580602593Z","level":"ERROR","msg":"request failed","err":"closed pool"}
{"time":"2026-11-29T09:47:44.581941029Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:47:44.581953338Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:47:44.586367721Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:47:44.586385316Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:47:44.586421335Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:47:44.586425993Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:47:44.586443025Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:47:44.586505189Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:47:44.586509891Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:47:44.586514104Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:47:44.586559159Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:47:44.586563987Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:47:44.586570481Z","level":"INFO","msg":"exit","goroutines":13,"err":null}
```

### L4b Wrong registration order in the combined binary (run 2/3) (ledger-combined)

- **Status:** Observed (took 212ms)
- **Expected:** with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable
- **Observed:** exit 0 after 212ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 2; 5xx responses after SIGTERM 2; outbox 96094 (unsent 0), processed 96094 (duplicate deliveries 47), order violations 0, ledger net 240538249, totals net 240538249 (err none)

```text
2804 requests, statuses map[0:364 201:2438 503:2], transport errors map[eof:5 refused:353 reset:6], dropped 0, p50 3ms p95 3ms p99 5ms
{"time":"2026-11-29T09:47:54.368512627Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:47:54.368515104Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:48:02.701628594Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:48:02.701652944Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:48:02.70166242Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:48:02.701665331Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:48:02.706803581Z","level":"ERROR","msg":"request failed","err":"closed pool"}
{"time":"2026-11-29T09:48:02.708690383Z","level":"ERROR","msg":"request failed","err":"closed pool"}
{"time":"2026-11-29T09:48:02.711396441Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:48:02.71141531Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:48:02.711585645Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:48:02.711591495Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:48:02.711597304Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:48:02.711599994Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:48:02.711612427Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:48:02.711650943Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:48:02.711653844Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:48:02.711656253Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:48:02.711676078Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:48:02.711678903Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:48:02.711683128Z","level":"INFO","msg":"exit","goroutines":17,"err":null}
```

### L4b Wrong registration order in the combined binary (run 3/3) (ledger-combined)

- **Status:** Observed (took 231ms)
- **Expected:** with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable
- **Observed:** exit 0 after 231ms; stop order [ledger-db api relay nats-producer admin]; relay batch completed=true, failed during shutdown=false; ERROR log lines after SIGTERM 0; 5xx responses after SIGTERM 0; outbox 98532 (unsent 0), processed 98532 (duplicate deliveries 47), order violations 0, ledger net 246767657, totals net 246767657 (err none)

```text
2811 requests, statuses map[0:373 201:2438], transport errors map[eof:7 refused:360 reset:6], dropped 0, p50 3ms p95 4ms p99 5ms
{"time":"2026-11-29T09:48:12.014888222Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:48:12.014890847Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:48:20.345722985Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:48:20.345760679Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:48:20.345775637Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:48:20.345731378Z","level":"INFO","msg":"relay loop stopped between batches"}
{"time":"2026-11-29T09:48:20.347777591Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:48:20.347792499Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:48:20.348411805Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:48:20.348418427Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:48:20.348425614Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:48:20.348428767Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:48:20.348483308Z","level":"INFO","msg":"producer flushing","pending_acks":0}
{"time":"2026-11-29T09:48:20.348603283Z","level":"INFO","msg":"producer closed","flush_took":"0s"}
{"time":"2026-11-29T09:48:20.348606705Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:48:20.348609226Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:48:20.348636284Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:48:20.348639017Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:48:20.348642952Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L5 Consumer DB failure (run 1/3) (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds
- **Observed:** apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxic was removed; new order violations 0; API 0 non-2xx of 4999; outbox 103531 (unsent 0), processed 103531 (duplicate deliveries 47), order violations 0, ledger net 259330785, totals net 259330785 (err none)

```text
{"time":"2026-11-29T09:48:42.563431866Z","level":"WARN","msg":"totals apply failing","err":"timeout: context deadline exceeded"}
{"time":"2026-11-29T09:49:08.828169068Z","level":"INFO","msg":"totals apply succeeding again","failed_attempts":7,"down_for":"26.265s"}
```

### L5 Consumer DB failure (run 2/3) (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds
- **Observed:** apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxic was removed; new order violations 0; API 0 non-2xx of 5000; outbox 108531 (unsent 0), processed 108531 (duplicate deliveries 47), order violations 0, ledger net 271948156, totals net 271948156 (err none)

```text
{"time":"2026-11-29T09:49:36.173639996Z","level":"WARN","msg":"totals apply failing","err":"timeout: context deadline exceeded"}
{"time":"2026-11-29T09:50:01.937123222Z","level":"INFO","msg":"totals apply succeeding again","failed_attempts":7,"down_for":"25.763s"}
```

### L5 Consumer DB failure (run 3/3) (totals-consumer)

- **Status:** Pass (took 0s)
- **Expected:** no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds
- **Observed:** apply attempts during the 30s outage 7; acks between 6s and 30s into the outage 0; 'apply failing' logged 1 time(s); recovered and settled 16s after the toxic was removed; new order violations 0; API 0 non-2xx of 4999; outbox 113530 (unsent 0), processed 113530 (duplicate deliveries 47), order violations 0, ledger net 284577082, totals net 284577082 (err none)

```text
{"time":"2026-11-29T09:50:29.795503815Z","level":"WARN","msg":"totals apply failing","err":"timeout: context deadline exceeded"}
{"time":"2026-11-29T09:50:56.778103226Z","level":"INFO","msg":"totals apply succeeding again","failed_attempts":7,"down_for":"26.983s"}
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

- **Status:** Partial (took 0s)
- **Expected:** one error listing all three problems, naming each variable, with a did-you-mean RELAY_BROKERS hint
- **Observed:** exit 1 (err exit status 1); header "2 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=false, hint=true

```text
2026/11/29 09:51:21 ERROR exiting err="conf: 2 problems\n  - RELAY (Relay): batch size 5000 is outside 1..1000\npoll interval 1ms is below 10ms\n  - RELAY_BROKER: unknown variable; did you mean RELAY_BROKERS?"
```

### L7 Config validation (RELAY_BROKERS missing, the typo replaced it) (relay)

- **Status:** Partial (took 0s)
- **Expected:** one error listing all three problems, naming each variable, with a did-you-mean RELAY_BROKERS hint
- **Observed:** exit 1 (err exit status 1); header "3 problems"; batch size reported=true, poll interval reported=true, validation problems name their variables=false, hint=true

```text
2026/11/29 09:51:21 ERROR exiting err="conf: 3 problems\n  - RELAY_BROKERS (Relay.Brokers): required variable is not set\n  - RELAY (Relay): batch size 5000 is outside 1..1000\npoll interval 1ms is below 10ms\n  - RELAY_BROKER: unknown variable; did you mean RELAY_BROKERS?"
```

### L8 FromCloser producer flush during stop (run 1/3) (relay-1)

- **Status:** Fail (took 20.207s)
- **Expected:** the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost
- **Observed:** exit 1 after 20.207s; pending acks at Close 6; Close returned=false; stop abandoned at the deadline=true; outbox 114811 (unsent 0), processed 114811 (duplicate deliveries 53), order violations 0, ledger net 287775384, totals net 287775384 (err none)
- **Suspect:** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**

```text
{"time":"2026-11-29T09:51:24.310127794Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:51:24.310132138Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:51:29.980345631Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:51:29.980401442Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:51:29.980405059Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:51:34.984582172Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: context canceled"}
{"time":"2026-11-29T09:51:34.984770919Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:51:34.985048183Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:51:34.985098326Z","level":"INFO","msg":"producer flushing","pending_acks":6}
{"time":"2026-11-29T09:51:49.99991325Z","level":"ERROR","msg":"stop failed","service":"nats-producer","err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T09:51:49.999943757Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:51:50.000113162Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:51:50.000125097Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:51:50.000180347Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:51:50.000192365Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:51:50.000199028Z","level":"INFO","msg":"exit","goroutines":11,"err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T09:51:50.000225539Z","level":"ERROR","msg":"exiting","err":"stop nats-producer: context deadline exceeded"}
```

### L8 FromCloser producer flush during stop (run 2/3) (relay-1)

- **Status:** Fail (took 20.194s)
- **Expected:** the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost
- **Observed:** exit 1 after 20.194s; pending acks at Close 6; Close returned=false; stop abandoned at the deadline=true; outbox 116087 (unsent 0), processed 116087 (duplicate deliveries 59), order violations 0, ledger net 290926405, totals net 290926405 (err none)
- **Suspect:** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**

```text
{"time":"2026-11-29T09:51:57.997880758Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:51:57.997885514Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:52:04.051946193Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:52:04.052009694Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:52:04.052022003Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:52:09.055772372Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: context canceled"}
{"time":"2026-11-29T09:52:09.055844685Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:52:09.055851743Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:52:09.055881959Z","level":"INFO","msg":"producer flushing","pending_acks":6}
{"time":"2026-11-29T09:52:24.059361527Z","level":"ERROR","msg":"stop failed","service":"nats-producer","err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T09:52:24.059392042Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:52:24.059575837Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:52:24.059585539Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:52:24.059682076Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:52:24.0596873Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:52:24.059698796Z","level":"INFO","msg":"exit","goroutines":11,"err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T09:52:24.05970811Z","level":"ERROR","msg":"exiting","err":"stop nats-producer: context deadline exceeded"}
```

### L8 FromCloser producer flush during stop (run 3/3) (relay-1)

- **Status:** Fail (took 20.174s)
- **Expected:** the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost
- **Observed:** exit 1 after 20.174s; pending acks at Close 5; Close returned=false; stop abandoned at the deadline=true; outbox 117363 (unsent 0), processed 117363 (duplicate deliveries 64), order violations 0, ledger net 294143079, totals net 294143079 (err none)
- **Suspect:** FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned **Confirmed**

```text
{"time":"2026-11-29T09:52:32.476915671Z","level":"INFO","msg":"starting","service":"nats-producer"}
{"time":"2026-11-29T09:52:32.476976016Z","level":"INFO","msg":"started","service":"nats-producer"}
{"time":"2026-11-29T09:52:38.219530307Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:52:38.219643263Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:52:38.219649122Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:52:43.223784439Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: context canceled"}
{"time":"2026-11-29T09:52:43.223864243Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:52:43.223871431Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:52:43.22389076Z","level":"INFO","msg":"producer flushing","pending_acks":5}
{"time":"2026-11-29T09:52:58.227373846Z","level":"ERROR","msg":"stop failed","service":"nats-producer","err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T09:52:58.227540601Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:52:58.227709806Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:52:58.227747576Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:52:58.227889564Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:52:58.22816129Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:52:58.228181259Z","level":"INFO","msg":"exit","goroutines":10,"err":"stop nats-producer: context deadline exceeded"}
{"time":"2026-11-29T09:52:58.228189387Z","level":"ERROR","msg":"exiting","err":"stop nats-producer: context deadline exceeded"}
```

### L9 Relay flush failure during stop sets the exit code (run 1/3) (relay-1)

- **Status:** Fail (took 2.332s)
- **Expected:** a relay whose final batch fails during stop makes the process exit non-zero
- **Observed:** exit 0 after 2.332s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 117788 (unsent 0), processed 117788 (duplicate deliveries 99), order violations 0, ledger net 295210803, totals net 295210803 (err none)
- **Suspect:** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

```text
{"time":"2026-11-29T09:53:13.081482081Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:53:13.081507179Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:53:13.081509998Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:53:15.234645634Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T09:53:15.234739671Z","level":"ERROR","msg":"service failure","err":"relay: in-flight batch failed during shutdown: publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T09:53:15.234769387Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:53:15.23477695Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:53:15.234934947Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:53:15.234940054Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:53:15.235285284Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:53:15.235295238Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:53:15.235358681Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:53:15.235362756Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:53:15.23536765Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
```

### L9 Relay flush failure during stop sets the exit code (run 2/3) (relay-1)

- **Status:** Fail (took 2.22s)
- **Expected:** a relay whose final batch fails during stop makes the process exit non-zero
- **Observed:** exit 0 after 2.22s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118216 (unsent 0), processed 118216 (duplicate deliveries 204), order violations 0, ledger net 296310652, totals net 296310652 (err none)
- **Suspect:** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

```text
{"time":"2026-11-29T09:53:29.72673839Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:53:29.726763268Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:53:29.726766158Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:53:31.772014635Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T09:53:31.772064515Z","level":"ERROR","msg":"service failure","err":"relay: in-flight batch failed during shutdown: publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T09:53:31.772081327Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:53:31.772089095Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:53:31.772435179Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:53:31.772443663Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:53:31.772723924Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:53:31.772915034Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:53:31.773192272Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:53:31.773327444Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:53:31.773426242Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### L9 Relay flush failure during stop sets the exit code (run 3/3) (relay-1)

- **Status:** Fail (took 2.304s)
- **Expected:** a relay whose final batch fails during stop makes the process exit non-zero
- **Observed:** exit 0 after 2.304s; relay reported the failed batch=true; groundwork logged it as a service failure=true; outbox 118643 (unsent 0), processed 118643 (duplicate deliveries 310), order violations 0, ledger net 297393811, totals net 297393811 (err none)
- **Suspect:** app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9) **Confirmed**

```text
{"time":"2026-11-29T09:53:45.726053476Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:53:45.726088642Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:53:45.726103116Z","level":"INFO","msg":"stopping","service":"relay"}
{"time":"2026-11-29T09:53:47.840028935Z","level":"ERROR","msg":"relay: in-flight batch failed during shutdown","err":"publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T09:53:47.840077565Z","level":"ERROR","msg":"service failure","err":"relay: in-flight batch failed during shutdown: publish ack: nats: timeout waiting for ack"}
{"time":"2026-11-29T09:53:47.840091039Z","level":"INFO","msg":"stopped","service":"relay"}
{"time":"2026-11-29T09:53:47.840096583Z","level":"INFO","msg":"stopping","service":"nats-producer"}
{"time":"2026-11-29T09:53:47.840188724Z","level":"INFO","msg":"stopped","service":"nats-producer"}
{"time":"2026-11-29T09:53:47.840192187Z","level":"INFO","msg":"stopping","service":"ledger-db"}
{"time":"2026-11-29T09:53:47.840323858Z","level":"INFO","msg":"stopped","service":"ledger-db"}
{"time":"2026-11-29T09:53:47.840327971Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:53:47.840382785Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:53:47.840386352Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:53:47.840390832Z","level":"INFO","msg":"exit","goroutines":4,"err":null}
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

## Extra-code ledger

Non-business code written for the four binaries. The fault-injection contract (`harness/faults`) and the checks are test scaffolding and not counted. Line counts are approximate (code plus doc comments, from `wc -l` of the relevant blocks).

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/platform/http.go` | `HTTPServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `Shutdown` in Stop, `ErrorLog` to slog, `BaseContext` without cancel | 50 | groundwork (`app` or an `apphttp` module); second scenario to write it after the canary |
| `internal/platform/http.go` | `AdminMux`: `/healthz`, `/readyz` from `app.State()` plus named dependency checks with a 1s budget | 30 | groundwork |
| `internal/platform/setup.go` | `Lifecycle` config struct (log level, start/stop timeout, drain delay) and applying it to the App that `app.Main` built before config existed | 34 | groundwork (API change: config-aware `Main`, or setters) |
| `internal/platform/pg.go` | pgx pool as a Service: open, ping with retry until a connect timeout, `Close` bounded by the stop context on a goroutine (pgxpool.Close has no context), DSN errors scrubbed | 81 | integration module (`groundwork/pgx`) |
| `internal/platform/retry.go` | `Backoff` (exponential, full jitter), `Sleep(ctx, d)`, `Retry(ctx, ...)` | 50 | groundwork (a small `retry` package that honours the app context) |
| `internal/platform/retry.go` | `StateLogger`: log a failing dependency once when it starts failing and once on recovery with attempt count and downtime | 58 | groundwork (logging helper) |
| `internal/platform/nats.go` | NATS connect options (reconnect forever, no reconnect buffer, retry on failed connect, disconnect/reconnect logging), shared `Broker` config, stream config | 64 | integration module (`groundwork/nats`), stream config stays in the service |
| `internal/relay/relay.go` | Shutdown-aware batch context: in-flight batch survives cancellation for `FinishTimeout`, then rolls back (`WithoutCancel` + `AfterFunc` + timer) | 12 | groundwork ("finish current unit of work" helper for `RunFunc`) |
| `internal/relay/relay.go` | `Producer.Close`: wait for outstanding async acks, then close the connection, wrapped in `app.FromCloser` | 15 | integration module; needs a context-aware closer in groundwork |
| `cmd/ledger-relay/main.go`, `cmd/totals-consumer/main.go` | Connecting NATS in `main` before `Run` so `FromCloser` gets an open closer; `closerFunc` adapter for `nc.Close` (no error return); readiness check for `nc.IsConnected` | 15 | groundwork (`FromCloseFunc`, `FromContextCloser`) |
| `cmd/*/main.go` (4 binaries) | Registration order planned by hand as the reverse of the desired stop order, with a comment each time | 4 × 5 | groundwork (explicit stop dependencies, or at least a log of the planned stop order) |
| `internal/relay/relay.go` | Relay loop scaffolding (`Run`: poll, backoff, state logging, shutdown handling) around the business batch | 35 | service (the leader/singleton question did not come up: SKIP LOCKED plus a per-card head-of-line rule lets both replicas run) |
| `internal/totals/consumer.go` | Consumer loop scaffolding: ensure stream/consumer with retry, fetch, retry the same batch with backoff while keeping it in progress | 60 | service, with `retry` and `StateLogger` from groundwork it would halve |

Total non-business code: about 520 lines across four binaries, of which about 380 lines are candidates for groundwork or an integration module.

