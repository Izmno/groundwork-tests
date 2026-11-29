# Run 2026-11-29: thumbnailer

## Summary

- Scenario: thumbnailer
- groundwork: `v0.0.0-20261129063027-704c0c200a62`
- Go: go1.26.0
- Started: 2026-11-29T09:50:38Z

Results: 26 pass, 12 fail, 0 partial, 8 observed, 0 error, 0 skipped.

The Thumbnailer works as the spec asks on every scenario check: across SIGTERM and SIGKILL mid-job, poison messages, a 60s NATS pause, slow object storage, a 5000-image backlog and a 3 to 1 scale-down, no upload was lost, none failed, no thumbnail was partial, and every SIGTERM exit was 0 within the grace period (T1 to T7 all pass). groundwork was not the reason it worked. The guarantees come from about 190 lines of consumer pool the scenario had to write because `RunFunc` has a single stop signal (suspect confirmed), plus per-job panic recovery, because `app.Go` would turn one poison image into a process restart. The common checks reproduced all five canary bugs on both services (C5, C8, C9, C10, C13), and C13 had a direct cost here: every long-lived goroutine had to be detached from the start context, or a start timeout would have silently stopped the consumer. `conf` again did well, including absolute names and `_FILE` for shared secrets. The T checks ran two full times (T4 and T6 three times) with the same outcome; the first run's T4 and T6 failures were check-side mistakes, fixed before the final run.
## Check results

| Check | Target | Status | Observed |
| --- | --- | --- | --- |
| C1 Clean start and stop | thumb-worker | Pass | exit 0 after 973ms; start order [admin postgres minio nats thumb-pool debug-worker]; stop order [debug-worker thumb-pool nats minio postgres admin]; goroutin... |
| C1 Clean start and stop | upload-api | Pass | exit 0 after 295ms; start order [admin postgres minio nats api debug-worker]; stop order [debug-worker api nats minio postgres admin]; goroutines at exit 6 |
| C2 (a) required variable unset | thumb-worker | Pass | exited=true code=1 after 5ms; names variable=true; services started=false |
| C2 (b) every problem in one error | thumb-worker | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | thumb-worker | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | thumb-worker | Observed | kept running for 8s (accepted the empty value); services started=true |
| C2 (a) required variable unset | upload-api | Pass | exited=true code=1 after 4ms; names variable=true; services started=false |
| C2 (b) every problem in one error | upload-api | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | upload-api | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | upload-api | Observed | kept running for 8s (accepted the empty value); services started=true |
| C3 Secrets never leak | thumb-worker | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 3 secrets |
| C3 Secrets never leak | upload-api | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 3 secrets |
| C4 Config documentation is current | thumb-worker | Pass | both match |
| C4 Config documentation is current | upload-api | Pass | both match |
| C5 SIGTERM during startup | thumb-worker | Fail | exit 2 after 282ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C5 SIGTERM during startup | upload-api | Fail | exit 2 after 264ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C6 Double signal | thumb-worker | Pass | exit 1 181ms after the second signal; logged=true; load: 167 requests, statuses map[0:9 200:158], transport errors map[refused:7 reset:2], dropped 0, p50 1ms... |
| C6 Double signal | upload-api | Pass | exit 1 214ms after the second signal; logged=true; load: 169 requests, statuses map[0:11 404:158], transport errors map[eof:1 refused:9 reset:1], dropped 0, ... |
| C7 (a) handler panic | thumb-worker | Pass | response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | thumb-worker | Pass | exit 1 after 980ms (wait err none); stack in JSON=true; services stopped=[debug-worker thumb-pool nats minio postgres admin] |
| C7 (c) bare goroutine panic | thumb-worker | Observed | exit 2 after 199ms (wait err none); raw crash dump=true; services stopped=[] |
| C7 (a) handler panic | upload-api | Pass | response 0 (err Post "http://localhost:19090/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | upload-api | Pass | exit 1 after 223ms (wait err none); stack in JSON=true; services stopped=[debug-worker api nats minio postgres admin] |
| C7 (c) bare goroutine panic | upload-api | Observed | exit 2 after 189ms (wait err none); raw crash dump=true; services stopped=[] |
| C8 A worker that quietly exits | thumb-worker | Fail | after 5s: running=true, ready=true |
| C8 A worker that quietly exits | upload-api | Fail | after 5s: running=true, ready=true |
| C9 Failure during shutdown | thumb-worker | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C9 Failure during shutdown | upload-api | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C10 Start timeout leak | thumb-worker | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C10 Start timeout leak | upload-api | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C11 Shutdown budget vs grace period | thumb-worker | Fail | 4 slow services + 5s drain: exit 137 after 30.241s |
| C11 Shutdown budget vs grace period | upload-api | Fail | 4 slow services + 5s drain: exit 137 after 30.295s |
| C12 Drain delay on a failure | thumb-worker | Observed | exit 1 after 5.977s; drain delay applied=true |
| C12 Drain delay on a failure | upload-api | Observed | exit 1 after 5.224s; drain delay applied=true |
| C13 RunFunc survives a start timeout | thumb-worker | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| C13 RunFunc survives a start timeout | upload-api | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| T1 (a) SIGTERM mid-job, jobs fit the stop budget | thumb-worker | Pass | signal at 10 in flight; uploads 202:200; worker exit 0 after 5.385s (wait err <nil>); all terminal after 1m3s: rows=200 ready=200 failed=0 pending=0 processi... |
| T1 (b) SIGTERM mid-job, jobs exceed the stop budget | thumb-worker | Pass | signal at 6 in flight; uploads 202:60; worker exit 0 after 3.228s (wait err <nil>); all terminal after 20s: rows=60 ready=60 failed=0 pending=0 processing=0 ... |
| T1 two-phase shutdown | thumb-worker | Observed | a custom app.Service (internal/platform/pool.go): Stop closes an intake channel, waits for in-flight jobs until 2s before the Stop deadline, then cancels a s... |
| T2 SIGKILL mid-job | thumb-worker | Pass | signal at 10 in flight; uploads 202:200; worker exit 137 after 86ms (wait err <nil>); all terminal after 1m10s: rows=200 ready=200 failed=0 pending=0 process... |
| T3 Poison message | thumb-worker | Pass | uploads 202:7; terminal after 12s: rows=7 ready=5 failed=2 pending=0 processing=0 processed-more-than-once=0; DLQ messages 2; panic logged with stack and id=... |
| T3 per-job isolation | thumb-worker | Observed | jobs run on goroutines owned by the pool with their own recover (safeProcess, 10 lines); app.Go or a bare RunFunc would turn one poison image into a process ... |
| T4 Queue outage | upload-api + thumb-worker | Pass | uploads 202:210 503:290; answered during the pause (sent from +10s) 503:235; after recovery 202:49; terminal after 1m44s: rows=210 ready=210 failed=0 pending... |
| T5 Object storage slow | thumb-worker | Pass | with 5s latency for 15s: retried 8, deadline-exceeded log lines 8; after removing it, terminal after 2s: rows=8 ready=8 failed=0 pending=0 processing=0 proce... |
| T6 Backpressure | thumb-worker | Pass | uploads 202:5000 in 1m0s; max heap 106.1MB; max in flight 2; max ack pending 2 (concurrency 2); max queue_pending on /metrics 4954; redelivered 0; heap peak ... |
| T7 Worker scale-down during load | thumb-worker-2, thumb-worker-3 | Pass | uploads 202:300; worker-2 exit 0 after 2.757s, worker-3 exit 0 after 3.083s; finished in-flight on 2 of 2; interrupted 0; terminal after 2m34s: rows=300 read... |

### C1 Clean start and stop (thumb-worker)

- **Status:** Pass (took 973ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 973ms; start order [admin postgres minio nats thumb-pool debug-worker]; stop order [debug-worker thumb-pool nats minio postgres admin]; goroutines at exit 6

```text
{"time":"2026-11-29T09:53:15.7752225Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:53:15.775287623Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:53:15.785167189Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:53:15.785183974Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:53:15.787967481Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:53:15.7879863Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:53:15.793566395Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:53:15.79365791Z","level":"INFO","msg":"starting","service":"thumb-pool"}
{"time":"2026-11-29T09:53:15.795454465Z","level":"INFO","msg":"started","service":"thumb-pool"}
{"time":"2026-11-29T09:53:15.795468456Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:15.795475875Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:15.795718836Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:53:16.085552171Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:53:16.085586217Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:53:16.085604135Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:53:16.085624088Z","level":"INFO","msg":"stopping","service":"thumb-pool"}
{"time":"2026-11-29T09:53:16.085642325Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":0}
{"time":"2026-11-29T09:53:16.797068841Z","level":"INFO","msg":"in-flight jobs finished","service":"thumb-pool"}
{"time":"2026-11-29T09:53:16.797115825Z","level":"INFO","msg":"stopped","service":"thumb-pool"}
{"time":"2026-11-29T09:53:16.797143265Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:53:16.797510156Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:53:16.797597063Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:53:16.797626456Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:53:16.797670809Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:53:16.797690137Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:53:16.797843948Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:53:16.797848401Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:53:16.797910843Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:53:16.797913385Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:53:16.797919212Z","level":"INFO","msg":"exit","goroutines":6,"err":null}
```

### C1 Clean start and stop (upload-api)

- **Status:** Pass (took 295ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 295ms; start order [admin postgres minio nats api debug-worker]; stop order [debug-worker api nats minio postgres admin]; goroutines at exit 6

```text
{"time":"2026-11-29T09:50:41.647250587Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:50:41.647411272Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:50:41.647480174Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:50:41.663459035Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:50:41.663501713Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:50:41.669332355Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:50:41.669356699Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:50:41.675333476Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:50:41.675352879Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:50:41.67539787Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:50:41.675401755Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:50:41.675405569Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:50:41.675561795Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:50:41.952631527Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:50:41.952754114Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:50:41.95280011Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:50:41.952817509Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:50:41.952891003Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:50:41.952894537Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:50:41.953298212Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:50:41.953430672Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:50:41.953647055Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:50:41.953700915Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:50:41.953704866Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:50:41.953936697Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:50:41.954001189Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:50:41.954099237Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:50:41.954102182Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:50:41.954105941Z","level":"INFO","msg":"exit","goroutines":6,"err":null}
```

### C2 (a) required variable unset (thumb-worker)

- **Status:** Pass (took 5ms)
- **Expected:** non-zero exit before any service starts; the message names NATS_URL
- **Observed:** exited=true code=1 after 5ms; names variable=true; services started=false

```text
2026/11/29 09:53:17 ERROR exiting err="conf: 1 problem\n  - NATS_URL (Deps.NATSURL): required variable is not set"
```

### C2 (b) every problem in one error (thumb-worker)

- **Status:** Pass (took 4ms)
- **Expected:** one error that lists all of [NATS_URL THUMB_JOB_TIMEOUT THUMB_CONCURRENCY]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:53:17 ERROR exiting err="conf: 3 problems\n  - THUMB_CONCURRENCY (Concurrency): cannot parse \"many\" as int: strconv.ParseInt: parsing \"many\": invalid syntax\n  - THUMB_JOB_TIMEOUT (JobTimeout): cannot parse \"forever\" as time.Duration: time: invalid duration \"forever\"\n  - NATS_URL (Deps.NATSURL): required variable is not set"
```

### C2 (c) typo under the prefix (thumb-worker)

- **Status:** Pass (took 3ms)
- **Expected:** Strict mode rejects THUMB_CONCURENCY with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:53:17 ERROR exiting err="conf: 1 problem\n  - THUMB_CONCURENCY: unknown variable; did you mean THUMB_CONCURRENCY?"
```

### C2 (d) required variable empty (thumb-worker)

- **Status:** Observed (took 8.001s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** kept running for 8s (accepted the empty value); services started=true

```text
{"time":"2026-11-29T09:53:17.186493619Z","level":"INFO","msg":"worker configured","concurrency":4,"job_timeout":"30s","stop_timeout":"25s","extra_work":"0s"}
{"time":"2026-11-29T09:53:17.186542174Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:53:17.186699704Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:53:17.186726166Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:53:17.187373454Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":1,"err":"failed to connect to `user=thumbs database=thumbs`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:53:17.438013025Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":2,"err":"failed to connect to `user=thumbs database=thumbs`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:53:17.939041962Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":3,"err":"failed to connect to `user=thumbs database=thumbs`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:53:18.939374002Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":4,"err":"failed to connect to `user=thumbs database=thumbs`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:53:20.940611745Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":5,"err":"failed to connect to `user=thumbs database=thumbs`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:53:24.944119259Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":6,"err":"failed to connect to `user=thumbs database=thumbs`: 127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
```

### C2 (a) required variable unset (upload-api)

- **Status:** Pass (took 4ms)
- **Expected:** non-zero exit before any service starts; the message names DATABASE_URL
- **Observed:** exited=true code=1 after 4ms; names variable=true; services started=false

```text
2026/11/29 09:50:42 ERROR exiting err="conf: 1 problem\n  - DATABASE_URL (Deps.DatabaseURL): required variable is not set"
```

### C2 (b) every problem in one error (upload-api)

- **Status:** Pass (took 3ms)
- **Expected:** one error that lists all of [DATABASE_URL UPLOAD_STOP_TIMEOUT UPLOAD_MAX_UPLOAD_BYTES]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:50:42 ERROR exiting err="conf: 3 problems\n  - UPLOAD_MAX_UPLOAD_BYTES (MaxUploadBytes): cannot parse \"lots\" as int64: strconv.ParseInt: parsing \"lots\": invalid syntax\n  - UPLOAD_STOP_TIMEOUT (Lifecycle.StopTimeout): cannot parse \"soon\" as time.Duration: time: invalid duration \"soon\"\n  - DATABASE_URL (Deps.DatabaseURL): required variable is not set"
```

### C2 (c) typo under the prefix (upload-api)

- **Status:** Pass (took 4ms)
- **Expected:** Strict mode rejects UPLOAD_HTTP_ADRR with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:50:42 ERROR exiting err="conf: 1 problem\n  - UPLOAD_HTTP_ADRR: unknown variable; did you mean UPLOAD_HTTP_ADDR?"
```

### C2 (d) required variable empty (upload-api)

- **Status:** Observed (took 8.001s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** kept running for 8s (accepted the empty value); services started=true

```text
{"time":"2026-11-29T09:50:42.337348285Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:50:42.337530031Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:50:42.337559574Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:50:42.338074416Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":1,"err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:50:42.58862574Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":2,"err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:50:43.0895963Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":3,"err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:50:44.089886107Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":4,"err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:50:46.091191203Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":5,"err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
{"time":"2026-11-29T09:50:50.094568133Z","level":"WARN","msg":"dependency not ready, retrying","dependency":"postgres","attempt":6,"err":"failed to connect to `user=root database=`: /var/run/postgresql/.s.PGSQL.5432 (/var/run/postgresql): dial error: dial unix /var/run/postgresql/.s.PGSQL.5432: connect: no such file or directory"}
```

### C3 Secrets never leak (thumb-worker)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 3 secrets

### C3 Secrets never leak (upload-api)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 3 secrets

### C4 Config documentation is current (thumb-worker)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C4 Config documentation is current (upload-api)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C5 SIGTERM during startup (thumb-worker)

- **Status:** Fail (took 282ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 282ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:53:31.606752152Z","level":"INFO","msg":"worker configured","concurrency":4,"job_timeout":"30s","stop_timeout":"25s","extra_work":"2s"}
{"time":"2026-11-29T09:53:31.606808915Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:53:31.606962899Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:53:31.607010826Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:53:31.616728762Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:53:31.616778041Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:53:31.620389012Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:53:31.620408101Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:53:31.628621872Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:53:31.628646453Z","level":"INFO","msg":"starting","service":"thumb-pool"}
{"time":"2026-11-29T09:53:31.631616778Z","level":"INFO","msg":"started","service":"thumb-pool"}
{"time":"2026-11-29T09:53:31.631637779Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:31.631645889Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:31.631647794Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C5 SIGTERM during startup (upload-api)

- **Status:** Fail (took 264ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 264ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:50:53.38306798Z","level":"INFO","msg":"starting","service":"admin"}
{"time":"2026-11-29T09:50:53.38321252Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:50:53.383238621Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:50:53.391456672Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:50:53.391473926Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:50:53.394410418Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:50:53.394430435Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:50:53.401915401Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:50:53.401965597Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:50:53.402018534Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:50:53.402097138Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:50:53.402145723Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:50:53.402196225Z","level":"INFO","msg":"starting","service":"debug-start-delay"}
```

### C6 Double signal (thumb-worker)

- **Status:** Pass (took 181ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 181ms after the second signal; logged=true; load: 167 requests, statuses map[0:9 200:158], transport errors map[refused:7 reset:2], dropped 0, p50 1ms p95 1ms p99 2ms

```text
{"time":"2026-11-29T09:53:41.148828858Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:53:41.148958282Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:53:41.160346012Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:53:41.160419302Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:53:41.163542096Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:53:41.163559524Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:53:41.171821466Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:53:41.171843487Z","level":"INFO","msg":"starting","service":"thumb-pool"}
{"time":"2026-11-29T09:53:41.17375863Z","level":"INFO","msg":"started","service":"thumb-pool"}
{"time":"2026-11-29T09:53:41.173772182Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:41.173781246Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:41.173989649Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:53:43.43964099Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:53:43.43966313Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:53:44.527619665Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C6 Double signal (upload-api)

- **Status:** Pass (took 214ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 214ms after the second signal; logged=true; load: 169 requests, statuses map[0:11 404:158], transport errors map[eof:1 refused:9 reset:1], dropped 0, p50 1ms p95 1ms p99 1ms

```text
{"time":"2026-11-29T09:51:01.243563428Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:51:01.243577735Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:51:01.250936403Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:51:01.250959426Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:51:01.253799459Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:51:01.253815847Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:51:01.258247626Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:51:01.258278374Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:51:01.258433626Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:51:01.258450116Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:51:01.258500189Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:51:01.258775508Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:51:03.533725986Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:51:03.533752959Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:51:04.625284487Z","level":"ERROR","msg":"second signal, forcing exit","signal":"terminated"}
```

### C7 (a) handler panic (thumb-worker)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T09:53:46.93565376Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:53:46.942541793Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:53:46.942560267Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:53:46.945310003Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:53:46.945325942Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:53:46.952329304Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:53:46.952356316Z","level":"INFO","msg":"starting","service":"thumb-pool"}
{"time":"2026-11-29T09:53:46.954341604Z","level":"INFO","msg":"started","service":"thumb-pool"}
{"time":"2026-11-29T09:53:46.954357242Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:46.954435735Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:46.954582411Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:53:47.143673526Z","level":"ERROR","msg":"http: panic serving 172.18.0.1:36314: debug: injected handler panic\ngoroutine 47 [running]:\nnet/http.(*conn).serve.func1()\n\tnet/http/server.go:1907 +0xbd\npanic({0xa3df40?, 0xba3ee0?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4e6de9?, 0x7fe036c6e800?}, 0x2000000000000?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x33da0936a900?, {0xbae600?, 0x33da097361e0?}, 0x33da093cbb08?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x33da0936a840?, {0xbae600, 0x33da097361e0}, 0x33da096d7a40)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x482119?, {0xbae600, 0x33da097361e0}, 0x33da096d7a40)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.serverHandler.ServeHTTP({0x33da096887c0?}, {0xbae600?, 0x33da097361e0?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x33da096d46c0, {0xbafc40, 0x33da0941a120})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 8\n\tnet/http/server.go:3464 +0x485"}
```

### C7 (b) app.Go panic (thumb-worker)

- **Status:** Pass (took 980ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 980ms (wait err none); stack in JSON=true; services stopped=[debug-worker thumb-pool nats minio postgres admin]

```text
{"time":"2026-11-29T09:53:50.451088708Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":0}
{"time":"2026-11-29T09:53:51.262358304Z","level":"INFO","msg":"in-flight jobs finished","service":"thumb-pool"}
{"time":"2026-11-29T09:53:51.262387418Z","level":"INFO","msg":"stopped","service":"thumb-pool"}
{"time":"2026-11-29T09:53:51.262393202Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:53:51.262871799Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:53:51.262897986Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:53:51.262910124Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:53:51.262912484Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:53:51.263034696Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:53:51.262955594Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:53:51.263096207Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:53:51.264279711Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:53:51.264299629Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:53:51.26430564Z","level":"INFO","msg":"exit","goroutines":6,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:53:51.264348504Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (thumb-worker)

- **Status:** Observed (took 199ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 199ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:53:54.297375662Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:54.297387436Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:54.297665197Z","level":"INFO","msg":"running","services":6}
panic: debug: injected bare goroutine panic

goroutine 46 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 44
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C7 (a) handler panic (upload-api)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19090/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T09:51:06.282702084Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:51:06.289372658Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:51:06.289388867Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:51:06.29199868Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:51:06.292014266Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:51:06.297990605Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:51:06.298004069Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:51:06.298036338Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:51:06.298041005Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:51:06.298043946Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:51:06.298230009Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:51:06.489863037Z","level":"ERROR","msg":"http: panic serving 172.18.0.1:60070: debug: injected handler panic\ngoroutine 31 [running]:\nnet/http.(*conn).serve.func1()\n\tnet/http/server.go:1907 +0xbd\npanic({0x9e8480?, 0xb42320?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4d3c89?, 0x7f2e2636f000?}, 0x2000000000000?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0x3849ae9d2600?, {0xb4c630?, 0x3849aed2c0f0?}, 0x3849aeb82b08?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0x3849ae9d2540?, {0xb4c630, 0x3849aed2c0f0}, 0x3849aed22140)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x481639?, {0xb4c630, 0x3849aed2c0f0}, 0x3849aed22140)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.serverHandler.ServeHTTP({0x3849aed1c1c0?}, {0xb4c630?, 0x3849aed2c0f0?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0x3849ae9f0cf0, {0xb4dbb0, 0x3849aeb02120})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 20\n\tnet/http/server.go:3464 +0x485"}
```

### C7 (b) app.Go panic (upload-api)

- **Status:** Pass (took 223ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 223ms (wait err none); stack in JSON=true; services stopped=[debug-worker api nats minio postgres admin]

```text
{"time":"2026-11-29T09:51:09.571489783Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:51:09.571491828Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:51:09.571527331Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:51:09.571529854Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:51:09.571935761Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:51:09.571946366Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:51:09.571952671Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:51:09.571955029Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:51:09.571978797Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:51:09.571980588Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:51:09.571994239Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:51:09.572021738Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:51:09.572024766Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:51:09.572028397Z","level":"INFO","msg":"exit","goroutines":5,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:51:09.572034423Z","level":"ERROR","msg":"exiting","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (upload-api)

- **Status:** Observed (took 189ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 189ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:51:12.049003893Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:51:12.049049686Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:51:12.049289178Z","level":"INFO","msg":"running","services":6}
panic: debug: injected bare goroutine panic

goroutine 58 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 56
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C8 A worker that quietly exits (thumb-worker)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:53:57.483684863Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:53:57.483702117Z","level":"INFO","msg":"starting","service":"thumb-pool"}
{"time":"2026-11-29T09:53:57.485681975Z","level":"INFO","msg":"started","service":"thumb-pool"}
{"time":"2026-11-29T09:53:57.485699362Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:57.485708458Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:57.486080045Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:53:57.674660227Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T09:53:57.674694111Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C8 A worker that quietly exits (upload-api)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:51:13.884138556Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:51:13.884158024Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:51:13.884209187Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:51:13.884212015Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:51:13.884219504Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:51:13.884490507Z","level":"INFO","msg":"running","services":6}
{"time":"2026-11-29T09:51:14.074166778Z","level":"INFO","msg":"debug-worker returning nil on request"}
{"time":"2026-11-29T09:51:14.074211103Z","level":"WARN","msg":"service returned before shutdown","service":"debug-worker"}
```

### C9 Failure during shutdown (thumb-worker)

- **Status:** Fail (took 4.408s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:54:19.322590173Z","level":"INFO","msg":"stopping","service":"thumb-pool"}
{"time":"2026-11-29T09:54:19.322599813Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":0}
{"time":"2026-11-29T09:54:20.062157431Z","level":"INFO","msg":"in-flight jobs finished","service":"thumb-pool"}
{"time":"2026-11-29T09:54:20.062195433Z","level":"INFO","msg":"stopped","service":"thumb-pool"}
{"time":"2026-11-29T09:54:20.062199804Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:54:20.062569451Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:54:20.062740395Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:54:20.062757838Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:54:20.062769986Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:54:20.062772803Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:54:20.062835661Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:54:20.062845324Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:54:20.062953901Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:54:20.062958581Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:54:20.062962967Z","level":"INFO","msg":"exit","goroutines":6,"err":null}
```

### C9 Failure during shutdown (upload-api)

- **Status:** Fail (took 3.685s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:51:30.249237873Z","level":"INFO","msg":"stopping","service":"debug-worker"}
{"time":"2026-11-29T09:51:30.249316072Z","level":"INFO","msg":"stopped","service":"debug-worker"}
{"time":"2026-11-29T09:51:30.24932144Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:51:30.249422086Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:51:30.249437959Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:51:30.249925395Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:51:30.249933954Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:51:30.249938394Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:51:30.249940692Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:51:30.250431123Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:51:30.250552817Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:51:30.250753687Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:51:30.250769293Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:51:30.250397443Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:51:30.250774548Z","level":"INFO","msg":"exit","goroutines":8,"err":null}
```

### C10 Start timeout leak (thumb-worker)

- **Status:** Fail (took 10.184s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:54:24.098334127Z","level":"INFO","msg":"in-flight jobs finished","service":"thumb-pool"}
{"time":"2026-11-29T09:54:24.098350555Z","level":"INFO","msg":"stopped","service":"thumb-pool"}
{"time":"2026-11-29T09:54:24.098353916Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:54:24.098695254Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:54:24.098702601Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:54:24.098707046Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:54:24.098709226Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:54:24.098740001Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:54:24.099129035Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:54:24.098922692Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:54:24.099230704Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:54:24.099243826Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:54:24.099247705Z","level":"INFO","msg":"exit","goroutines":5,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:54:27.096761462Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T09:54:32.103786124Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C10 Start timeout leak (upload-api)

- **Status:** Fail (took 10.259s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:51:34.800152242Z","level":"INFO","msg":"stopping","service":"api"}
{"time":"2026-11-29T09:51:34.800403445Z","level":"INFO","msg":"stopped","service":"api"}
{"time":"2026-11-29T09:51:34.800614588Z","level":"INFO","msg":"stopping","service":"nats"}
{"time":"2026-11-29T09:51:34.801055938Z","level":"INFO","msg":"stopped","service":"nats"}
{"time":"2026-11-29T09:51:34.801272374Z","level":"INFO","msg":"stopping","service":"minio"}
{"time":"2026-11-29T09:51:34.801342315Z","level":"INFO","msg":"stopped","service":"minio"}
{"time":"2026-11-29T09:51:34.801360952Z","level":"INFO","msg":"stopping","service":"postgres"}
{"time":"2026-11-29T09:51:34.801073511Z","level":"WARN","msg":"nats disconnected","err":null}
{"time":"2026-11-29T09:51:34.801652606Z","level":"INFO","msg":"stopped","service":"postgres"}
{"time":"2026-11-29T09:51:34.801714344Z","level":"INFO","msg":"stopping","service":"admin"}
{"time":"2026-11-29T09:51:34.80191634Z","level":"INFO","msg":"stopped","service":"admin"}
{"time":"2026-11-29T09:51:34.801975209Z","level":"INFO","msg":"stopped"}
{"time":"2026-11-29T09:51:34.801980122Z","level":"INFO","msg":"exit","goroutines":5,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:51:37.801409783Z","level":"INFO","msg":"debug-late-start opened listener","addr":":9099"}
{"time":"2026-11-29T09:51:42.80303413Z","level":"ERROR","msg":"exiting","err":"start debug-late-start: context deadline exceeded"}
```

### C11 Shutdown budget vs grace period (thumb-worker)

- **Status:** Fail (took 30.241s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.241s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:55:04.003178657Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:55:04.003180309Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:55:04.003181487Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:55:04.003182556Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:55:04.003183417Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:55:04.00318432Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:55:04.003187816Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:55:04.003188984Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:55:04.003189908Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:55:04.003315279Z","level":"INFO","msg":"running","services":10}
{"time":"2026-11-29T09:55:04.286964149Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:55:04.287007424Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:55:09.287333121Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:55:34.288336015Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:55:34.288363516Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C11 Shutdown budget vs grace period (upload-api)

- **Status:** Fail (took 30.295s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.295s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:52:14.650285706Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:52:14.650295935Z","level":"INFO","msg":"starting","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:52:14.650297949Z","level":"INFO","msg":"started","service":"debug-slow-stop-1"}
{"time":"2026-11-29T09:52:14.650323318Z","level":"INFO","msg":"starting","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:52:14.650392756Z","level":"INFO","msg":"started","service":"debug-slow-stop-2"}
{"time":"2026-11-29T09:52:14.650396398Z","level":"INFO","msg":"starting","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:52:14.650397854Z","level":"INFO","msg":"started","service":"debug-slow-stop-3"}
{"time":"2026-11-29T09:52:14.650398762Z","level":"INFO","msg":"starting","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:52:14.650399612Z","level":"INFO","msg":"started","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:52:14.650636598Z","level":"INFO","msg":"running","services":10}
{"time":"2026-11-29T09:52:14.947071054Z","level":"INFO","msg":"shutdown requested","signal":"terminated"}
{"time":"2026-11-29T09:52:14.947095134Z","level":"INFO","msg":"draining","delay":"5s"}
{"time":"2026-11-29T09:52:19.947544719Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:52:34.94768809Z","level":"ERROR","msg":"stop failed","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:52:34.947724552Z","level":"INFO","msg":"stopping","service":"debug-slow-stop-3"}
```

### C12 Drain delay on a failure (thumb-worker)

- **Status:** Observed (took 5.977s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.977s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
```

### C12 Drain delay on a failure (upload-api)

- **Status:** Observed (took 5.224s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.224s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
```

### C13 RunFunc survives a start timeout (thumb-worker)

- **Status:** Fail (took 10.116s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:55:50.056050072Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:55:50.056172044Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:55:50.063407901Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:55:50.063496494Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:55:50.066184192Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:55:50.066240018Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:55:50.072442531Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:55:50.072496002Z","level":"INFO","msg":"starting","service":"thumb-pool"}
{"time":"2026-11-29T09:55:50.074472041Z","level":"INFO","msg":"started","service":"thumb-pool"}
{"time":"2026-11-29T09:55:50.074558971Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:55:50.074619838Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:55:50.075120643Z","level":"INFO","msg":"running","services":6}
```

### C13 RunFunc survives a start timeout (upload-api)

- **Status:** Fail (took 10.095s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:53:00.258827488Z","level":"INFO","msg":"started","service":"admin"}
{"time":"2026-11-29T09:53:00.258943092Z","level":"INFO","msg":"starting","service":"postgres"}
{"time":"2026-11-29T09:53:00.265877778Z","level":"INFO","msg":"started","service":"postgres"}
{"time":"2026-11-29T09:53:00.265897457Z","level":"INFO","msg":"starting","service":"minio"}
{"time":"2026-11-29T09:53:00.268842045Z","level":"INFO","msg":"started","service":"minio"}
{"time":"2026-11-29T09:53:00.268860321Z","level":"INFO","msg":"starting","service":"nats"}
{"time":"2026-11-29T09:53:00.275901081Z","level":"INFO","msg":"started","service":"nats"}
{"time":"2026-11-29T09:53:00.2759543Z","level":"INFO","msg":"starting","service":"api"}
{"time":"2026-11-29T09:53:00.27605344Z","level":"INFO","msg":"started","service":"api"}
{"time":"2026-11-29T09:53:00.27611716Z","level":"INFO","msg":"starting","service":"debug-worker"}
{"time":"2026-11-29T09:53:00.276172493Z","level":"INFO","msg":"started","service":"debug-worker"}
{"time":"2026-11-29T09:53:00.276455407Z","level":"INFO","msg":"running","services":6}
```

### T1 (a) SIGTERM mid-job, jobs fit the stop budget (thumb-worker)

- **Status:** Pass (took 1m9.967s)
- **Expected:** worker stops fetching at once, finishes its 10 in-flight jobs and acks them, exits 0; every upload ends ready exactly once, failed = 0
- **Observed:** signal at 10 in flight; uploads 202:200; worker exit 0 after 5.385s (wait err <nil>); all terminal after 1m3s: rows=200 ready=200 failed=0 pending=0 processing=0 processed-more-than-once=0; DLQ 0; rows delivered more than once 0; thumbnails checked 600, bad 0; worker log: jobs done 10, interrupted+nacked 0, finished-in-flight=true, canceled-in-flight=false

```text
{"time":"2026-11-29T09:56:06.620416196Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":10}
```

### T1 (b) SIGTERM mid-job, jobs exceed the stop budget (thumb-worker)

- **Status:** Pass (took 24.536s)
- **Expected:** jobs that cannot finish within THUMB_STOP_TIMEOUT=5s are nacked so another replica takes them; exit 0 within the grace period; every upload ends ready, failed = 0
- **Observed:** signal at 6 in flight; uploads 202:60; worker exit 0 after 3.228s (wait err <nil>); all terminal after 20s: rows=60 ready=60 failed=0 pending=0 processing=0 processed-more-than-once=0; DLQ 0; rows delivered more than once 6; thumbnails checked 180, bad 0; worker log: jobs done 0, interrupted+nacked 6, finished-in-flight=false, canceled-in-flight=true

```text
{"time":"2026-11-29T09:57:21.746141308Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":6}
{"time":"2026-11-29T09:57:24.747388355Z","level":"WARN","msg":"stop budget nearly spent, canceling in-flight jobs","service":"thumb-pool","in_flight":6}
```

### T1 two-phase shutdown (thumb-worker)

- **Status:** Observed (took 0s)
- **Expected:** record how the scenario got "stop intake, finish in-flight, then hard deadline"
- **Observed:** a custom app.Service (internal/platform/pool.go): Stop closes an intake channel, waits for in-flight jobs until 2s before the Stop deadline, then cancels a separate job context so jobs nack; RunFunc could not express this
- **Suspect:** RunFunc cancels its context on Stop, the only shutdown signal, so a consumer that wants "stop fetching, finish in-flight" needs a second signal **Confirmed**

### T2 SIGKILL mid-job (thumb-worker)

- **Status:** Pass (took 1m11.564s)
- **Expected:** unacked jobs are redelivered after AckWait (30s); every upload ends ready, failed = 0, no partial thumbnails
- **Observed:** signal at 10 in flight; uploads 202:200; worker exit 137 after 86ms (wait err <nil>); all terminal after 1m10s: rows=200 ready=200 failed=0 pending=0 processing=0 processed-more-than-once=0; DLQ 0; rows delivered more than once 10; thumbnails checked 600, bad 0; worker log: jobs done 0, interrupted+nacked 0, finished-in-flight=false, canceled-in-flight=false
- **Suspect:** the RunFunc goroutine keeps running after its Stop times out and app.Main exits right away, so a job still running is killed mid-write (partial objects) **Inconclusive**

```text

```

### T3 Poison message (thumb-worker)

- **Status:** Pass (took 12.746s)
- **Expected:** the panic is recovered per job and logged with stack and image ID; the job is nacked, dead-lettered after 5 attempts and the row is failed with a reason; the worker never restarts
- **Observed:** uploads 202:7; terminal after 12s: rows=7 ready=5 failed=2 pending=0 processing=0 processed-more-than-once=0; DLQ messages 2; panic logged with stack and id=true; worker running=true, same container=true, lifecycle stops=0

```text
99e5971de80ac2abbbb8f689 attempts=5 reason=decode: unexpected EOF
613c401b24fe071b9137b415 attempts=5 reason=panic: runtime error: index out of range [27] with length 0
{"time":"2026-11-29T09:59:08.05011084Z","level":"ERROR","msg":"job panicked","id":"613c401b24fe071b9137b415","attempt":1,"panic":"runtime error: index out of range [27] with length 0","stack":"goroutine 16 [running]:\nruntime/debug.Stack()\n\truntime/debug/stack.go:26 +0x5e\nmain.(*worker).safeProcess.func1()\n\tgithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/cmd/thumb-worker/main.go:213 +0xb7\npanic({0xb0bfa0?, 0x3a85c89d6c48?})\n\truntime/panic.go:860 +0x13a\nmain.(*worker).decode(0x3a85c8ace588?, {0x3a85c8a2ba00, 0x1b, 0x200})\n\tgithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/cmd/thumb-worker/main.go:283 +0xce\nmain.(*worker).process(0x3a85c8ad6000, {0xbafcb0, 0x3a85c8acb960}, {0x3a85c88dca50, 0x18}, 0x1)\n\tgithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/cmd/thumb-worker/main.go:247 +0x785\nmain.(*worker).safeProcess(0xbb7e18?, {0xbafcb0?, 0x3a85c8acb960?}, {0x3a85c88dca50?, 0xb5865a?}, 0xb?)\n\tgithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/cmd/thumb-worker/main.go:217 +0x7f\nmain.(*worker).handle(0x3a85c8ad6000, {0xbafc78, 0x3a85c89a6230}, {0xbb7e18, 0x3a85c8af0500})\n\tgithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/cmd/thumb-worker/main.go:154 +0x25b\ngithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/internal/platform.(*Pool).loop.func1()\n\tgithub.com/Izmno/groundwork-tests/scenarios/thumbnailer/internal/platform/pool.go:148 +0x63\ncreated by github.com/Izmno/groundwork-tests/scenarios/thumbnailer/internal/platform.(*Po
```

### T3 per-job isolation (thumb-worker)

- **Status:** Observed (took 0s)
- **Expected:** record what per-job isolation the scenario had to build
- **Observed:** jobs run on goroutines owned by the pool with their own recover (safeProcess, 10 lines); app.Go or a bare RunFunc would turn one poison image into a process shutdown (C7 b: app.Go panic exits 1)

### T4 Queue outage (upload-api + thumb-worker)

- **Status:** Pass (took 3m24.027s)
- **Expected:** 503 for uploads during the pause, never 202 for an unpublished job; readiness reflects the outage; workers reconnect without a restart; nothing lost after unpause
- **Observed:** uploads 202:210 503:290; answered during the pause (sent from +10s) 503:235; after recovery 202:49; terminal after 1m44s: rows=210 ready=210 failed=0 pending=0 processing=0 processed-more-than-once=0 (accepted 210); readiness down/up: upload-api true/true, worker true/true; worker same container=true running=true; jobs skipped (row gone) 271

```text
202 answered during the pause:
readyz probes time out after 250ms (the probe interval); a timeout counts as not ready
upload-api
readyz +    0s  200 
readyz + 15.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   20s  503 
readyz +20.75s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +22.25s  503 
readyz +23.25s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +24.75s  503 
readyz +25.75s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 27.5s  503 
readyz +28.25s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   30s  503 
readyz +30.75s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 32.5s  503 
readyz + 33.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   35s  503 
readyz +   36s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 37.5s  503 
readyz + 38.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +40.25s  503 
readyz +   41s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +42.75s  503 
readyz + 43.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +45.25s  503 
readyz +   46s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +47.75s  503 
readyz + 48.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +50.25s  503 
readyz +51.25s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +52.75s  503 
readyz +53.75s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 55.5s  503 
readyz +56.25s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   58s  503 
readyz +   59s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m0.5s  503 
readyz +1m1.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +  1m3s  503 
readyz +  1m4s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m5.5s  503 
readyz +1m6.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m8.25s  503 
readyz +  1m9s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m10.75s  503 
readyz +1m11.5s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m13.25s  503 
readyz +1m14.25s  0 Get "http://localhost:19090/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m15.25s  200 
thumb-worker
readyz +    0s  200 
readyz + 15.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   20s  503 
readyz +20.75s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 22.5s  503 
readyz +23.25s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   25s  503 
readyz +   26s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 27.5s  503 
readyz + 28.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +30.25s  503 
readyz +   31s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +32.75s  503 
readyz + 33.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +35.25s  503 
readyz +   36s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +37.75s  503 
readyz + 38.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +40.25s  503 
readyz +41.25s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +42.75s  503 
readyz +43.75s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 45.5s  503 
readyz +46.25s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   48s  503 
readyz +48.75s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 50.5s  503 
readyz + 51.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +   53s  503 
readyz +   54s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 55.5s  503 
readyz + 56.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +58.25s  503 
readyz +   59s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m0.75s  503 
readyz +1m1.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m3.25s  503 
readyz +1m4.25s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m5.75s  503 
readyz +1m6.75s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m8.5s  503 
readyz +1m9.25s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz + 1m11s  503 
readyz + 1m12s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m13.5s  503 
readyz +1m14.5s  0 Get "http://localhost:19091/readyz": context deadline exceeded (Client.Timeout exceeded while awaiting headers)
readyz +1m15.25s  200 
```

### T5 Object storage slow (thumb-worker)

- **Status:** Pass (took 26.711s)
- **Expected:** job timeouts fire, jobs are nacked and retried, no goroutines leak, the worker stays responsive to SIGTERM
- **Observed:** with 5s latency for 15s: retried 8, deadline-exceeded log lines 8; after removing it, terminal after 2s: rows=8 ready=8 failed=0 pending=0 processing=0 processed-more-than-once=0; goroutines baseline 16, during 33, after 22; SIGTERM under latency: exit 0 after 4.136s (wait err <nil>)

```text
{"time":"2026-11-29T10:02:59.893033136Z","level":"WARN","msg":"job failed, nacked for retry","id":"3eab67be346ce129100777e7","attempt":1,"err":"put thumbs/3eab67be346ce129100777e7/128.webp: Put \"http://toxiproxy:19001/thumbnailer/thumbs/3eab67be346ce129100777e7/128.webp\": context deadline exceeded"}
{"time":"2026-11-29T10:02:59.895385974Z","level":"WARN","msg":"job failed, nacked for retry","id":"573f05908c2cd3e93e7ee3ae","attempt":1,"err":"put thumbs/573f05908c2cd3e93e7ee3ae/128.webp: Put \"http://toxiproxy:19001/thumbnailer/thumbs/573f05908c2cd3e93e7ee3ae/128.webp\": context deadline exceeded"}
```

### T6 Backpressure (thumb-worker)

- **Status:** Pass (took 1m29.518s)
- **Expected:** worker memory stays bounded: the heap does not grow with the backlog (no prefetch of thousands of jobs); queue depth grows and is visible on /metrics; nothing times out in the queue because of prefetch
- **Observed:** uploads 202:5000 in 1m0s; max heap 106.1MB; max in flight 2; max ack pending 2 (concurrency 2); max queue_pending on /metrics 4954; redelivered 0; heap peak with backlog <1000: 90.0MB, with backlog >3000: 106.0MB

```text
+0s    heap=  3.5MB in_flight=0 queue_pending=0 ack_pending=0 goroutines=16
+5s    heap= 90.0MB in_flight=2 queue_pending=416 ack_pending=2 goroutines=21
+10s   heap= 29.3MB in_flight=2 queue_pending=832 ack_pending=2 goroutines=21
+15s   heap=100.7MB in_flight=2 queue_pending=1248 ack_pending=2 goroutines=21
+20s   heap=100.2MB in_flight=2 queue_pending=1664 ack_pending=2 goroutines=21
+25s   heap=106.1MB in_flight=2 queue_pending=2080 ack_pending=2 goroutines=21
+30s   heap=100.1MB in_flight=2 queue_pending=2496 ack_pending=2 goroutines=21
+35s   heap=105.7MB in_flight=2 queue_pending=2912 ack_pending=2 goroutines=21
+40s   heap=105.5MB in_flight=2 queue_pending=3328 ack_pending=2 goroutines=21
+45s   heap=105.7MB in_flight=2 queue_pending=3744 ack_pending=2 goroutines=21
+50s   heap=106.0MB in_flight=2 queue_pending=4160 ack_pending=2 goroutines=21
+55s   heap=  6.9MB in_flight=2 queue_pending=4576 ack_pending=2 goroutines=21
+1m0s  heap= 95.6MB in_flight=2 queue_pending=4954 ack_pending=2 goroutines=21
+1m5s  heap=100.5MB in_flight=2 queue_pending=4950 ack_pending=2 goroutines=21
+1m10s heap=100.4MB in_flight=2 queue_pending=4946 ack_pending=2 goroutines=21
+1m15s heap=100.3MB in_flight=2 queue_pending=4942 ack_pending=2 goroutines=21
+1m20s heap= 95.6MB in_flight=2 queue_pending=4940 ack_pending=2 goroutines=21
+1m25s heap= 19.7MB in_flight=2 queue_pending=4936 ack_pending=2 goroutines=21
```

### T7 Worker scale-down during load (thumb-worker-2, thumb-worker-3)

- **Status:** Pass (took 3m5.504s)
- **Expected:** same guarantees as T1 on each removed replica
- **Observed:** uploads 202:300; worker-2 exit 0 after 2.757s, worker-3 exit 0 after 3.083s; finished in-flight on 2 of 2; interrupted 0; terminal after 2m34s: rows=300 ready=300 failed=0 pending=0 processing=0 processed-more-than-once=0; thumbnails checked 900, bad 0

```text
{"time":"2026-11-29T10:05:15.618614096Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":4}
{"time":"2026-11-29T10:05:15.623736139Z","level":"INFO","msg":"intake stopped","service":"thumb-pool","in_flight":4}
```

## Suspects

- **C5 (thumb-worker):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C5 (upload-api):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C8 (thumb-worker):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C8 (upload-api):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C9 (thumb-worker):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C9 (upload-api):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C10 (thumb-worker):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C10 (upload-api):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C11 (thumb-worker):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C11 (upload-api):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C13 (thumb-worker):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **C13 (upload-api):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **T1 (thumb-worker):** RunFunc cancels its context on Stop, the only shutdown signal, so a consumer that wants "stop fetching, finish in-flight" needs a second signal **Confirmed**
- **T2 (thumb-worker):** the RunFunc goroutine keeps running after its Stop times out and app.Main exits right away, so a job still running is killed mid-write (partial objects) **Inconclusive**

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

## Extra-code ledger

Non-business code in the two services. The fault-injection contract (`harness/faults`) is test scaffolding and not counted. Line counts include comments.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `internal/platform/platform.go` `Setup` | JSON logger from `LOG_LEVEL`, set as default, plus applying config-driven `WithStartTimeout`/`WithStopTimeout`/`WithDrainDelay`/`WithLogger` to the App that `app.Main` already built | 16 | groundwork (API change, same as canary) |
| `internal/platform/platform.go` `Lifecycle` | The three lifecycle config fields every service repeats | 5 | groundwork (`app.Config` struct ready to embed) |
| `internal/platform/platform.go` `HTTPServer` | `http.Server` as a Service: listen in Start, Serve on a goroutine with `app.Fail`, Shutdown in Stop, `ErrorLog` to slog, `BaseContext` detached from the start context (C13 workaround) | 38 | groundwork (`app` or `apphttp`) |
| `internal/platform/platform.go` `Health` | `/healthz`, `/readyz` from `app.State()` plus named dependency checks with a shared 1s timeout | 30 | groundwork |
| `internal/platform/platform.go` `Retry` | Wait for a dependency in Start with capped backoff and a total limit | 22 | groundwork (helper) or service |
| `internal/platform/deps.go` `DB` | pgx pool as a Service: connect with retry, schema under an advisory lock, Close in Stop, Ping for readiness, keep the DSN out of errors | 55 | integration module (`groundwork/pgx`) |
| `internal/platform/deps.go` `Store` | MinIO client as a Service: create the bucket with retry, Ping | 45 | integration module or service |
| `internal/platform/deps.go` `Queue` | NATS connection + JetStream as a Service: connect with retry, reconnect/disconnect logging, fast ping to detect a frozen server, ensure streams, Flush+Close in Stop, readiness | 80 | integration module (`groundwork/nats`) |
| `internal/platform/deps.go` `Deps` | Shared dependency config with absolute names | 12 | service |
| `internal/platform/pool.go` `Pool` | Bounded pull-consumer pool as a Service with two-phase stop: close intake, wait for in-flight jobs until 2s before the Stop deadline, then cancel a separate job context so jobs nack; fetch only as many messages as free slots (no prefetch); liveness flag for readiness; start context detached (C13) | 188 | groundwork (generic "consumer loop" service with intake/hard phases) + integration (JetStream fetch) |
| `cmd/thumb-worker/main.go` `handle`, `heartbeat`, `safeProcess` | Per-job ack/nack/term policy, AckWait heartbeat, per-job panic recovery with stack | 85 | service (policy); per-job panic recovery could be a groundwork helper (`app.Recover`) |
| `cmd/thumb-worker/main.go` `metrics` | Hand-written Prometheus text for job counters, queue depth, goroutines and heap | 30 | integration module (metrics) or service |
| `cmd/thumb-worker/main.go` lifecycle fields | Repeating `StartTimeout`/`StopTimeout`/`DrainDelay` because an embedded struct cannot have a per-binary default (25s here) | 6 | groundwork (`conf` default override, or `app.Config`) |

Dependencies beyond groundwork, each needed by the scenario itself:

- `github.com/jackc/pgx/v5`: Postgres driver and pool for the `images` table.
- `github.com/nats-io/nats.go` (`jetstream`): the queue (stream `THUMBS`, work-queue retention, AckWait 30s, MaxDeliver 5) and the dead-letter stream.
- `github.com/minio/minio-go/v7`: S3 client for originals and thumbnails.
- `github.com/HugoSmits86/nativewebp`: pure-Go WebP encoder (the standard library and `x/image` only decode WebP; cgo encoders do not fit the static-binary images).
- `golang.org/x/image`: `draw` for resizing; `webp` decoder in the checks to verify thumbnails.

