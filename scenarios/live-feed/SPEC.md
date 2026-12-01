# Scenario 5: Live Feed

An SSE gateway with thousands of long-lived connections fed by Redis pub/sub. Tests draining connections that never finish on their own. Read `SPEC-COMMON.md` at the repo root first.

## Use case

A sports site pushes live match events (goals, cards, substitutions) to browsers. A publisher service receives events from a scorer's tablet; a gateway fans them out to every browser watching that match.

## Requirements

- **feed-publisher**: `POST /matches/{id}/events` (authenticated with a bearer token from config), validates, assigns a monotonically increasing sequence number per match (stored in Postgres), and publishes to Redis channel `match:{id}`.
- **feed-gateway**: `GET /matches/{id}/stream` is a Server-Sent Events stream. Sends a heartbeat comment every 15 s. Supports `Last-Event-ID` so a reconnecting client receives missed events (from a Redis stream holding the last 500 events per match).
- One gateway replica must hold 20,000 concurrent connections with under 500 MB RSS.
- When a gateway replica shuts down, its clients must reconnect to another replica **without missing events**.
- Event latency from publish to client under 200 ms p99.

## Services

- **feed-publisher** binary: HTTP server, Postgres pool, Redis client.
- **feed-gateway** binary: HTTP server, Redis subscriber, connection registry. Two replicas behind a load balancer (nginx in Compose).

## Backing pieces

- **Redis 7** (pub/sub + streams), **Postgres** for sequence numbers, a load balancer. Redis through Toxiproxy.

## Wiring

`scorer → feed-publisher → {Postgres, Redis}`; `browser (SSE clients) → LB → feed-gateway(x2) ← Redis`.

## Configuration

Prefixes `PUBLISHER` and `GATEWAY`. `GATEWAY_HEARTBEAT`, `GATEWAY_MAX_CONNS`, `GATEWAY_REPLAY_SIZE`, `PUBLISHER_TOKENS` (a `map[string]string` of client ID to token, secret, via `_FILE`).

## Checks

Run the common checks C1 to C13 first, then these.

**F1. SIGTERM with 20,000 open streams.**

- Expected: readiness fails, the LB stops routing new connections; then the gateway sends every client a final event (e.g. `event: reconnect` with a `retry:` hint) and closes the stream; clients reconnect to the other replica with `Last-Event-ID` and miss nothing; the process exits within the grace period.
- Watch: `http.Server.Shutdown` waits for active connections that never end on their own, so it will hit the stop timeout unless the handlers are told to finish. Record how handlers were signaled (a context, a channel, `RegisterOnShutdown`) and whether groundwork could provide this.

**F2. Shutdown spread.** Measure how long it takes to close 20,000 streams. Closing them all in the same millisecond causes a reconnect storm on the other replica.

- Expected for a mature app: closes are spread over a configurable window inside the stop budget. Record whether this needed custom code.

**F3. Redis disconnect.** Reset the Redis link for 10 s.

- Expected: the gateway resubscribes automatically and backfills missed events from the stream so clients do not see gaps; clients get heartbeats meanwhile; logs show one disconnect and one reconnect, not thousands of lines.

**F4. Slow clients.** 1,000 clients that read at 10 bytes/s.

- Expected: per-client buffers are bounded; slow clients are dropped with a log line after a threshold; fast clients are not delayed. Memory stays within budget.

**F5. Publisher SIGTERM mid-burst.** 100 events/s to one match; SIGTERM the publisher.

- Expected: every request that got 2xx was published; every request that did not was answered with an error or not accepted; sequence numbers have no gaps.

**F6. Connection limit.** Exceed `GATEWAY_MAX_CONNS`.

- Expected: 503 with `Retry-After`, no crash, readiness may report saturated.

## Missing-feature candidates

A "shutdown is starting" broadcast that handlers can select on (separate from the request context); an HTTP server service that calls `Shutdown` and then force-closes after a deadline; connection tracking; readiness states beyond the lifecycle (saturated).

## Suspects to confirm

- Nothing in `app` tells handlers that draining started other than polling `State()`. Confirm whether a `Draining(ctx) <-chan struct{}` or similar would have removed custom code.
- With a drain delay and 20,000 streams, does the per-service stop timeout leave enough time? Compute the actual budget used (see C11).

## Contract with the checks

`docker-compose.yml`, `nginx.conf`, `initdb/schema.sql` and `checks/` are fixed. Read them before writing code: they decide the binary names (`cmd/feed-publisher`, `cmd/feed-gateway`), ports, env values, secrets and the `match_seq` table. Beyond the spec above, the checks rely on:

- Variables the checks set: `*_HTTP_ADDR`, `*_ADMIN_ADDR` (admin servers of the fault-injection contract, `harness/README.md`), `PUBLISHER_DATABASE_URL`, `PUBLISHER_REDIS_ADDR`, `PUBLISHER_REDIS_PASSWORD`, `PUBLISHER_STREAM_LENGTH`, `PUBLISHER_STOP_TIMEOUT`, `GATEWAY_REDIS_ADDR`, `GATEWAY_REDIS_PASSWORD`, `GATEWAY_REPLICA_ID`.
- `POST /matches/{id}/events` answers 2xx with JSON `{"seq": N}`.
- Each event is added to the Redis stream `stream:match:{id}` with the entry ID `<seq>-0`.
- On the SSE stream, the event `id:` is the sequence number, and the `data:` JSON holds `"ts":` (publish time in Unix nanoseconds) so the checks can measure latency.
- A shutting-down gateway sends `event: reconnect` with a `retry:` hint before closing a stream.
- The gateway also serves `GET /matches/{id}/latest`, a plain (non-streaming) request the common checks use as load.
- `GET /stats` on the gateway's admin port returns JSON with `open_streams`, `served`, `rejected_full`, `refused_drain`, `dropped_queue`, `dropped_write`, `backfilled`, `rss_bytes`, `heap_inuse`, `stack_inuse` and `goroutines`.
- `GWT_STREAMS` sets the streams per replica in F1/F2 (default 19,000, because a process can't hold more than 20,000 open files). `GWT_REPEAT` (default 1), `GWT_KEEP=1` leaves the stack up.
