# Run 2026-11-29: parcel-desk

## Summary

- Scenario: parcel-desk
- groundwork: `v0.0.0-20261129063027-704c0c200a62`
- Go: go1.26.0
- Started: 2026-11-29T09:32:03Z

Results: 18 pass, 8 fail, 1 partial, 5 observed, 0 error, 0 skipped.

parcel-api meets every Parcel Desk requirement and passes P1 and P3 to P7 in all three runs, but only because about 400 of its 1,017 lines are lifecycle and HTTP plumbing that groundwork does not provide. The graceful-HTTP baseline works once that plumbing exists: readiness flips within 140ms of SIGTERM, every request sent before the listener closes gets a response, and the 2M-row export is either finished or cut with a logged row count and a stream the client can tell is truncated. Every check was run 3 times (P7 once) and no result was flaky. On the groundwork side, the run reproduces the canary's C5, C8, C9, C10, C11 and C13 bugs, and C5 now has a realistic face: SIGTERM while the service waits for a down database kills it with exit 2 and stops nothing (P3 c). Both scenario suspects are confirmed. The drain delay ignores the Run context (S1). Handlers have no drain signal (S2), which cost the most code. A Stop that misses its deadline is abandoned while the next service is already stopping, so reverse-order stopping stops holding just when the order matters most (P2 d). `conf` did its job again; its gaps are enum values and empty required values.

## Check results

| Check | Target | Status | Observed |
| --- | --- | --- | --- |
| C1 Clean start and stop | parcel-api | Pass | exit 0 after 5.301s; start order [admin postgres migrations api daily-counts-refresher debug-worker]; stop order [debug-worker daily-counts-refresher api mig... |
| C2 (a) required variable unset | parcel-api | Pass | exited=true code=1 after 3ms; names variable=true; services started=false |
| C2 (b) every problem in one error | parcel-api | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | parcel-api | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | parcel-api | Observed | exited with code 1 after 1.757s; services started=true |
| C3 Secrets never leak | parcel-api | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 1 secrets |
| C4 Config documentation is current | parcel-api | Pass | both match |
| C5 SIGTERM during startup | parcel-api | Fail | exit 2 after 319ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C6 Double signal | parcel-api | Pass | exit 1 226ms after the second signal; logged=true; load: 172 requests, statuses map[0:12 200:160], transport errors map[eof:1 refused:10 reset:1], dropped 0,... |
| C7 (a) handler panic | parcel-api | Pass | response 500 (err none); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | parcel-api | Pass | exit 1 after 5.216s (wait err none); stack in JSON=true; services stopped=[debug-worker daily-counts-refresher api migrations postgres admin] |
| C7 (c) bare goroutine panic | parcel-api | Observed | exit 2 after 222ms (wait err none); raw crash dump=true; services stopped=[] |
| C8 A worker that quietly exits | parcel-api | Fail | after 5s: running=true, ready=true |
| C9 Failure during shutdown | parcel-api | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C10 Start timeout leak | parcel-api | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C11 Shutdown budget vs grace period | parcel-api | Fail | 4 slow services + 5s drain: exit 137 after 30.401s |
| C12 Drain delay on a failure | parcel-api | Observed | exit 1 after 5.236s; drain delay applied=true |
| C13 RunFunc survives a start timeout | parcel-api | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| P1 SIGTERM mid request stream | parcel-api | Pass | run 1: Pass, readyz not-200 115ms after SIGTERM; 982/982 requests started during the drain succeeded; 261 failed after the listener closed (expected: refused... |
| P2 (a) finish mode, export longer than the stop budget | parcel-api | Pass | run 1: Pass, client: status 200, 1543522 rows, 146.2 MB, complete trailer=false, end=truncated (unexpected EOF), took 34.8s; log abort: rows_sent=1830000 rea... |
| P2 (b) cut mode | parcel-api | Pass | run 1: Pass, client: status 200, 756255 rows, 71.3 MB, complete trailer=false, end=truncated (unexpected EOF), took 17s; log abort: rows_sent=830220 reason="... |
| P2 (c) finish mode, export fits in the budget | parcel-api | Partial | run 1: Partial, client: status 200, 1660607 rows, 157.3 MB, complete trailer=false, end=truncated (unexpected EOF), took 18.8s; log abort: none; export finis... |
| P2 (d) wrong registration order: pool before the API server | parcel-api | Observed | run 1: Observed, client: status 200, 1856736 rows, 176.0 MB, complete trailer=false, end=truncated (unexpected EOF), took 42s; log abort: none; export finish... |
| P3 (a) database comes back during the retry | parcel-api | Pass | run 1: Pass, 6 retry attempts logged (levels map[WARN:6]); readyz 503 while waiting=true; ready 3s after Postgres came back (err <nil>) — run 2: Pass, 6 re... |
| P3 (b) database stays down past the retry limit | parcel-api | Pass | run 1: Pass, exit 1 after 4s (wait err <nil>); services stopped [admin] — run 2: Pass, exit 1 after 4s (wait err <nil>); services stopped [admin] — run 3... |
| P3 (c) SIGTERM during the retry | parcel-api | Fail | run 1: Fail, exit 2 after 217ms (wait err <nil>); services stopped [] — run 2: Fail, exit 2 after 219ms (wait err <nil>); services stopped [] — run 3: Fa... |
| P4 Database fails during a long request | parcel-api | Pass | run 1: Pass, client: status 200, 431779 rows, 40.7 MB, complete trailer=false, end=truncated (unexpected EOF), took 9.7s; log: rows_sent=431781 reason="datab... |
| P5 Database latency (2s for 60s under load) | parcel-api | Pass | run 1: Pass, max latency during 523ms; statuses during map[200:44 201:4 503:6001]; sample body "503 {\"error\":\"database busy, retry later\"}"; goroutines b... |
| P6 DB pool exhaustion (2 connections, 5 exports, lookups) | parcel-api | Pass | run 1: Pass, exports: statuses map[200:2 503:3]; lookups: 500 requests, statuses map[503:500], transport errors map[], dropped 0, p50 501ms p95 502ms p99 508... |
| P7 Load test (ramp to 1000 rps, 5 min) | parcel-api | Pass | p99 at 200 rps 3ms; 323607 requests, 0.00% failed or dropped |
| S1 Drain delay vs canceling the Run context | groundwork app (in process) | Fail | draining at 112ms, Run context canceled at 312ms, Run returned at 3.107s (2.795s after the cancel) |
| S2 Drain signal for long-running handlers | parcel-api | Observed | app has no drain notification (no channel, hook or context). parcel-api polls App.State() per request to send `Connection: close` while draining (P1), and us... |

### C1 Clean start and stop (parcel-api)

- **Status:** Pass (took 5.301s)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 5.301s; start order [admin postgres migrations api daily-counts-refresher debug-worker]; stop order [debug-worker daily-counts-refresher api migrations postgres admin]; goroutines at exit 3

```text
{"time":"2026-11-29T09:32:17.655013206Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:32:17.655453178Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:32:17.655488929Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:32:17.664606389Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:32:17.664625105Z","level":"INFO","msg":"starting","service":"migrations"}
{"time":"2026-11-29T09:32:17.668261191Z","level":"INFO","msg":"migrations applied"}
{"time":"2026-11-29T09:32:17.668742812Z","level":"INFO","msg":"started","service":"migrations"}
{"time":"2026-11-29T09:32:17.668762687Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:32:17.668853207Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:32:17.669050853Z","level":"INFO","msg":"starting","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:17.669068756Z","level":"INFO","msg":"started","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:17.669070769Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:32:17.669074326Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:32:17.669326493Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:32:17.977314891Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:32:17.977337736Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:32:22.977764141Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:32:22.977827139Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:32:22.977830297Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:22.977835775Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:22.977839637Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:32:22.978010419Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:32:22.978015772Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:32:22.978020331Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:32:22.978022476Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:32:22.97815765Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:32:22.97817283Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:32:22.978228449Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:32:22.97824221Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:32:22.978256403Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### C2 (a) required variable unset (parcel-api)

- **Status:** Pass (took 3ms)
- **Expected:** non-zero exit before any service starts; the message names PARCEL_DB_URL
- **Observed:** exited=true code=1 after 3ms; names variable=true; services started=false

```text
2026/11/29 09:32:23 ERROR exiting err="conf: 1 problem\n  - PARCEL_DB_URL (DBURL): required variable is not set"
```

### C2 (b) every problem in one error (parcel-api)

- **Status:** Pass (took 3ms)
- **Expected:** one error that lists all of [PARCEL_DB_URL PARCEL_DB_MAX_CONNS PARCEL_LOG_FORMAT PARCEL_STOP_TIMEOUT]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:32:23 ERROR exiting err="conf: 4 problems\n  - PARCEL_DB_MAX_CONNS (DBMaxConns): cannot parse \"many\" as int32: strconv.ParseInt: parsing \"many\": invalid syntax\n  - PARCEL_LOG_FORMAT (LogFormat): cannot parse \"yaml\" as main.LogFormat: invalid log format \"yaml\" (want json or text)\n  - PARCEL_STOP_TIMEOUT (StopTimeout): cannot parse \"soon\" as time.Duration: time: invalid duration \"soon\"\n  - PARCEL_DB_URL (DBURL): required variable is not set"
```

### C2 (c) typo under the prefix (parcel-api)

- **Status:** Pass (took 2ms)
- **Expected:** Strict mode rejects PARCEL_DB_MAX_CONN with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:32:23 ERROR exiting err="conf: 1 problem\n  - PARCEL_DB_MAX_CONN: unknown variable; did you mean PARCEL_DB_MAX_CONNS?"
```

### C2 (d) required variable empty (parcel-api)

- **Status:** Observed (took 1.757s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** exited with code 1 after 1.757s; services started=true

```text
{"time":"2026-11-29T09:32:23.40551747Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:32:23.405839527Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:32:23.405877754Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:32:23.406888145Z","level":"WARN","msg":"database unreachable, retrying","attempt":1,"retry_in":"250ms","err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:32:23.657747983Z","level":"WARN","msg":"database unreachable, retrying","attempt":2,"retry_in":"500ms","err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:32:24.158821083Z","level":"WARN","msg":"database unreachable, retrying","attempt":3,"retry_in":"1s","err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:32:25.159630751Z","level":"ERROR","msg":"start failed","service":"postgres","err":"start postgres: database unreachable after 4 attempts over 2s: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:32:25.159681444Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:32:25.159867186Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:32:25.159894335Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:32:25.159899902Z","level":"INFO","msg":"exit","goroutines":1,"err":"start postgres: database unreachable after 4 attempts over 2s: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:32:25.159909192Z","level":"ERROR","msg":"exiting","err":"start postgres: database unreachable after 4 attempts over 2s: failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
```

### C3 Secrets never leak (parcel-api)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 1 secrets

### C4 Config documentation is current (parcel-api)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C5 SIGTERM during startup (parcel-api)

- **Status:** Fail (took 319ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 319ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:32:38.762315856Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:32:38.762618073Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:32:38.762690511Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:32:38.772285093Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:32:38.772410004Z","level":"INFO","msg":"starting","service":"migrations"}
{"time":"2026-11-29T09:32:38.779533652Z","level":"INFO","msg":"migrations applied"}
{"time":"2026-11-29T09:32:38.780436355Z","level":"INFO","msg":"started","service":"migrations"}
{"time":"2026-11-29T09:32:38.78045926Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:32:38.780545551Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:32:38.780550197Z","level":"INFO","msg":"starting","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:38.780554817Z","level":"INFO","msg":"started","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:38.780556166Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:32:38.78055801Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:32:38.780560117Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C6 Double signal (parcel-api)

- **Status:** Pass (took 226ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 226ms after the second signal; logged=true; load: 172 requests, statuses map[0:12 200:160], transport errors map[eof:1 refused:10 reset:1], dropped 0, p50 2ms p95 3ms p99 3ms

```text
{"time":"2026-11-29T09:32:50.131537709Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.223,"bytes":214,"request_id":"1e83e0c417845fef"}
{"time":"2026-11-29T09:32:50.152766502Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.536,"bytes":214,"request_id":"03cdc67e7904f4e7"}
{"time":"2026-11-29T09:32:50.171964487Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.57,"bytes":214,"request_id":"3a5a24a3ab8c154f"}
{"time":"2026-11-29T09:32:50.191642831Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.106,"bytes":214,"request_id":"ec39a0b39963407b"}
{"time":"2026-11-29T09:32:50.212520962Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.307,"bytes":214,"request_id":"892844f9677fa6cf"}
{"time":"2026-11-29T09:32:50.23251772Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.504,"bytes":214,"request_id":"4ea77d287d29df41"}
{"time":"2026-11-29T09:32:50.252844391Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.698,"bytes":214,"request_id":"0f79ce6ec509677b"}
{"time":"2026-11-29T09:32:50.271617104Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.333,"bytes":214,"request_id":"341102a06e744677"}
{"time":"2026-11-29T09:32:50.292387653Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.288,"bytes":214,"request_id":"0ce75cdd24023cd6"}
{"time":"2026-11-29T09:32:50.311779848Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.325,"bytes":214,"request_id":"3e5293d7c4c300b5"}
{"time":"2026-11-29T09:32:50.33207211Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":0.955,"bytes":214,"request_id":"12bbf7d8dcb8c409"}
{"time":"2026-11-29T09:32:50.351804273Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.198,"bytes":214,"request_id":"d91f27a2e70c27aa"}
{"time":"2026-11-29T09:32:50.37273252Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":1.571,"bytes":214,"request_id":"bc7c6f015777086d"}
{"time":"2026-11-29T09:32:50.394667474Z","level":"INFO","msg":"request","method":"GET","path":"/parcels/PD-0000-0001","status":200,"duration_ms":0.809,"bytes":214,"request_id":"bf1d8c1a89d57195"}
{"time":"2026-11-29T09:32:50.405588089Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C7 (a) handler panic (parcel-api)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 500 (err none); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T09:32:57.15711325Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:32:57.157167995Z","level":"INFO","msg":"starting","service":"migrations"}
{"time":"2026-11-29T09:32:57.160896591Z","level":"INFO","msg":"migrations applied"}
{"time":"2026-11-29T09:32:57.161724512Z","level":"INFO","msg":"started","service":"migrations"}
{"time":"2026-11-29T09:32:57.161754059Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:32:57.161841478Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:32:57.161847793Z","level":"INFO","msg":"starting","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:57.161863626Z","level":"INFO","msg":"started","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:32:57.161866238Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:32:57.161870989Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:32:57.162222129Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:32:57.36099485Z","level":"ERROR","msg":"handler panic","panic":"debug: injected handler panic","method":"POST","path":"/debug/panic","request_id":"","stack":"goroutine 49 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\nmain.run.withRecover.func8.1()\n\tgithub.com/Izmno/groundwork-tests/scenarios/parcel-desk/cmd/parcel-api/http.go:196 +0xea\npanic({0x8d2d40?, 0x9d5450?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x28ecad100808?, 0x28ecad11e100?}, 0x28ecad1469b8?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x28ecad0ec3c0?, {0x9de150?, 0x28ecad154000?}, 0x28ecad1469e0?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x28ecad0ec300?, {0x9de150, 0x28ecad154000}, 0x28ecad14e000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x0?, {0x9de150, 0x28ecad154000}, 0x28ecad14e000)\n\tnet/http/server.go:2828 +0x1c7\nmain.run.withRecover.func8({0x9de150?, 0x28ecad154000?}, 0x7fb493e9cbf0?)\n\tgithub.com/Izmno/groundwork-tests/scenarios/parcel-desk/cmd/parcel-api/http.go:199 +0x75\nnet/http.HandlerFunc.ServeHTTP(0x28ecad0fc750?, {0x9de150?, 0x28ecad154000?}, 0x10?)\n\tnet/http/server.go:2286 +0x29\nmain.(*httpServer).Start.(*httpServer).track.func4({0x9de150, 0x28ecad154000}, 0x28ecad14e000)\n\tgithub.com/Izmno/groundwork-tests/scenarios/parcel-desk/cmd/parcel-api/http.go:78 +0xb2\nnet/http.HandlerFunc.ServeHTTP(0x481dd9?, {0x9de150?, 0x28ecad154000?}, 0x28ecad146b68?)\n\tnet/http/server.go:2286 +0x29\nnet/http.serverHandler.ServeHTTP({0x28ecad11e080?}, {0x9de150?, 0x28ecad154000?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x28ecad124120, {0x9df618, 0x28ecad11a120})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 8\n\tnet/http/server.go:3464 +0x485\n"}
```

### C7 (b) app.Go panic (parcel-api)

- **Status:** Pass (took 5.216s)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 5.216s (wait err none); stack in JSON=true; services stopped=[debug-worker daily-counts-refresher api migrations postgres admin]

```text
{"time":"2026-11-29T09:33:10.090277849Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:33:10.090522719Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:33:10.090538167Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:10.090545014Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:10.090549041Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:33:10.090692769Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:33:10.090710007Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:33:10.090723386Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:33:10.090727006Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:33:10.090878289Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:33:10.090977637Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:33:10.091825272Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:33:10.092080478Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:33:10.092164755Z","level":"INFO","msg":"exit","goroutines":3,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:33:10.092357547Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (parcel-api)

- **Status:** Observed (took 222ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 222ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:33:16.751856161Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:33:16.751858758Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:33:16.752200103Z","level":"INFO","msg":"running","services":6}
panic: debug: injected bare goroutine panic

goroutine 9 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 23
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C8 A worker that quietly exits (parcel-api)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:33:24.008358503Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:33:24.008374785Z","level":"INFO","msg":"starting","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:24.00838759Z","level":"INFO","msg":"started","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:24.008389474Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:33:24.008392328Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:33:24.008742827Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:33:24.20373522Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T09:33:24.203844079Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C9 Failure during shutdown (parcel-api)

- **Status:** Fail (took 3.778s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:33:41.557496044Z","level":"ERROR","msg":"service failure","err":"debug: injected failure via app.Fail"}
{"time":"2026-11-29T09:33:44.549565201Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:33:44.549697643Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:33:44.549703577Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:44.549732834Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:44.549736985Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:33:44.550252593Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:33:44.550279911Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:33:44.550289103Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:33:44.550292162Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:33:44.550497741Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:33:44.550507408Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:33:44.550630242Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:33:44.550671455Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:33:44.550678144Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### C10 Start timeout leak (parcel-api)

- **Status:** Fail (took 10.248s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:33:48.574121126Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:33:48.574123044Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:48.574126861Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:33:48.574129508Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:33:48.574251819Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:33:48.574255859Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:33:48.574260557Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:33:48.574262893Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:33:48.574370864Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:33:48.574382351Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:33:48.574409446Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:33:48.574423585Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:33:48.574428384Z","level":"INFO","msg":"exit","goroutines":7,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:33:51.576586802Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T09:33:56.577482195Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C11 Shutdown budget vs grace period (parcel-api)

- **Status:** Fail (took 30.401s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.401s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:34:28.376896851Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:34:28.376900315Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:34:28.376902597Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:34:28.376904595Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:34:28.37690645Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:34:28.376960566Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:34:28.376963866Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:34:28.3769658Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:34:28.376967862Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:34:28.377224404Z","level":"INFO","msg":"running","services":10}
{"time":"2026-11-29T09:34:28.701789759Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:34:28.701852113Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:34:33.706175559Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:34:53.725643669Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:34:53.725745721Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C12 Drain delay on a failure (parcel-api)

- **Status:** Observed (took 5.236s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.236s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
readyz + 5.01s  0 Get "http://localhost:19090/readyz": EOF
```

### C13 RunFunc survives a start timeout (parcel-api)

- **Status:** Fail (took 10.205s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:35:18.04368022Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:35:18.053261512Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:35:18.053310576Z","level":"INFO","msg":"starting","service":"migrations"}
{"time":"2026-11-29T09:35:18.060271779Z","level":"INFO","msg":"migrations applied"}
{"time":"2026-11-29T09:35:18.061057126Z","level":"INFO","msg":"started","service":"migrations"}
{"time":"2026-11-29T09:35:18.061080694Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:35:18.061169636Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:35:18.061300415Z","level":"INFO","msg":"starting","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:35:18.061330663Z","level":"INFO","msg":"started","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:35:18.061333275Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:35:18.061339186Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:35:18.061674219Z","level":"INFO","msg":"running","services":6}
```

### P1 SIGTERM mid request stream (parcel-api)

- **Status:** Pass (took 15.835s)
- **Expected:** readyz 503 within 250ms of SIGTERM; requests served during the 5s drain; then the listener closes; zero resets, EOFs or 5xx; exit 0 within drain + stop timeout
- **Observed:** run 1: Pass, readyz not-200 115ms after SIGTERM; 982/982 requests started during the drain succeeded; 261 failed after the listener closed (expected: refused or reset by docker-proxy); 0 resets/EOFs/5xx on requests sent before it closed; exit 0 after 5.297s — run 2: Pass, readyz not-200 123ms after SIGTERM; 983/983 requests started during the drain succeeded; 257 failed after the listener closed (expected: refused or reset by docker-proxy); 0 resets/EOFs/5xx on requests sent before it closed; exit 0 after 5.277s — run 3: Pass, readyz not-200 138ms after SIGTERM; 984/984 requests started during the drain succeeded; 254 failed after the listener closed (expected: refused or reset by docker-proxy); 0 resets/EOFs/5xx on requests sent before it closed; exit 0 after 5.26s

```text
readyz: -5.00s 200, +0.11s 503, +5.14s 0
load: 2283 requests, statuses map[0:261 200:1617 201:405], transport errors map[eof:9 refused:246 reset:6], dropped 0, p50 2ms p95 3ms p99 4ms
{"time":"2026-11-29T09:35:47.131365238Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:35:47.131388638Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:35:52.13171971Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:35:52.131764387Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:35:52.13176795Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:35:52.131772761Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:35:52.131775425Z","level":"INFO","msg":"stopping","service":"api"}
...
{"time":"2026-11-29T09:35:52.136707508Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:35:52.136713109Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:35:52.141862529Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:35:52.142147011Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:35:52.142783823Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:35:52.143108897Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:35:52.143278699Z","level":"INFO","msg":"exit","goroutines":3,"err":null}
```

### P2 (a) finish mode, export longer than the stop budget (parcel-api)

- **Status:** Pass (took 1m12.771s)
- **Expected:** the export keeps streaming through the drain and Shutdown, is cut when the stop budget runs out; the client sees a truncated stream (no clean EOF), the log says rows sent and why; the pool closes cleanly after the handler released its connection; exit within the grace period
- **Observed:** run 1: Pass, client: status 200, 1543522 rows, 146.2 MB, complete trailer=false, end=truncated (unexpected EOF), took 34.8s; log abort: rows_sent=1830000 reason="stop deadline reached, connection closed by the server" at +24.1s; exit 1 after 24.3s (SIGKILLed=false, wait err=false) — run 2: Pass, client: status 200, 1544380 rows, 146.2 MB, complete trailer=false, end=truncated (unexpected EOF), took 34.9s; log abort: rows_sent=1816888 reason="stop deadline reached, connection closed by the server" at +24.1s; exit 1 after 24.3s (SIGKILLed=false, wait err=false) — run 3: Pass, client: status 200, 1550970 rows, 146.9 MB, complete trailer=false, end=truncated (unexpected EOF), took 35s; log abort: rows_sent=1627626 reason="stop deadline reached, connection closed by the server" at +24.1s; exit 1 after 24.2s (SIGKILLed=false, wait err=false)

```text
{"time":"2026-11-29T09:36:47.806742365Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:36:47.806855349Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:36:52.807145963Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:36:52.807217018Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:36:52.807220707Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:36:52.807228098Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:36:52.807230777Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:37:11.807337449Z","level":"WARN","msg":"http shutdown deadline reached, closing connections","server":"api","active_requests":1}
{"time":"2026-11-29T09:37:11.807925372Z","level":"ERROR","msg":"export aborted","request_id":"008e7a3ed4e3a3db","month":"2026-10","reason":"stop deadline reached, connection closed by the server","rows_sent":1830000,"duration":"34.074412227s","err":"write tcp 172.18.0.4:8080->172.18.0.1:38372: use of closed network connection"}
{"time":"2026-11-29T09:37:11.808369681Z","level":"INFO","msg":"request","method":"GET","path":"/exports/delivered","status":0,"duration_ms":34103.566,"bytes":173434575,"request_id":"008e7a3ed4e3a3db"}
{"time":"2026-11-29T09:37:11.808474992Z","level":"ERROR","msg":"stop failed","service":"api","err":"stop api: shutdown: context deadline exceeded (closed 1 active requests)"}
{"time":"2026-11-29T09:37:11.808486588Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:37:11.808502234Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:37:11.808504874Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:37:11.829147859Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:37:11.82918804Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:37:11.829276315Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:37:11.829280423Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:37:11.829287069Z","level":"INFO","msg":"exit","goroutines":5,"err":"stop api: shutdown: context deadline exceeded (closed 1 active requests)"}
{"time":"2026-11-29T09:37:11.829300683Z","level":"ERROR","msg":"exiting","err":"stop api: shutdown: context deadline exceeded (closed 1 active requests)"}
```

### P2 (b) cut mode (parcel-api)

- **Status:** Pass (took 18.407s)
- **Expected:** the export is cut as soon as the HTTP server starts shutting down (after the drain); truncated stream, log with rows sent and reason; the pool closes cleanly; exit 0 shortly after the drain
- **Observed:** run 1: Pass, client: status 200, 756255 rows, 71.3 MB, complete trailer=false, end=truncated (unexpected EOF), took 17s; log abort: rows_sent=830220 reason="shutdown (PARCEL_EXPORT_ON_SHUTDOWN=cut)" at +5.7s; exit 0 after 6.3s (SIGKILLed=false, wait err=false) — run 2: Pass, client: status 200, 730995 rows, 68.9 MB, complete trailer=false, end=truncated (unexpected EOF), took 16.4s; log abort: rows_sent=859130 reason="shutdown (PARCEL_EXPORT_ON_SHUTDOWN=cut)" at +5.4s; exit 0 after 5.8s (SIGKILLed=false, wait err=false) — run 3: Pass, client: status 200, 768779 rows, 72.5 MB, complete trailer=false, end=truncated (unexpected EOF), took 17.3s; log abort: rows_sent=819044 reason="shutdown (PARCEL_EXPORT_ON_SHUTDOWN=cut)" at +5.8s; exit 0 after 6.3s (SIGKILLed=false, wait err=false)

```text
{"time":"2026-11-29T09:38:53.012140842Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:38:53.012184596Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:38:58.013056634Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:38:58.013324908Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:38:58.013346496Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:38:58.013461221Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:38:58.013489793Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:38:58.569705787Z","level":"ERROR","msg":"export aborted","request_id":"b2ee873d3e692f12","month":"2026-10","reason":"shutdown (PARCEL_EXPORT_ON_SHUTDOWN=cut)","rows_sent":830220,"duration":"15.634608057s","err":null}
{"time":"2026-11-29T09:38:58.569976883Z","level":"INFO","msg":"request","method":"GET","path":"/exports/delivered","status":0,"duration_ms":15663.593,"bytes":78267907,"request_id":"b2ee873d3e692f12"}
{"time":"2026-11-29T09:38:59.071667916Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:38:59.071700768Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:38:59.071716317Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:38:59.071719197Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:38:59.071806206Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:38:59.071811383Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:38:59.072004502Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:38:59.072009486Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:38:59.072015716Z","level":"INFO","msg":"exit","goroutines":6,"err":null}
```

### P2 (c) finish mode, export fits in the budget (parcel-api)

- **Status:** Partial (took 27.388s)
- **Expected:** the export completes (all rows, X-Export-Complete trailer), then the process exits 0. Partial when the server finished but bytes still in flight were lost when the container exited
- **Observed:** run 1: Partial, client: status 200, 1660607 rows, 157.3 MB, complete trailer=false, end=truncated (unexpected EOF), took 18.8s; log abort: none; export finished rows_sent=2000000 at +8.1s; exit 0 after 8.4s (SIGKILLed=false, wait err=false) — run 2: Partial, client: status 200, 1853930 rows, 175.8 MB, complete trailer=false, end=truncated (unexpected EOF), took 21s; log abort: none; export finished rows_sent=2000000 at +10.2s; exit 0 after 10.6s (SIGKILLed=false, wait err=false) — run 3: Partial, client: status 200, 1673142 rows, 158.5 MB, complete trailer=false, end=truncated (unexpected EOF), took 18.9s; log abort: none; export finished rows_sent=2000000 at +7.9s; exit 0 after 8.5s (SIGKILLed=false, wait err=false)

```text
{"time":"2026-11-29T09:40:04.152830353Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:40:04.152994598Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:40:09.153602375Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:40:09.15369246Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:40:09.15369731Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:40:09.15372054Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:40:09.153724937Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:40:12.127329295Z","level":"INFO","msg":"export finished","request_id":"3269018e1b959420","month":"2026-10","rows_sent":2000000,"duration":"18.07274825s"}
{"time":"2026-11-29T09:40:12.127382766Z","level":"INFO","msg":"request","method":"GET","path":"/exports/delivered","status":200,"duration_ms":18106.905,"bytes":189704554,"request_id":"3269018e1b959420"}
{"time":"2026-11-29T09:40:12.342984037Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:40:12.343019586Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:40:12.343060759Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:40:12.343065156Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:40:12.343225652Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:40:12.343234738Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:40:12.3432908Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:40:12.343294619Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:40:12.343300683Z","level":"INFO","msg":"exit","goroutines":5,"err":null}
```

### P2 (d) wrong registration order: pool before the API server (parcel-api)

- **Status:** Observed (took 1m32.997s)
- **Expected:** watch item: the pool is stopped while the export still holds a connection. Record whether it deadlocks, panics, or how long shutdown takes
- **Observed:** run 1: Observed, client: status 200, 1856736 rows, 176.0 MB, complete trailer=false, end=truncated (unexpected EOF), took 42s; log abort: none; export finished rows_sent=2000000 at +30.7s; exit 1 after 31.1s (SIGKILLed=false, wait err=false) — run 2: Observed, client: status 200, 1755905 rows, 166.4 MB, complete trailer=false, end=truncated (unexpected EOF), took 39.7s; log abort: none; export finished rows_sent=2000000 at +28.7s; exit 1 after 28.9s (SIGKILLed=false, wait err=false) — run 3: Observed, client: status 200, 1933755 rows, 183.4 MB, complete trailer=false, end=truncated (unexpected EOF), took 43.7s; log abort: none; export finished rows_sent=2000000 at +32.7s; exit 1 after 33.1s (SIGKILLed=false, wait err=false)

```text
{"time":"2026-11-29T09:41:23.221081384Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:41:23.22117042Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:41:28.221505522Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:41:28.221578327Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:41:28.221581911Z","level":"INFO","msg":"stopping","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:41:28.221587152Z","level":"INFO","msg":"stopped","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:41:28.221590566Z","level":"INFO","msg":"stopping","service":"migrations"}
{"time":"2026-11-29T09:41:28.221594669Z","level":"INFO","msg":"stopped","service":"migrations"}
{"time":"2026-11-29T09:41:28.221596788Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:41:48.221842288Z","level":"ERROR","msg":"stop failed","service":"postgres","err":"stop postgres: context deadline exceeded"}
{"time":"2026-11-29T09:41:48.221907463Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:41:53.814425454Z","level":"INFO","msg":"export finished","request_id":"748059e33f956ffc","month":"2026-10","rows_sent":2000000,"duration":"40.659761261s"}
{"time":"2026-11-29T09:41:53.814470785Z","level":"INFO","msg":"request","method":"GET","path":"/exports/delivered","status":200,"duration_ms":40689.266,"bytes":189704554,"request_id":"748059e33f956ffc"}
{"time":"2026-11-29T09:41:54.058114767Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:41:54.058160691Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:41:54.058353414Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:41:54.058395727Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:41:54.058407575Z","level":"INFO","msg":"exit","goroutines":3,"err":"stop postgres: context deadline exceeded"}
{"time":"2026-11-29T09:41:54.058420754Z","level":"ERROR","msg":"exiting","err":"stop postgres: context deadline exceeded"}
```

### P3 (a) database comes back during the retry (parcel-api)

- **Status:** Pass (took 39.102s)
- **Expected:** retries with backoff, logs each attempt at WARN, readyz 503 while waiting, becomes ready once Postgres is back
- **Observed:** run 1: Pass, 6 retry attempts logged (levels map[WARN:6]); readyz 503 while waiting=true; ready 3s after Postgres came back (err <nil>) — run 2: Pass, 6 retry attempts logged (levels map[WARN:6]); readyz 503 while waiting=true; ready 3s after Postgres came back (err <nil>) — run 3: Pass, 6 retry attempts logged (levels map[WARN:6]); readyz 503 while waiting=true; ready 3s after Postgres came back (err <nil>)

```text
readyz: +0.00s 503
{"time":"2026-11-29T09:43:32.833816804Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:43:32.834309662Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:43:32.834375943Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:43:32.83867115Z","level":"WARN","msg":"database unreachable, retrying","attempt":1,"retry_in":"250ms","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:37150->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:43:33.092513946Z","level":"WARN","msg":"database unreachable, retrying","attempt":2,"retry_in":"500ms","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:37156->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:43:33.595948431Z","level":"WARN","msg":"database unreachable, retrying","attempt":3,"retry_in":"1s","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:37170->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:43:34.599071721Z","level":"WARN","msg":"database unreachable, retrying","attempt":4,"retry_in":"2s","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:37182->172.18.0.3:15432: read: connection reset by peer"}
...
{"time":"2026-11-29T09:43:45.625016703Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:43:45.625111407Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:43:45.625131036Z","level":"INFO","msg":"starting","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:43:45.625143672Z","level":"INFO","msg":"started","service":"daily-counts-refresher"}
{"time":"2026-11-29T09:43:45.625146108Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:43:45.625149458Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:43:45.625538157Z","level":"INFO","msg":"running","services":6}
```

### P3 (b) database stays down past the retry limit (parcel-api)

- **Status:** Pass (took 11.979s)
- **Expected:** exits non-zero shortly after PARCEL_DB_CONNECT_RETRY (6s), with one clear error; started services stopped
- **Observed:** run 1: Pass, exit 1 after 4s (wait err <nil>); services stopped [admin] — run 2: Pass, exit 1 after 4s (wait err <nil>); services stopped [admin] — run 3: Pass, exit 1 after 4s (wait err <nil>); services stopped [admin]

```text
{"time":"2026-11-29T09:44:29.745355949Z","level":"WARN","msg":"database unreachable, retrying","attempt":1,"retry_in":"250ms","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:35994->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:29.998813394Z","level":"WARN","msg":"database unreachable, retrying","attempt":2,"retry_in":"500ms","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:35996->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:30.503047181Z","level":"WARN","msg":"database unreachable, retrying","attempt":3,"retry_in":"1s","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:36006->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:31.507251219Z","level":"WARN","msg":"database unreachable, retrying","attempt":4,"retry_in":"2s","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:36022->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:33.51061671Z","level":"ERROR","msg":"start failed","service":"postgres","err":"start postgres: database unreachable after 5 attempts over 6s: failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:36036->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:33.510641356Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:44:33.510771396Z","level":"INFO","msg":"exit","goroutines":3,"err":"start postgres: database unreachable after 5 attempts over 6s: failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:36036->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:33.510776865Z","level":"ERROR","msg":"exiting","err":"start postgres: database unreachable after 5 attempts over 6s: failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:36036->172.18.0.3:15432: read: connection reset by peer"}
```

### P3 (c) SIGTERM during the retry (parcel-api)

- **Status:** Fail (took 672ms)
- **Expected:** SIGTERM aborts the retry promptly, the admin server is stopped, exit within a few seconds
- **Observed:** run 1: Fail, exit 2 after 217ms (wait err <nil>); services stopped [] — run 2: Fail, exit 2 after 219ms (wait err <nil>); services stopped [] — run 3: Fail, exit 2 after 236ms (wait err <nil>); services stopped []
- **Suspect:** same root cause as C5: no signal handler during Start, and the start context ignores Run's context **Confirmed**

```text
{"time":"2026-11-29T09:44:49.459641572Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:44:49.460024415Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:44:49.464661579Z","level":"WARN","msg":"database unreachable, retrying","attempt":1,"retry_in":"250ms","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:53962->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:49.718405849Z","level":"WARN","msg":"database unreachable, retrying","attempt":2,"retry_in":"500ms","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:53964->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:50.222500569Z","level":"WARN","msg":"database unreachable, retrying","attempt":3,"retry_in":"1s","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:53974->172.18.0.3:15432: read: connection reset by peer"}
{"time":"2026-11-29T09:44:51.226309736Z","level":"WARN","msg":"database unreachable, retrying","attempt":4,"retry_in":"2s","err":"failed to connect to `user=parcel database=parcels`: 172.18.0.3:15432 (toxiproxy): failed to receive message: read tcp 172.18.0.2:53990->172.18.0.3:15432: read: connection reset by peer"}
```

### P4 Database fails during a long request (parcel-api)

- **Status:** Pass (took 22.334s)
- **Expected:** the export ends with a logged error (request ID, rows sent); the client sees a failed stream, not a clean EOF; the process keeps running; readyz 503 while the link is down; the pool recovers when it comes back
- **Observed:** run 1: Pass, client: status 200, 431779 rows, 40.7 MB, complete trailer=false, end=truncated (unexpected EOF), took 9.7s; log: rows_sent=431781 reason="database error" err="unexpected EOF" (request_id=true); running=true; readyz 503 during=true; ready 0s after restore (err <nil>); lookup after: 200 — run 2: Pass, client: status 200, 388476 rows, 36.6 MB, complete trailer=false, end=truncated (unexpected EOF), took 8.7s; log: rows_sent=388501 reason="database error" err="unexpected EOF" (request_id=true); running=true; readyz 503 during=true; ready 0s after restore (err <nil>); lookup after: 200 — run 3: Pass, client: status 200, 405613 rows, 38.2 MB, complete trailer=false, end=truncated (unexpected EOF), took 9.1s; log: rows_sent=405640 reason="database error" err="unexpected EOF" (request_id=true); running=true; readyz 503 during=true; ready 0s after restore (err <nil>); lookup after: 200

```text
readyz: +0.25s 0, +0.68s 503
{"time":"2026-11-29T09:45:20.284375175Z","level":"ERROR","msg":"export aborted","request_id":"304ec49f737ccfed","month":"2026-10","reason":"database error","rows_sent":431781,"duration":"5.990406899s","err":"unexpected EOF"}
{"time":"2026-11-29T09:45:20.28448196Z","level":"INFO","msg":"request","method":"GET","path":"/exports/delivered","status":0,"duration_ms":6017.664,"bytes":40651558,"request_id":"304ec49f737ccfed"}
```

### P5 Database latency (2s for 60s under load) (parcel-api)

- **Status:** Pass (took 3m47.466s)
- **Expected:** no request hangs past its budget (1s DB + margin: 1.5s); 503/504 with a clear body; no goroutine pile-up; full recovery within 5s of removing the latency
- **Observed:** run 1: Pass, max latency during 523ms; statuses during map[200:44 201:4 503:6001]; sample body "503 {\"error\":\"database busy, retry later\"}"; goroutines before 13, early in the incident 156, late in it 157, 10s after 63; last failure 0s after removal — run 2: Pass, max latency during 1.002s; statuses during map[200:45 201:5 503:6001 504:1]; sample body "503 {\"error\":\"database busy, retry later\"}"; goroutines before 13, early in the incident 155, late in it 155, 10s after 63; last failure 0s after removal — run 3: Pass, max latency during 1.002s; statuses during map[200:44 201:5 503:5995 504:1]; sample body "503 {\"error\":\"database busy, retry later\"}"; goroutines before 13, early in the incident 154, late in it 155, 10s after 63; last failure 0s after removal

```text
load: 8549 requests, statuses map[200:2293 201:254 503:6001 504:1], transport errors map[], dropped 0, p50 501ms p95 502ms p99 502ms
{"time":"2026-11-29T09:46:21.917433454Z","level":"WARN","msg":"database error","op":"create","status":503,"err":"no free database connection (waited 500ms)","request_id":"dd0f34c3c034b576"}
{"time":"2026-11-29T09:46:21.928660963Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"d5d8d6d3a9ffec9b"}
{"time":"2026-11-29T09:46:21.937756898Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"ec2eab3167b05e96"}
...
{"time":"2026-11-29T09:47:21.907593252Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"07e5aec5c818db8b"}
{"time":"2026-11-29T09:47:21.924271422Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"8330bae4c3a91d0a"}
{"time":"2026-11-29T09:47:21.933208176Z","level":"WARN","msg":"database error","op":"create","status":503,"err":"no free database connection (waited 500ms)","request_id":"da24afcae5133b61"}
```

### P6 DB pool exhaustion (2 connections, 5 exports, lookups) (parcel-api)

- **Status:** Pass (took 1m50.356s)
- **Expected:** lookups fail fast (503 within the 500ms acquire timeout) instead of hanging; this is logged; readiness stays up; shutdown does not deadlock
- **Observed:** run 1: Pass, exports: statuses map[200:2 503:3]; lookups: 500 requests, statuses map[503:500], transport errors map[], dropped 0, p50 501ms p95 502ms p99 508ms, max latency 511ms; 503 'database busy' log lines; readyz always 200=true; exit 1 after 24.3s (wait err <nil>) — run 2: Pass, exports: statuses map[200:2 503:3]; lookups: 500 requests, statuses map[503:500], transport errors map[], dropped 0, p50 501ms p95 502ms p99 504ms, max latency 515ms; 503 'database busy' log lines; readyz always 200=true; exit 1 after 24.3s (wait err <nil>) — run 3: Pass, exports: statuses map[200:2 503:3]; lookups: 499 requests, statuses map[503:499], transport errors map[], dropped 0, p50 502ms p95 502ms p99 507ms, max latency 515ms; 502 'database busy' log lines; readyz always 200=true; exit 1 after 24.3s (wait err <nil>)

```text
readyz: +0.00s 200
{"time":"2026-11-29T09:50:55.754408517Z","level":"WARN","msg":"database error","op":"export","status":503,"err":"no free database connection (waited 500ms)","request_id":"2d16553d335b3114"}
{"time":"2026-11-29T09:50:55.855734113Z","level":"WARN","msg":"database error","op":"export","status":503,"err":"no free database connection (waited 500ms)","request_id":"3bdacce1b0c7db5f"}
{"time":"2026-11-29T09:50:55.964526613Z","level":"WARN","msg":"database error","op":"export","status":503,"err":"no free database connection (waited 500ms)","request_id":"69e6098ab7c4850f"}
{"time":"2026-11-29T09:50:57.077094426Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"e69fb1a28c1f96c2"}
...
{"time":"2026-11-29T09:51:07.037903758Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"57089ce3d87d18d2"}
{"time":"2026-11-29T09:51:07.056034111Z","level":"WARN","msg":"database error","op":"lookup","status":503,"err":"no free database connection (waited 500ms)","request_id":"1c16b96acb12399c"}
{"time":"2026-11-29T09:51:31.176997711Z","level":"ERROR","msg":"stop failed","service":"api","err":"stop api: shutdown: context deadline exceeded (closed 2 active requests)"}
{"time":"2026-11-29T09:51:31.214802936Z","level":"INFO","msg":"exit","goroutines":5,"err":"stop api: shutdown: context deadline exceeded (closed 2 active requests)"}
```

### P7 Load test (ramp to 1000 rps, 5 min) (parcel-api)

- **Status:** Pass (took 6m15.196s)
- **Expected:** lookups p99 under 50ms at 200 rps (requirement); record percentiles, memory and goroutines up to 1000 rps; under 1% errors
- **Observed:** p99 at 200 rps 3ms; 323607 requests, 0.00% failed or dropped

```text
 200 rps for 30s: 5989 requests, statuses map[200:5390 201:599], transport errors map[], dropped 0, p50 2ms p95 2ms p99 3ms; max goroutines 13, max heap 3.6 MB
 400 rps for 15s: 5978 requests, statuses map[200:5380 201:598], transport errors map[], dropped 0, p50 2ms p95 2ms p99 3ms; max goroutines 17, max heap 3.6 MB
 600 rps for 15s: 8992 requests, statuses map[200:8092 201:900], transport errors map[], dropped 0, p50 1ms p95 2ms p99 3ms; max goroutines 25, max heap 3.2 MB
 800 rps for 15s: 11981 requests, statuses map[200:10782 201:1199], transport errors map[], dropped 0, p50 1ms p95 2ms p99 3ms; max goroutines 32, max heap 3.8 MB
1000 rps for 5m0s: 290667 requests, statuses map[200:261600 201:29067], transport errors map[], dropped 0, p50 1ms p95 2ms p99 3ms; max goroutines 43, max heap 4.2 MB
```

### S1 Drain delay vs canceling the Run context (groundwork app (in process))

- **Status:** Fail (took 3.107s)
- **Expected:** canceling the Run context during the drain ends the drain promptly
- **Observed:** draining at 112ms, Run context canceled at 312ms, Run returned at 3.107s (2.795s after the cancel)
- **Suspect:** WithDrainDelay uses a plain timer that cannot be interrupted: canceling the Run context during the drain does nothing until it elapses **Confirmed**

```text
a := app.New(app.WithoutSignals(), app.WithDrainDelay(3 * time.Second))
a.Add(app.RunFunc("fails", func(ctx context.Context) error { time.Sleep(100 * time.Millisecond); return errors.New("boom") }))
// Run(ctx); cancel ctx 200ms after State() == StateDraining
```

### S2 Drain signal for long-running handlers (parcel-api)

- **Status:** Observed (took 0s)
- **Expected:** a handler can learn that the app is draining or stopping without polling
- **Observed:** app has no drain notification (no channel, hook or context). parcel-api polls App.State() per request to send `Connection: close` while draining (P1), and uses http.Server.RegisterOnShutdown to cut exports (P2 b). The request context is not canceled by Shutdown; with BaseContext derived from the start context it is canceled when Stop begins, or right after startup when a start timeout is set (C13), so it cannot be used either.
- **Suspect:** there is no built-in way for a handler to know the app is draining except polling app.State(); long-running handlers have no shutdown signal other than the request context, which http.Server.Shutdown does not cancel **Confirmed**

## Suspects

- **C5 (parcel-api):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C8 (parcel-api):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C9 (parcel-api):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C10 (parcel-api):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C11 (parcel-api):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C13 (parcel-api):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **P3 (parcel-api):** same root cause as C5: no signal handler during Start, and the start context ignores Run's context **Confirmed**
- **S1 (groundwork app (in process)):** WithDrainDelay uses a plain timer that cannot be interrupted: canceling the Run context during the drain does nothing until it elapses **Confirmed**
- **S2 (parcel-api):** there is no built-in way for a handler to know the app is draining except polling app.State(); long-running handlers have no shutdown signal other than the request context, which http.Server.Shutdown does not cancel **Confirmed**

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

## Extra-code ledger

Non-business code in `cmd/parcel-api` (1017 lines in total, about 420 of them business logic in `parcels.go`). The fault-injection contract (`harness/faults`) is test scaffolding and not counted. Line counts include comments.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `http.go` | `httpServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `ErrorLog` to slog, `BaseContext` that drops the start context's cancellation, Stop = `Shutdown` with a 1s margin carved from the stop deadline, then `Close` and wait for in-flight handlers so they release pool connections | 95 | groundwork (`apphttp` integration module) |
| `http.go` | Shutdown notification for long handlers (`RegisterOnShutdown` channel) and `Connection: close` while draining, polling `App.State()` per request | 14 | groundwork (`app` drain signal + `apphttp`) |
| `http.go` | Request logging middleware: request ID (generated or `X-Request-ID`), status/bytes capturing writer with `Unwrap` for `ResponseController`, one JSON line per request | 62 | integration module (`apphttp`) |
| `http.go` | Panic recovery middleware logging through slog with stack, passing `http.ErrAbortHandler` through | 20 | integration module (`apphttp`) |
| `http.go` | `/healthz`, `/readyz` from `App.State()` plus a pool ping that is skipped when the pool is saturated | 25 | groundwork (readiness handler with checks) + service (the check) |
| `http.go` | `/vars`: goroutines, heap, pool stats for the checks | 22 | integration module (expvar/metrics) |
| `db.go` | Postgres pool as a Service: connect retry with exponential backoff for `DB_CONNECT_RETRY`, logging each attempt | 45 | groundwork retry helper + pgx integration module |
| `db.go` | Pool Stop: `pgxpool.Close` has no context and blocks until every connection is released, so it runs on a goroutine raced against the stop deadline | 20 | pgx integration module |
| `db.go` | Migrations as a Service with a no-op Stop (a `BeforeStart` hook runs before the pool service exists), advisory lock | 27 | groundwork (ordered start hooks) / service |
| `db.go` | Materialized-view refresher: ticker loop inside a `RunFunc`, errors logged and retried | 24 | groundwork (`app.Every(name, interval, fn)`) |
| `main.go` | Applying config-driven options (`WithLogger`, timeouts, drain delay) to the App that `app.Main` created | 9 | groundwork (API change, same as canary) |
| `main.go` | Logger from `LOG_LEVEL` and `LOG_FORMAT` (json/text), including a `LogFormat` type for validation | 20 | groundwork or a small logging integration |
| `main.go` | `ExportMode` type with `UnmarshalText` to validate an enum (conf has no `oneof`) | 12 | groundwork (`conf` enum support) |
| `parcels.go` | Export stream control: cancel the query before `rows.Close`, abort with `http.ErrAbortHandler`, trailers marking completeness, cut on shutdown | 30 | service |
| `parcels.go` | Per-request DB budget and bounded pool acquire mapped to 503/504 | 35 | service |

Dependencies beyond groundwork and the standard library:

- `github.com/jackc/pgx/v5` (pgxpool): the Postgres driver and pool. Needed for any Postgres access; pgxpool gives `MaxConns`, `Acquire` with a context (bounded wait for P6) and pool stats.
