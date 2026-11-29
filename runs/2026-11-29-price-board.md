# Run 2026-11-29: price-board

## Summary

- Scenario: price-board
- groundwork: `v0.0.0-20261129063027-704c0c200a62`
- Go: go1.26.0
- Started: 2026-11-29T09:39:18Z

Results: 17 pass, 8 fail, 0 partial, 5 observed, 0 error, 0 skipped.

groundwork's `conf` and `app` were enough to build a three-replica cached API with two scheduled jobs, and the service met its own requirements: p99 of 1 to 2 ms at about 1,750 rps from Redis (B0), zero failed requests through a rolling restart (B7), two minutes of Redis outage served entirely from the in-process cache with `/readyz` staying ready (B3), a refresh that stops at the next page and hands its lock to another replica within about 1.2 s of SIGTERM (B1), no overlapping runs (B2), key rotation without a restart (B5) and no leaked secrets (C3, B8). But most of that came from about 310 lines of non-business code the service wrote itself: two job schedulers with no-overlap and trigger logic, a `_FILE` re-reader for rotation (behind conf's back, via `os.Getenv`), a poll of `app.State()` to notice shutdown before the drain ends, a rate-limited error logger and the HTTP/health plumbing the canary already flagged. The common checks reproduce the canary's lifecycle bugs (C5, C8, C9, C10, C11, C13); C13 is the dangerous one here, because a start timeout would silently stop both schedulers. One new `conf` bug: the generated `.env.example` cannot be used as-is (C4 b). The full run's B4 failure is a bug in the check, not the service (see Repeat runs).

## Check results

| Check | Target | Status | Observed |
| --- | --- | --- | --- |
| C1 Clean start and stop | price-board-1 | Pass | exit 0 after 338ms; start order [admin redis postgres api freshness refresh-scheduler snapshot-scheduler debug-worker]; stop order [debug-worker snapshot-sch... |
| C2 (a) required variable unset | price-board-1 | Pass | exited=true code=1 after 4ms; names variable=true; services started=false |
| C2 (b) every problem in one error | price-board-1 | Pass | exited=true code=1; not mentioned: [] |
| C2 (c) typo under the prefix | price-board-1 | Pass | exited=true code=1; hint=true |
| C2 (d) required variable empty | price-board-1 | Observed | kept running for 8s (accepted the empty value); services started=true |
| C3 Secrets never leak | price-board-1 | Pass | scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets |
| C4 (b) .env.example runs as-is once required values are filled | price-board | Fail | exited=true code=1; variables left empty by the generator: [PRICE_DEBUG_FAULTS PRICE_DEBUG_LATE_START PRICE_DEBUG_LINGER PRICE_DEBUG_SLOW_STOPS PRICE_DEBUG_S... |
| C4 Config documentation is current | price-board-1 | Pass | both match |
| C5 SIGTERM during startup | price-board-1 | Fail | exit 2 after 376ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour) |
| C6 Double signal | price-board-1 | Pass | exit 1 218ms after the second signal; logged=true; load: 172 requests, statuses map[0:11 200:161], transport errors map[refused:10 reset:1], dropped 0, p50 1... |
| C7 (a) handler panic | price-board-1 | Pass | response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0 |
| C7 (b) app.Go panic | price-board-1 | Pass | exit 1 after 262ms (wait err none); stack in JSON=true; services stopped=[debug-worker snapshot-scheduler refresh-scheduler freshness api postgres redis admin] |
| C7 (c) bare goroutine panic | price-board-1 | Observed | exit 2 after 259ms (wait err none); raw crash dump=true; services stopped=[] |
| C8 A worker that quietly exits | price-board-1 | Fail | after 5s: running=true, ready=true |
| C9 Failure during shutdown | price-board-1 | Fail | fail request 202 (err none); exit 0; failure logged=true |
| C10 Start timeout leak | price-board-1 | Fail | exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it) |
| C11 Shutdown budget vs grace period | price-board-1 | Fail | 4 slow services + 5s drain: exit 137 after 30.421s |
| C12 Drain delay on a failure | price-board-1 | Observed | exit 1 after 5.243s; drain delay applied=true |
| C13 RunFunc survives a start timeout | price-board-1 | Fail | worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged |
| B0 Read latency at 2,000 rps | price-board x3 | Pass | 34391 requests, statuses map[200:34391], transport errors map[], dropped 0, p50 1ms p95 1ms p99 2ms; failed 0; partner requests during the run 19 (refresh only) |
| B1 SIGTERM during a refresh | price-board-1 | Pass | cancel logged 802ms after SIGTERM; lock free 936ms after SIGTERM (released=true); takeover 1.157s after SIGTERM by price-board-2; readyz 503 251ms after SIGT... |
| B2 Ticker jobs never overlap | price-board x3 | Pass | 1 refresh runs observed, 0 overlapping pairs; skipped ticks logged by [price-board-1 price-board-1] |
| B3 Redis outage | price-board x3 | Pass | during outage (2m0s): 111995 requests, statuses map[200:111995], transport errors map[], dropped 0, p50 0s p95 1ms p99 1ms, failed 0, served from LRU 112573,... |
| B4 Upstream flaky | price-board-1 | Fail | refresh completed after 49s; page retries logged 10 (of which timeouts 4); partner saw 40 requests, 6 500s, 4 slow; data age 5s before, 50s after |
| B5 Secret rotation | price-board-1 | Pass | refresh completed; partner saw 30 requests, 0 unauthorized; leaked secrets 0. Rotation works only through the service's own file re-reader (secret.go), see t... |
| B6 Custom decoders | price-board (host) | Pass | exited=true code=1; missing from the message: []; services started=false |
| B7 Load with replica restarts | price-board x3 | Pass | 53305 requests, statuses map[200:53305], transport errors map[], dropped 0, p50 1ms p95 1ms p99 2ms; failed 0; price-board-1 stopped in 5.4s, ready again aft... |
| B8 Secrets in startup and runtime failures | price-board | Pass | scanned: config error, postgres unreachable at start, malformed DSN, partner rejects the key at runtime; leaked 0 ([]) |
| S1 Time-of-day and time.Location decoders | price-board | Observed | WithDecoder worked first time: two functions (parseTimeOfDay 14 lines, parseLocation 7 lines) plus a TimeOfDay type with Next (10 lines). The decoder for *ti... |
| S2 Shutdown budget with the real services | price-board-1 | Observed | 8 services registered; worst case 5s drain + 8 x 15s = 125s, against a 30s grace period. Actual stop with well-behaved services: exit 0 after 5.3s. C11 shows... |

### C1 Clean start and stop (price-board-1)

- **Status:** Pass (took 338ms)
- **Expected:** exit 0 well within the grace period; stop order is the reverse of start order
- **Observed:** exit 0 after 338ms; start order [admin redis postgres api freshness refresh-scheduler snapshot-scheduler debug-worker]; stop order [debug-worker snapshot-scheduler refresh-scheduler freshness api postgres redis admin]; goroutines at exit 8

```text
{"time":"2026-11-29T09:39:31.694637645Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:31.694713173Z","level":"INFO","msg":"started","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:31.694884556Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:31.694949656Z","level":"INFO","msg":"started","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:31.694963221Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:31.694974011Z","level":"INFO","msg":"started","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:31.695032146Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:31.695045558Z","level":"INFO","msg":"started","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:31.695153123Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:39:31.695913224Z","level":"INFO","msg":"running","replica":"price-board-1","services":8}
{"time":"2026-11-29T09:39:31.6988769Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-1","holder":"price-board-3/dn7lfhemthtv","reason":"start"}
{"time":"2026-11-29T09:39:32.007236836Z","level":"INFO","msg":"shutdown requested","replica":"price-board-1","signal":"terminated"}
{"time":"2026-11-29T09:39:32.007274254Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:32.007319377Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:32.007322972Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:32.007327255Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:32.007329144Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:32.007333684Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:32.007335364Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:32.007341001Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:32.007343707Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:39:32.007405725Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:39:32.007408998Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:39:32.007515995Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:39:32.007521599Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:39:32.007810547Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:39:32.007812648Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:39:32.007876362Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:39:32.007880167Z","level":"INFO","msg":"stopped","replica":"price-board-1"}
{"time":"2026-11-29T09:39:32.007885142Z","level":"INFO","msg":"exit","replica":"price-board-1","goroutines":8,"err":null}
```

### C2 (a) required variable unset (price-board-1)

- **Status:** Pass (took 4ms)
- **Expected:** non-zero exit before any service starts; the message names PRICE_REDIS_ADDR
- **Observed:** exited=true code=1 after 4ms; names variable=true; services started=false

```text
2026/11/29 09:39:32 ERROR exiting err="conf: 1 problem\n  - PRICE_REDIS_ADDR (RedisAddr): required variable is not set"
```

### C2 (b) every problem in one error (price-board-1)

- **Status:** Pass (took 5ms)
- **Expected:** one error that lists all of [PRICE_REDIS_ADDR PRICE_LRU_SIZE PRICE_SNAPSHOT_AT PRICE_REFRESH_INTERVAL]
- **Observed:** exited=true code=1; not mentioned: []

```text
2026/11/29 09:39:32 ERROR exiting err="conf: 4 problems\n  - PRICE_REFRESH_INTERVAL (RefreshInterval): cannot parse \"often\" as time.Duration: time: invalid duration \"often\"\n  - PRICE_SNAPSHOT_AT (SnapshotAt): cannot parse \"2am\" as main.TimeOfDay: want HH:MM, got \"2am\"\n  - PRICE_LRU_SIZE (LRUSize): cannot parse \"lots\" as int: strconv.ParseInt: parsing \"lots\": invalid syntax\n  - PRICE_REDIS_ADDR (RedisAddr): required variable is not set"
```

### C2 (c) typo under the prefix (price-board-1)

- **Status:** Pass (took 3ms)
- **Expected:** Strict mode rejects PRICE_REFRESH_INTERVALL with a did-you-mean hint
- **Observed:** exited=true code=1; hint=true

```text
2026/11/29 09:39:32 ERROR exiting err="conf: 1 problem\n  - PRICE_REFRESH_INTERVALL: unknown variable; did you mean PRICE_REFRESH_INTERVAL?"
```

### C2 (d) required variable empty (price-board-1)

- **Status:** Observed (took 8.002s)
- **Expected:** `required` means present, so the empty value is accepted by conf; record what the service did with it
- **Observed:** kept running for 8s (accepted the empty value); services started=true

```text
{"time":"2026-11-29T09:39:32.938649062Z","level":"INFO","msg":"started","replica":"price-board","service":"freshness"}
{"time":"2026-11-29T09:39:32.938650646Z","level":"INFO","msg":"starting","replica":"price-board","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:32.938652913Z","level":"INFO","msg":"started","replica":"price-board","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:32.938654141Z","level":"INFO","msg":"starting","replica":"price-board","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:32.938657355Z","level":"INFO","msg":"started","replica":"price-board","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:32.938760764Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:39:32.938793058Z","level":"INFO","msg":"running","replica":"price-board","services":7}
redis: 2026/11/29 09:39:33 pool.go:914: redis: connection pool: failed to dial after 5 attempts: dial tcp 127.0.0.1:6379: connect: connection refused
redis: 2026/11/29 09:39:33 pool.go:914: redis: connection pool: failed to dial after 5 attempts: dial tcp 127.0.0.1:6379: connect: connection refused
{"time":"2026-11-29T09:39:33.34298595Z","level":"ERROR","msg":"refresh lock: redis error","replica":"price-board","err":"dial tcp 127.0.0.1:6379: connect: connection refused"}
{"time":"2026-11-29T09:39:33.342996472Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board","err":"dial tcp 127.0.0.1:6379: connect: connection refused","kind":"freshness","suppressed":0}
redis: 2026/11/29 09:39:35 pool.go:914: redis: connection pool: failed to dial after 5 attempts: dial tcp 127.0.0.1:6379: connect: connection refused
redis: 2026/11/29 09:39:37 pool.go:914: redis: connection pool: failed to dial after 5 attempts: dial tcp 127.0.0.1:6379: connect: connection refused
redis: 2026/11/29 09:39:39 pool.go:914: redis: connection pool: failed to dial after 5 attempts: dial tcp 127.0.0.1:6379: connect: connection refused
{"time":"2026-11-29T09:39:39.343747247Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board","err":"dial tcp 127.0.0.1:6379: connect: connection refused","kind":"freshness","suppressed":2}
```

### C3 Secrets never leak (price-board-1)

- **Status:** Pass (took 0s)
- **Expected:** no secret value in any log line, error, panic or generated doc
- **Observed:** scanned: config error on host, config markdown, ready with secrets from the compose file, handler panic + worker failure in docker; leaked 0 of 2 secrets

### C4 (b) .env.example runs as-is once required values are filled (price-board)

- **Status:** Fail (took 0s)
- **Expected:** the service starts with the generated .env.example plus values for the required variables
- **Observed:** exited=true code=1; variables left empty by the generator: [PRICE_DEBUG_FAULTS PRICE_DEBUG_LATE_START PRICE_DEBUG_LINGER PRICE_DEBUG_SLOW_STOPS PRICE_DEBUG_START_DELAY PRICE_LOG_LEVEL PRICE_START_TIMEOUT]

```text
2026/11/29 09:43:45 ERROR exiting err="conf: 7 problems
  - PRICE_LOG_LEVEL (LogLevel): cannot parse \"\" as slog.Level: invalid level \"\" (want DEBUG, INFO, WARN, ERROR, or an integer)
  - PRICE_START_TIMEOUT (StartTimeout): cannot parse \"\" as time.Duration: time: invalid duration \"\"
  - PRICE_DEBUG_FAULTS (Debug.Faults): cannot parse \"\" as bool: strconv.ParseBool: parsing \"\": invalid syntax
  - PRICE_DEBUG_START_DELAY (Debug.StartDelay): cannot parse \"\" as time.Duration: time: invalid duration \"\"
  - PRICE_DEBUG_LATE_START (Debug.LateStart): cannot parse \"\" as time.Duration: time: invalid duration \"\"
  - PRICE_DEBUG_LINGER (Debug.Linger): cannot parse \"\" as time.Duration: time: invalid duration \"\"
  - PRICE_DEBUG_SLOW_STOPS (Debug.SlowStops): cannot parse \"\" as int: strconv.ParseInt: parsing \"\": invalid syntax"
```

### C4 Config documentation is current (price-board-1)

- **Status:** Pass (took 0s)
- **Expected:** CONFIG.md and .env.example equal `config markdown` / `config dotenv` output
- **Observed:** both match

### C5 SIGTERM during startup (price-board-1)

- **Status:** Fail (took 376ms)
- **Expected:** startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds
- **Observed:** exit 2 after 376ms; services stopped: [] (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)
- **Suspect:** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**

```text
{"time":"2026-11-29T09:39:45.701545283Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:39:45.701922682Z","level":"INFO","msg":"started","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:39:45.701932508Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:39:45.713095278Z","level":"INFO","msg":"started","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:39:45.71311309Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:39:45.719525334Z","level":"INFO","msg":"started","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:39:45.719542749Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:39:45.719585659Z","level":"INFO","msg":"started","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:39:45.719589887Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:45.719609504Z","level":"INFO","msg":"started","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:45.719624705Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:45.719631106Z","level":"INFO","msg":"started","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:45.719633649Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:45.71963682Z","level":"INFO","msg":"started","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:45.719727468Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:39:45.719638972Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:45.719843022Z","level":"INFO","msg":"started","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:45.719881304Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-start-delay"}
{"time":"2026-11-29T09:39:45.724096347Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-1","holder":"price-board-1/dn7lfo547pgw","reason":"start"}
```

### C6 Double signal (price-board-1)

- **Status:** Pass (took 218ms)
- **Expected:** second signal forces exit 1 immediately and says so in the log
- **Observed:** exit 1 218ms after the second signal; logged=true; load: 172 requests, statuses map[0:11 200:161], transport errors map[refused:10 reset:1], dropped 0, p50 1ms p95 2ms p99 3ms

```text
{"time":"2026-11-29T09:39:54.940188638Z","level":"INFO","msg":"started","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:39:54.940198675Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:54.940205863Z","level":"INFO","msg":"started","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:39:54.940208046Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:54.940212483Z","level":"INFO","msg":"started","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:39:54.940214687Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:54.940218797Z","level":"INFO","msg":"started","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:39:54.940221725Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:54.940224612Z","level":"INFO","msg":"started","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:39:54.941405933Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:39:54.941921139Z","level":"INFO","msg":"running","replica":"price-board-1","services":8}
{"time":"2026-11-29T09:39:54.942150736Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-1","holder":"price-board-1/dn7lfo547pgw","reason":"start"}
{"time":"2026-11-29T09:39:57.246308041Z","level":"INFO","msg":"shutdown requested","replica":"price-board-1","signal":"terminated"}
{"time":"2026-11-29T09:39:57.246346831Z","level":"INFO","msg":"draining","replica":"price-board-1","delay":"5s"}
{"time":"2026-11-29T09:39:58.343820824Z","level":"ERROR","msg":"second signal, forcing exit","replica":"price-board-1","signal":"terminated"}
```

### C7 (a) handler panic (price-board-1)

- **Status:** Pass (took 0s)
- **Expected:** process keeps running; the panic and its stack are logged as structured JSON
- **Observed:** response 0 (err Post "http://localhost:19091/debug/panic": EOF); running=true healthz=200; stack in JSON log=true; non-JSON lines=0

```text
{"time":"2026-11-29T09:40:00.961714427Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:00.961720104Z","level":"INFO","msg":"started","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:00.96172234Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:00.961725293Z","level":"INFO","msg":"started","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:00.961736166Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:40:00.961739488Z","level":"INFO","msg":"started","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:40:00.961741549Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:40:00.961745133Z","level":"INFO","msg":"started","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:40:00.961821746Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:40:00.96193727Z","level":"INFO","msg":"running","replica":"price-board-1","services":8}
{"time":"2026-11-29T09:40:00.962685431Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-1","holder":"price-board-1/dn7lfo547pgw","reason":"start"}
{"time":"2026-11-29T09:40:01.146141016Z","level":"ERROR","msg":"http: panic serving 172.18.0.1:39058: debug: injected handler panic\ngoroutine 71 [running]:\nnet/http.(*conn).serve.func1()\n\tnet/http/server.go:1907 +0xbd\npanic({0xa66be0?, 0xc78930?})\n\truntime/panic.go:860 +0x13a\ngithub.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func1({0x4e6b49?, 0x7f6ab5225a00?}, 0x2000000000000?)\n\tgithub.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:108 +0x25\nnet/http.HandlerFunc.ServeHTTP(0xc367d46e600?, {0xc833d0?, 0xc367d7800f0?}, 0xc367d485b08?)\n\tnet/http/server.go:2286 +0x29\nnet/http.(*ServeMux).ServeHTTP(0xc367d46e480?, {0xc833d0, 0xc367d7800f0}, 0xc367d798000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.(*ServeMux).ServeHTTP(0x4816f9?, {0xc833d0, 0xc367d7800f0}, 0xc367d798000)\n\tnet/http/server.go:2828 +0x1c7\nnet/http.serverHandler.ServeHTTP({0xc367d498540?}, {0xc833d0?, 0xc367d7800f0?}, 0x1?)\n\tnet/http/server.go:3311 +0x8e\nnet/http.(*conn).serve(0xc367d48e750, {0xc84bb8, 0xc367d2d4a20})\n\tnet/http/server.go:2073 +0x650\ncreated by net/http.(*Server).Serve in goroutine 65\n\tnet/http/server.go:3464 +0x485","replica":"price-board-1"}
```

### C7 (b) app.Go panic (price-board-1)

- **Status:** Pass (took 262ms)
- **Expected:** graceful shutdown, stack in the JSON log, exit 1
- **Observed:** exit 1 after 262ms (wait err none); stack in JSON=true; services stopped=[debug-worker snapshot-scheduler refresh-scheduler freshness api postgres redis admin]

```text
{"time":"2026-11-29T09:40:04.699637596Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:04.699642098Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:04.699643712Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:04.699652712Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:04.699655075Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:40:04.699730713Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:40:04.699810186Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:40:04.699980506Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:40:04.699992677Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:40:04.700785911Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:40:04.701621791Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:40:04.701821762Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:40:04.701892656Z","level":"INFO","msg":"stopped","replica":"price-board-1"}
{"time":"2026-11-29T09:40:04.701944208Z","level":"INFO","msg":"exit","replica":"price-board-1","goroutines":4,"err":"service background panicked: debug: injected app.Go panic"}
{"time":"2026-11-29T09:40:04.701993063Z","level":"ERROR","msg":"exiting","replica":"price-board-1","err":"service background panicked: debug: injected app.Go panic"}
```

### C7 (c) bare goroutine panic (price-board-1)

- **Status:** Observed (took 259ms)
- **Expected:** Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop
- **Observed:** exit 2 after 259ms (wait err none); raw crash dump=true; services stopped=[]

```text
{"time":"2026-11-29T09:40:07.351427392Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:40:07.351504934Z","level":"INFO","msg":"running","replica":"price-board-1","services":8}
{"time":"2026-11-29T09:40:07.353207791Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-1","holder":"price-board-1/dn7lfo547pgw","reason":"start"}
panic: debug: injected bare goroutine panic

goroutine 57 [running]:
github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2.1()
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
created by github.com/Izmno/groundwork-tests/harness/faults.(*Injector).Handler.func2 in goroutine 55
	github.com/Izmno/groundwork-tests/harness@v0.0.0/faults/faults.go:111 +0x25
```

### C8 A worker that quietly exits (price-board-1)

- **Status:** Fail (took 0s)
- **Expected:** the app shuts down, or readiness turns false, so the orchestrator notices the dead worker
- **Observed:** after 5s: running=true, ready=true
- **Suspect:** groundwork only logs a warning and stays in StateRunning **Confirmed**

```text
readyz +    0s  200 
{"time":"2026-11-29T09:40:10.313686515Z","level":"INFO","msg":"started","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:40:10.313688271Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:40:10.313690454Z","level":"INFO","msg":"started","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:40:10.313913207Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:40:10.31395764Z","level":"INFO","msg":"running","replica":"price-board-1","services":8}
{"time":"2026-11-29T09:40:10.315031434Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-1","holder":"price-board-1/dn7lfo547pgw","reason":"start"}
{"time":"2026-11-29T09:40:10.496081257Z","level":"INFO","msg":"debug-worker returning nil on request","replica":"price-board-1"}
{"time":"2026-11-29T09:40:10.496124765Z","level":"WARN","msg":"service returned before shutdown","replica":"price-board-1","service":"debug-worker"}
```

### C9 Failure during shutdown (price-board-1)

- **Status:** Fail (took 3.729s)
- **Expected:** the failure is logged and the process exits non-zero
- **Observed:** fail request 202 (err none); exit 0; failure logged=true
- **Suspect:** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**

```text
{"time":"2026-11-29T09:40:26.644696477Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:40:26.644698551Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:26.644703071Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:26.644705004Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:26.644708661Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:26.644711065Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:40:26.644820713Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:40:26.644825151Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:40:26.64497497Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:40:26.644980269Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:40:26.646803193Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:40:26.646899787Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:40:26.647132275Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:40:26.647146309Z","level":"INFO","msg":"stopped","replica":"price-board-1"}
{"time":"2026-11-29T09:40:26.647151977Z","level":"INFO","msg":"exit","replica":"price-board-1","goroutines":6,"err":null}
```

### C10 Start timeout leak (price-board-1)

- **Status:** Fail (took 10.253s)
- **Expected:** startup fails with a timeout; anything the timed-out Start opened is closed
- **Observed:** exit 1; start failed logged=true; late Start opened its listener after the timeout=true (and nothing stopped it)
- **Suspect:** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**

```text
{"time":"2026-11-29T09:40:31.498506614Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:40:31.498508656Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:31.498544023Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:40:31.498547237Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:40:31.498678922Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:40:31.498685121Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:40:31.498794491Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"postgres"}
{"time":"2026-11-29T09:40:31.498797981Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:40:31.499576912Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"redis"}
{"time":"2026-11-29T09:40:31.499678647Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:40:31.499753786Z","level":"INFO","msg":"stopped","replica":"price-board-1","service":"admin"}
{"time":"2026-11-29T09:40:31.499764686Z","level":"INFO","msg":"stopped","replica":"price-board-1"}
{"time":"2026-11-29T09:40:31.499773879Z","level":"INFO","msg":"exit","replica":"price-board-1","goroutines":3,"err":"start debug-late-start: context deadline exceeded"}
{"time":"2026-11-29T09:40:34.498297134Z","level":"INFO","msg":"debug-late-start opened listener","replica":"price-board-1","addr":":9099"}
{"time":"2026-11-29T09:40:39.503215484Z","level":"ERROR","msg":"exiting","replica":"price-board-1","err":"start debug-late-start: context deadline exceeded"}
```

### C11 Shutdown budget vs grace period (price-board-1)

- **Status:** Fail (took 30.421s)
- **Expected:** shutdown fits the 30s grace period, or the app warns at startup that it cannot
- **Observed:** 4 slow services + 5s drain: exit 137 after 30.421s
- **Suspect:** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**

```text
{"time":"2026-11-29T09:41:12.198993933Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:41:12.19919243Z","level":"INFO","msg":"running","replica":"price-board-1","services":12}
{"time":"2026-11-29T09:41:12.201174722Z","level":"INFO","msg":"refresh started","replica":"price-board-1","reason":"start","lock":"price-board-1/dn7lgs5qi6m0"}
{"time":"2026-11-29T09:41:12.307166763Z","level":"INFO","msg":"refresh page written","replica":"price-board-1","page":1,"total_pages":30,"stations":100}
{"time":"2026-11-29T09:41:12.386922496Z","level":"INFO","msg":"refresh page written","replica":"price-board-1","page":2,"total_pages":30,"stations":100}
{"time":"2026-11-29T09:41:12.457689997Z","level":"INFO","msg":"refresh page written","replica":"price-board-1","page":3,"total_pages":30,"stations":100}
{"time":"2026-11-29T09:41:12.556963343Z","level":"INFO","msg":"refresh page written","replica":"price-board-1","page":4,"total_pages":30,"stations":100}
{"time":"2026-11-29T09:41:12.55798032Z","level":"INFO","msg":"shutdown requested","replica":"price-board-1","signal":"terminated"}
{"time":"2026-11-29T09:41:12.558051201Z","level":"INFO","msg":"draining","replica":"price-board-1","delay":"5s"}
{"time":"2026-11-29T09:41:12.643606494Z","level":"INFO","msg":"refresh page written","replica":"price-board-1","page":5,"total_pages":30,"stations":100}
{"time":"2026-11-29T09:41:12.644178877Z","level":"INFO","msg":"refresh lock released","replica":"price-board-1","released":true,"err":null}
{"time":"2026-11-29T09:41:12.644213692Z","level":"WARN","msg":"refresh canceled by shutdown","replica":"price-board-1","pages_written":5,"duration":"443ms"}
{"time":"2026-11-29T09:41:17.559156189Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"debug-slow-stop-4"}
{"time":"2026-11-29T09:41:32.569200736Z","level":"ERROR","msg":"stop failed","replica":"price-board-1","service":"debug-slow-stop-4","err":"stop debug-slow-stop-4: context deadline exceeded"}
{"time":"2026-11-29T09:41:32.569246113Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"debug-slow-stop-3"}
```

### C12 Drain delay on a failure (price-board-1)

- **Status:** Observed (took 5.243s)
- **Expected:** a judgment call: record whether a fatal failure waits out the drain delay
- **Observed:** exit 1 after 5.243s; drain delay applied=true

```text
readyz +    0s  200 
readyz + 250ms  503 
```

### C13 RunFunc survives a start timeout (price-board-1)

- **Status:** Fail (took 10.145s)
- **Expected:** with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down
- **Observed:** worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged
- **Suspect:** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**

```text
{"time":"2026-11-29T09:41:58.789031775Z","level":"INFO","msg":"started","replica":"price-board-1","service":"api"}
{"time":"2026-11-29T09:41:58.789036791Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:41:58.789059876Z","level":"INFO","msg":"started","replica":"price-board-1","service":"freshness"}
{"time":"2026-11-29T09:41:58.789062125Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:41:58.78906846Z","level":"INFO","msg":"started","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:41:58.789069961Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:41:58.789075482Z","level":"INFO","msg":"started","replica":"price-board-1","service":"snapshot-scheduler"}
{"time":"2026-11-29T09:41:58.789077052Z","level":"INFO","msg":"starting","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:41:58.789083022Z","level":"INFO","msg":"started","replica":"price-board-1","service":"debug-worker"}
{"time":"2026-11-29T09:41:58.789282623Z","level":"ERROR","msg":"refresh lock: redis error","replica":"price-board-1","err":"context canceled"}
{"time":"2026-11-29T09:41:58.789414837Z","level":"INFO","msg":"snapshot scheduled","replica":"price-board-1","at":"2026-11-30T02:00:00+01:00"}
{"time":"2026-11-29T09:41:58.789483901Z","level":"INFO","msg":"running","replica":"price-board-1","services":8}
```

### B0 Read latency at 2,000 rps (price-board x3)

- **Status:** Pass (took 0s)
- **Expected:** p99 < 20ms, no failed requests, reads never reach the partner API
- **Observed:** 34391 requests, statuses map[200:34391], transport errors map[], dropped 0, p50 1ms p95 1ms p99 2ms; failed 0; partner requests during the run 19 (refresh only)

### B1 SIGTERM during a refresh (price-board-1)

- **Status:** Pass (took 5.318s)
- **Expected:** refresh stops at the next page boundary, lock released (not expired) so another replica takes over promptly, written pages stay valid, HTTP serves through the drain
- **Observed:** cancel logged 802ms after SIGTERM; lock free 936ms after SIGTERM (released=true); takeover 1.157s after SIGTERM by price-board-2; readyz 503 251ms after SIGTERM; requests during drain 480, failed 0; page-1 station after cancel: 200; exit 0 after 5s

```text
{"time":"2026-11-29T09:44:31.938463385Z","level":"INFO","msg":"refresh started","replica":"price-board-1","reason":"manual","lock":"price-board-1/dn7ljbx1x8am"}
{"time":"2026-11-29T09:44:43.285054374Z","level":"INFO","msg":"shutdown requested","replica":"price-board-1","signal":"terminated"}
{"time":"2026-11-29T09:44:43.285089573Z","level":"INFO","msg":"draining","replica":"price-board-1","delay":"5s"}
{"time":"2026-11-29T09:44:43.991980327Z","level":"INFO","msg":"refresh lock released","replica":"price-board-1","released":true,"err":null}
{"time":"2026-11-29T09:44:43.992076016Z","level":"WARN","msg":"refresh canceled by shutdown","replica":"price-board-1","pages_written":12,"duration":"12.054s"}
{"time":"2026-11-29T09:44:48.286231708Z","level":"INFO","msg":"stopping","replica":"price-board-1","service":"refresh-scheduler"}
{"time":"2026-11-29T09:44:48.289899562Z","level":"INFO","msg":"exit","replica":"price-board-1","goroutines":5,"err":null}
```

### B2 Ticker jobs never overlap (price-board x3)

- **Status:** Pass (took 1m15.42s)
- **Expected:** a tick during a running refresh is skipped and logged; no two refreshes run at once in a process (or across replicas, via the lock)
- **Observed:** 1 refresh runs observed, 0 overlapping pairs; skipped ticks logged by [price-board-1 price-board-1]

```text
{"time":"2026-11-29T09:45:18.709319064Z","level":"INFO","msg":"refresh started","replica":"price-board-1","reason":"interval","lock":"price-board-1/dn7ljxejv3a8"}
{"time":"2026-11-29T09:45:38.7077829Z","level":"WARN","msg":"refresh skipped: previous run still in progress","replica":"price-board-1","reason":"interval","page":10}
{"time":"2026-11-29T09:45:58.70780379Z","level":"WARN","msg":"refresh skipped: previous run still in progress","replica":"price-board-1","reason":"interval","page":20}
{"time":"2026-11-29T09:45:19.060934672Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-2","holder":"price-board-1/dn7ljxejv3a8","reason":"interval"}
{"time":"2026-11-29T09:45:39.060482652Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-2","holder":"price-board-1/dn7ljxejv3a8","reason":"interval"}
{"time":"2026-11-29T09:45:59.060207813Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-2","holder":"price-board-1/dn7ljxejv3a8","reason":"interval"}
{"time":"2026-11-29T09:45:18.880749924Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-3","holder":"price-board-1/dn7ljxejv3a8","reason":"interval"}
{"time":"2026-11-29T09:45:38.882187974Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-3","holder":"price-board-1/dn7ljxejv3a8","reason":"interval"}
{"time":"2026-11-29T09:45:58.881030266Z","level":"INFO","msg":"refresh lock held elsewhere","replica":"price-board-3","holder":"price-board-1/dn7ljxejv3a8","reason":"interval"}
```

### B3 Redis outage (price-board x3)

- **Status:** Pass (took 2m0.316s)
- **Expected:** reads served from the LRU with X-Stale: true, no latency spike beyond one timeout (50ms), rate-limited error logs, /readyz stays 200, reconnect without restart
- **Observed:** during outage (2m0s): 111995 requests, statuses map[200:111995], transport errors map[], dropped 0, p50 0s p95 1ms p99 1ms, failed 0, served from LRU 112573, 503 0; X-Stale during="true" after=""; request-path error log lines 72 (suppressed 596); not-ready transitions []; after Redis returned: 18694 requests, statuses map[200:18694], transport errors map[], dropped 0, p50 1ms p95 1ms p99 2ms, failed 0

```text
{"time":"2026-11-29T09:46:39.102425914Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":0}
{"time":"2026-11-29T09:46:39.9080371Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board-1","err":"EOF","kind":"freshness","suppressed":0}
{"time":"2026-11-29T09:46:44.127089198Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":9}
{"time":"2026-11-29T09:46:45.89838979Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board-1","err":"EOF","kind":"freshness","suppressed":2}
{"time":"2026-11-29T09:46:49.171261635Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":8}
{"time":"2026-11-29T09:46:51.871403574Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board-1","err":"EOF","kind":"freshness","suppressed":2}
{"time":"2026-11-29T09:46:54.207160145Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":8}
{"time":"2026-11-29T09:46:57.889025632Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board-1","err":"EOF","kind":"freshness","suppressed":2}
{"time":"2026-11-29T09:46:59.247313461Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":8}
{"time":"2026-11-29T09:47:03.93746095Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board-1","err":"EOF","kind":"freshness","suppressed":2}
{"time":"2026-11-29T09:47:04.284471466Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":9}
{"time":"2026-11-29T09:47:09.328939971Z","level":"ERROR","msg":"redis read failed; serving from the fallback cache","replica":"price-board-1","err":"EOF","kind":"redis-read","suppressed":9}
... (33 more lines)
```

### B4 Upstream flaky (price-board-1)

- **Status:** Fail (took 49.428s)
- **Expected:** per-page retry with backoff and a per-page timeout; the refresh completes or fails as a whole with one clear log; price_data_age_seconds grows on failure
- **Observed:** refresh completed after 49s; page retries logged 10 (of which timeouts 4); partner saw 40 requests, 6 500s, 4 slow; data age 5s before, 50s after

```text
{"time":"2026-11-29T09:49:09.723248084Z","level":"INFO","msg":"refresh started","replica":"price-board-1","reason":"manual","lock":"price-board-1/dn7lmvj3qx1t"}
{"time":"2026-11-29T09:49:10.156131899Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":3,"attempt":1,"err":"partner status 500: partner internal error\n"}
{"time":"2026-11-29T09:49:10.706627744Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":4,"attempt":1,"err":"partner status 500: partner internal error\n"}
{"time":"2026-11-29T09:49:12.512849615Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":14,"attempt":1,"err":"partner status 500: partner internal error\n"}
{"time":"2026-11-29T09:49:22.194774495Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":16,"attempt":1,"err":"Get \"http://toxiproxy:18000/v1/stations?page=16\": context deadline exceeded"}
{"time":"2026-11-29T09:49:31.854843445Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":18,"attempt":1,"err":"Get \"http://toxiproxy:18000/v1/stations?page=18\": context deadline exceeded"}
{"time":"2026-11-29T09:49:41.307395535Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":19,"attempt":1,"err":"Get \"http://toxiproxy:18000/v1/stations?page=19\": context deadline exceeded"}
{"time":"2026-11-29T09:49:42.366187546Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":20,"attempt":1,"err":"partner status 500: partner internal error\n"}
{"time":"2026-11-29T09:49:43.314720434Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":22,"attempt":1,"err":"partner status 500: partner internal error\n"}
{"time":"2026-11-29T09:49:53.085522095Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":25,"attempt":1,"err":"Get \"http://toxiproxy:18000/v1/stations?page=25\": context deadline exceeded"}
{"time":"2026-11-29T09:49:53.794854096Z","level":"WARN","msg":"partner page attempt failed","replica":"price-board-1","page":27,"attempt":1,"err":"partner status 500: partner internal error\n"}
{"time":"2026-11-29T09:49:55.002776381Z","level":"INFO","msg":"refresh completed","replica":"price-board-1","pages":30,"stations":3000,"duration":"45.279s"}
```

### B5 Secret rotation (price-board-1)

- **Status:** Pass (took 4.391s)
- **Expected:** the next refresh uses the new key with no restart; no key in any log
- **Observed:** refresh completed; partner saw 30 requests, 0 unauthorized; leaked secrets 0. Rotation works only through the service's own file re-reader (secret.go), see the suspect
- **Suspect:** conf reads _FILE once at load and has no reload or watch, so the agent must write its own file watcher or re-read on every call **Confirmed**

```text
{"time":"2026-11-29T09:50:07.834693528Z","level":"INFO","msg":"partner key rotated; using the new key","replica":"price-board-1"}
{"time":"2026-11-29T09:50:11.66758136Z","level":"INFO","msg":"refresh completed","replica":"price-board-1","pages":30,"stations":3000,"duration":"3.833s"}
```

### B6 Custom decoders (price-board (host))

- **Status:** Pass (took 0s)
- **Expected:** one error naming both variables, their bad values and a useful message; nothing starts
- **Observed:** exited=true code=1; missing from the message: []; services started=false

```text
2026/11/29 09:42:10 ERROR exiting err="conf: 2 problems\n  - PRICE_SNAPSHOT_AT (SnapshotAt): cannot parse \"25:00\" as main.TimeOfDay: \"25:00\" is not a time of day (00:00 to 23:59)\n  - PRICE_TZ (TZ): cannot parse \"Mars/Olympus\" as *time.Location: unknown time zone \"Mars/Olympus\" (want an IANA name such as Europe/Brussels)"
```

### B7 Load with replica restarts (price-board x3)

- **Status:** Pass (took 26.422s)
- **Expected:** zero failed requests at 2,000 rps through a rolling restart (readiness-aware client, 5s drain delay)
- **Observed:** 53305 requests, statuses map[200:53305], transport errors map[], dropped 0, p50 1ms p95 1ms p99 2ms; failed 0; price-board-1 stopped in 5.4s, ready again after 5.8s; price-board-2 stopped in 5.4s, ready again after 5.8s; price-board-3 stopped in 5.4s, ready again after 5.8s

### B8 Secrets in startup and runtime failures (price-board)

- **Status:** Pass (took 0s)
- **Expected:** no partner key or Postgres password in any output
- **Observed:** scanned: config error, postgres unreachable at start, malformed DSN, partner rejects the key at runtime; leaked 0 ([])

```text
== config error
2026/11/29 09:42:58 ERROR exiting err="conf: 1 problem\n  - PRICE_PAGE_ATTEMPTS (PageAttempts): cannot parse \"three\" as int: strconv.ParseInt: parsing \"three\": invalid syntax"
== postgres unreachable at start
{"time":"2026-11-29T09:42:58.91582507Z","level":"WARN","msg":"redis not reachable at start; serving from the fallback cache until it is","replica":"price-board","err":"dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:42:58.916894331Z","level":"WARN","msg":"postgres not reachable at start; the snapshot job will retry when it runs","replica":"price-board","err":"failed to connect to `user=price database=price`:\n\t127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused\n\t127.0.0.1:1 (127.0.0.1): dial error: dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:42:59.32133951Z","level":"ERROR","msg":"refresh lock: redis error","replica":"price-board","err":"dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:42:59.321446752Z","level":"ERROR","msg":"cannot read refresh time","replica":"price-board","err":"dial tcp 127.0.0.1:1: connect: connection refused","kind":"freshness","suppressed":0}
== malformed DSN
{"time":"2026-11-29T09:43:02.917926962Z","level":"WARN","msg":"redis not reachable at start; serving from the fallback cache until it is","replica":"price-board","err":"dial tcp 127.0.0.1:1: connect: connection refused"}
{"time":"2026-11-29T09:43:02.918071417Z","level":"ERROR","msg":"start failed","replica":"price-board","service":"postgres","err":"start postgres: postgres: invalid PRICE_POSTGRES_DSN"}
{"time":"2026-11-29T09:43:02.918332791Z","level":"ERROR","msg":"exiting","replica":"price-board","err":"start postgres: postgres: invalid PRICE_POSTGRES_DSN"}
== partner rejects the key at runtime

```

### S1 Time-of-day and time.Location decoders (price-board)

- **Status:** Observed (took 0s)
- **Expected:** record how painful WithDecoder was
- **Observed:** WithDecoder worked first time: two functions (parseTimeOfDay 14 lines, parseLocation 7 lines) plus a TimeOfDay type with Next (10 lines). The decoder for *time.Location is registered for the pointer type because the field is a pointer. CONFIG.md shows the type as `main.TimeOfDay`, and the decoder's error text is all the user sees, so each decoder has to restate the expected format.
- **Suspect:** no time.Location or time-of-day decoder is built in **Confirmed**

### S2 Shutdown budget with the real services (price-board-1)

- **Status:** Observed (took 5.341s)
- **Expected:** record whether 7 services x 15s default stop timeout + drain can exceed the 30s grace period
- **Observed:** 8 services registered; worst case 5s drain + 8 x 15s = 125s, against a 30s grace period. Actual stop with well-behaved services: exit 0 after 5.3s. C11 shows the worst case is reached when stops are slow.
- **Suspect:** two RunFunc schedulers plus two HTTP servers with the default 15s stop timeout each can make total shutdown exceed 30s (see C11) **Confirmed**

## Suspects

- **C5 (price-board-1):** the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled **Confirmed**
- **C8 (price-board-1):** groundwork only logs a warning and stays in StateRunning **Confirmed**
- **C9 (price-board-1):** Run stops reading failures once shutdown started, so the process exits 0 **Confirmed**
- **C10 (price-board-1):** the timed-out Start keeps running and nothing calls Stop on what it opens **Confirmed**
- **C11 (price-board-1):** stop timeouts are per service with no total budget, so the container is SIGKILLed **Confirmed**
- **C13 (price-board-1):** WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup **Confirmed**
- **B5 (price-board-1):** conf reads _FILE once at load and has no reload or watch, so the agent must write its own file watcher or re-read on every call **Confirmed**
- **S1 (price-board):** no time.Location or time-of-day decoder is built in **Confirmed**
- **S2 (price-board-1):** two RunFunc schedulers plus two HTTP servers with the default 15s stop timeout each can make total shutdown exceed 30s (see C11) **Confirmed**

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

## Extra-code ledger

Non-business code in `cmd/price-board` (1,283 lines in total). The fault-injection contract (`harness/faults`) and the test fixture `cmd/partner-fake` are not counted.

| File | What | Lines | Belongs in |
| --- | --- | --- | --- |
| `infra.go` | `httpServer` adapter: listen in Start, Serve goroutine with `app.Fail`, `Shutdown` in Stop, `ErrorLog` to slog (same as the canary's) | 33 | groundwork (`app` or an `apphttp` module) |
| `main.go` | `/healthz` and `/readyz` from `app.State()` | 11 | groundwork |
| `main.go` | Applying config-driven options (`logger`, timeouts, drain delay) to the App that `app.Main` built | 9 | groundwork (API change) |
| `main.go` | JSON `slog` logger from `PRICE_LOG_LEVEL` | 2 | groundwork or service |
| `refresh.go` | Interval scheduler: ticker, manual trigger channel, no-overlap flag, skip log, wait for the in-flight run on stop (`Loop`, `tick`, `Trigger`) | 45 | groundwork (`app.Every` / scheduled-job service) |
| `refresh.go` | Polling `a.State() >= StateDraining` between pages so a job stops at shutdown request instead of after the drain delay | 4 | groundwork (a "shutdown requested" context or channel for services) |
| `snapshot.go` | Time-of-day scheduler: compute next run in a zone, timer, manual trigger that runs on the scheduler goroutine and waits (`Loop`, `Trigger`) | 38 | groundwork (`app.Daily` / cron-ish service) |
| `config.go` | `TimeOfDay` type, `parseTimeOfDay`, `parseLocation`, `Next` | 40 | groundwork (`conf` built-in decoders for `*time.Location`; a time-of-day type is borderline) |
| `main.go` | `_ "time/tzdata"` so `PRICE_TZ` works in an image without zoneinfo | 1 | service (worth a line in conf's docs if conf gains a Location decoder) |
| `secret.go` | `rotatingSecret`: stat the `_FILE` path, re-read on change, keep the old value on error | 55 | groundwork (`conf` secret reload) |
| `main.go` | `os.Getenv("PRICE_PARTNER_KEY_FILE")` to learn the path conf already consumed | 3 | groundwork (conf should expose the source path, or own the reload) |
| `store.go` | Redis lock with TTL: SET NX, Lua renew and compare-and-delete release | 45 | integration module (Redis) |
| `refresh.go` | Lock renewal goroutine that aborts the run when the lock is lost | 22 | integration module (Redis) |
| `refresh.go` | Per-page retry with exponential backoff, jitter and per-attempt timeout | 35 | integration module or a small `retry` helper |
| `store.go` | Circuit breaker on the Redis read path (3 failures, 1s open) | 15 | service (or a resilience helper) |
| `infra.go` | Rate-limited error logger (one line per kind per interval, with suppressed count) | 28 | groundwork (an `slog` handler wrapper) |
| `infra.go` | Hand-written Prometheus text `/metrics` (age gauge, counters) | 52 | integration module (metrics) |
| `infra.go` | Freshness tracker polling the last refresh time for the age gauge | 37 | service |
| `store.go` + `snapshot.go` | `storeService` and `pgService`: wrap the clients so Start pings (non-fatal) and Stop closes | 40 | groundwork (`app.FromCloser` with a start check would cover most of it) |
| `snapshot.go` | Masking the pgx DSN parse error | 3 | service (unnecessary: pgx already redacts the password; kept as defence) |

Rough split: about 155 lines belong in groundwork itself (scheduling, secret reload, health, server adapter, rate-limited logging), about 155 in integration modules (Redis lock, retry, metrics), and the rest is service code.

Dependencies added: `github.com/redis/go-redis/v9` (Redis client), `github.com/jackc/pgx/v5` (Postgres pool and COPY for the snapshot), `github.com/hashicorp/golang-lru/v2` (the in-process fallback cache). Metrics were written by hand instead of pulling in the Prometheus client, to keep the binary small.
