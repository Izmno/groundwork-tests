# Price Board

A read-heavy cached API with a slow upstream and scheduled jobs. Scenario 4 on the Tests page: it targets degradation, timeouts, timer-driven work during shutdown and secret rotation.

## Stack

```text
load → price-board-1..3 → toxiproxy → redis
       price-board refresh → toxiproxy → partner-fake
       price-board snapshot → toxiproxy → postgres
```

| Service | Ports on the host | Notes |
| --- | --- | --- |
| `price-board-1..3` | API 18081-18083, admin 19091-19093 | The service under test, three replicas of one binary |
| `partner-fake` | 18090 (`/control`) | Test fixture: the partner price API, 3,000 stations in 30 pages |
| `toxiproxy` | 18474 | Proxies `redis`, `postgres` and `partner` |
| `redis`, `postgres` | none | Reached only through Toxiproxy |

## price-board

- `GET /stations/{id}/prices` and `GET /stations?near=lat,lon&radius=5km` read Redis only. On a Redis error they fall back to an in-process LRU (`PRICE_LRU_SIZE`, default 10,000) and set `X-Stale: true`; a miss in both is a 503. A breaker skips Redis for 1s after 3 consecutive errors so an outage costs at most a few 50ms timeouts per second.
- Data older than `PRICE_STALE_AFTER` (10m) is served with `X-Stale: true`. `price_data_age_seconds` on `/metrics` is the time since the last complete refresh.
- The refresh job runs every `PRICE_REFRESH_INTERVAL` (2m) and at start. One replica at a time holds the Redis lock `price:refresh:lock` (TTL 30s, renewed while running, released on every exit path). Each page has a timeout (9s) and up to 3 attempts with exponential backoff. A tick while a run is active is skipped and logged. Shutdown stops the run at the next page boundary, as soon as the drain begins.
- The snapshot job runs at `PRICE_SNAPSHOT_AT` (02:00) in `PRICE_TZ` (Europe/Brussels), or on `POST /admin/jobs/snapshot`, and copies every station into `price_snapshots` for the day.
- The partner key comes from `PRICE_PARTNER_KEY_FILE` and is re-read whenever the file changes, so it can rotate without a restart.
- **Readiness**: `/readyz` follows only the app state. A Redis outage does not make a replica unready, because it can still answer from the LRU, and taking every replica out of rotation at once would turn a degraded service into an outage.
- Admin port: `/healthz`, `/readyz`, `/metrics`, `GET /admin/jobs` (job state and lock holder), `POST /admin/jobs/refresh`, `POST /admin/jobs/snapshot`, `/debug/` (fault contract).

## Deviations from the spec

- The fake partner answers a page in 50-200ms by default instead of 1-8s, so a normal refresh takes about 4s and the checks finish in reasonable time. Checks that need slow pages set the latency through `POST /control`.
- B2 uses a 20s interval and a ~60s refresh (the spec's 2 minutes and 3 minutes, scaled down 3x).
- The load generator is the harness's Go generator, not k6. At a configured 2,000 rps its ticker reaches about 1,750 rps on the test container.
- The common checks run against `price-board-1` only; the three replicas are the same binary and config.

## Checks

`make check S=price-board` runs C1 to C13 and:

| ID | Check |
| --- | --- |
| B0 | Read latency at 2,000 rps (p99 < 20ms) |
| B1 | SIGTERM to the lock holder 10 pages into a refresh |
| B2 | A refresh longer than the interval never overlaps |
| B3 | Redis stopped for 2 minutes under 1,000 rps |
| B4 | Partner returns 500 on 30% of pages and 10s latency on 10% |
| B5 | Partner key file replaced while running |
| B6 | `PRICE_SNAPSHOT_AT=25:00` and `PRICE_TZ=Mars/Olympus` |
| B7 | Rolling restart of the three replicas under 2,000 rps |
| B8 | No secret in startup and runtime failures |
| C4 (b) | The generated `.env.example` runs once required values are filled |
| S1, S2 | The page's suspects (decoders, shutdown budget) |
