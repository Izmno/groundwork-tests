## Bugs

No new groundwork bugs. The common checks reproduced the known ones from the canary run (`runs/2026-11-29-canary.md`) against both Live Feed services; they are not repeated here:

- C5, SIGTERM during startup kills the process without stopping anything (canary bug 2).
- C8, a `RunFunc` that returns nil leaves a zombie app (canary bug 5).
- C9, a failure during shutdown is lost and the process exits 0 (canary bug 3).
- C10, a `Start` that times out keeps running and leaks (canary bug 4).
- C13, `WithStartTimeout` silently stops every `RunFunc` worker (canary bug 1).

C13 matters more here than in the canary: the gateway's hub keeps a pub/sub loop running after `Start`. It survives only because it derives its loop context with `context.WithoutCancel(startCtx)`; a hub written the natural way (loop on the start context, or as an `app.RunFunc`) would stop receiving events right after startup whenever a start timeout is configured, with nothing logged, while every stream stays open and receives only heartbeats.

## Missing features

- **A "shutdown started" broadcast (F1, suspect confirmed).** Nothing in `app` tells handlers that draining began. The gateway polls `app.State()` every 50 ms (`svc.WatchDraining`, 40 lines) so new streams get 503 during the drain delay and readiness fails. Proposal:

  ```go
  // Draining returns a channel closed when shutdown begins (before the
  // drain delay), for handlers and readiness checks.
  func (a *App) Draining() <-chan struct{}
  // or, from a service context:
  func Draining(ctx context.Context) <-chan struct{}
  ```

- **An HTTP server service that ends long-lived connections (F1, F2).** `http.Server.Shutdown` waits for streams that never end on their own, so the gateway's Stop first tells every stream to reconnect elsewhere, spread over a window, and only then calls `Shutdown`; when `Shutdown` runs out of time it calls `Close`. Every SSE or WebSocket service needs this. Proposal, in an `apphttp` module:

  ```go
  srv := apphttp.Server("streams", &http.Server{Addr: ":8080", Handler: mux},
      apphttp.ForceCloseAfter(stopTimeout),          // Shutdown, then Close
      apphttp.LongLived(func(ctx context.Context) {}), // called per tracked connection at Stop
      apphttp.SpreadClose(10*time.Second),            // spread the LongLived calls
  )
  // handlers: apphttp.Track(r) returns a <-chan struct{} closed when this stream should end
  ```

- **Connection tracking and limits (F6).** The open-stream counter, the 503 + `Retry-After` above a limit and the handler `WaitGroup` are generic (18 lines). They fit the same `apphttp` module (`apphttp.MaxConns(n)`).

- **Readiness states beyond the lifecycle (F6).** The gateway reports `saturated` and `draining` on top of `app.State()`. A readiness handler in groundwork (`app.ReadinessHandler(a, checks...)`, already proposed after the canary run) should accept checks that can veto readiness without being dependency pings, and should go not-ready as soon as draining starts.

- **Integration modules for Redis and Postgres.** Both binaries wrap a client in a Service (ping in Start, Close in Stop) and ping it again for readiness: three adapters, about 55 lines. A small `appredis` / `apppgx` module (or a generic `app.Dependency(name, open, ping, close)`) would remove them and give readiness checks for free.

## Friction

- **The start context is the wrong context for anything that outlives `Start`.** The HTTP server's `BaseContext`, the hub's receive loop and the `app.Fail` calls all need a context that carries the app runtime (for `app.Fail` and `app.Logger`) but is not canceled when Stop begins, or right after Start with a start timeout (C13). The service has to know to use `context.WithoutCancel(startCtx)`. The docs on `Service.Start` do not say what the start context is for or when it is canceled.
- **Stop order is the only shutdown sequencing tool.** The streams server must stop before the hub and the Redis client, and the admin server must stop last so readiness stays observable. Registration order handles it, but the drain itself (refuse new streams, end old ones, then stop the subscriber) needed a hook at the start of the streams server's Stop (`BeforeShutdown`) because there is no "before stopping services" hook per service. `BeforeStop` exists but runs once for the app, after the drain delay, with its own timeout taken from the stop timeout.
- **Stop budget is invisible to the service.** The gateway has to read `ctx.Deadline()` in Stop to size the close window. That works (the per-service context has a deadline), but nothing documents that Stop's deadline is the service's whole budget, or that the drain delay is not part of it (see the budget result in F1).
- **Config-driven options and the logger,** as in the canary: `app.Main` builds the App before config is loaded, so both binaries apply `WithStopTimeout`, `WithDrainDelay` and `WithLogger` by hand (`svc.Apply`).
- **`conf` handled the scenario's config well.** `PUBLISHER_TOKENS` is a secret `map[string]string` read via `_FILE` with a trailing newline, and no token, password or DSN reached any output (C3, 4 secrets on the publisher, 1 on the gateway). One wrinkle: the gateway needs a positive `MAX_CONNS`, `CLIENT_BUFFER` and `HEARTBEAT`; there is no tag for ranges, so that is a hand-written check after `Load` and its error does not come in the same one-error-for-everything form.

## Scenario notes (not groundwork)

- **Memory budget missed at scale (F1 memory, 3 of 3 runs).** 19,000 streams cost 565 MB RSS on one replica (heap 350 MB, goroutine stacks 186 MB, 38,009 goroutines: two per stream), about 30 KB per stream, against a 500 MB budget for 20,000. It is `net/http` per-connection state (the handler goroutine and the connection's background reader, read and write buffers, the chunked writer) plus the per-client queue. `GOMEMLIMIT=400MiB` did not change it: it is live memory, not garbage. Meeting the budget needs a different server design (hijacked connections with a shared writer pool, or epoll), which is outside groundwork's scope.
- **Latency at 2 events/s (F1 latency, 3 of 3 runs).** Over the whole F1 run, which includes 19,000 clients moving to gateway-2, p99 publish-to-client latency was 725 to 800 ms (p50 about 215 ms), over the 200 ms target. In a steady-state smoke run with no shutdown it was 306 ms p99. The load generator (two processes), nginx (four workers) and the gateway share the container's 4 CPUs, and most CPU time goes to socket syscalls and softirq. At 10 events/s (190,000 deliveries/s) the box saturates and latency grows to seconds. This measures the sandbox as much as the gateway; rerun on separate machines before treating it as a gateway problem.
- **Spread is even on the server, bursty at the client (F2).** The gateway ends streams in 10ms batches over the window (about 11s in practice), but the busiest 100ms slot seen by the clients held 544 to 681 closes against an even 165, because the CPU-starved client processes notice closes in bursts. Reconnects reached gateway-2 2.8s (p50) to 5s (p99) after the close, as intended by the 1 to 2s jittered retry hint plus the client's own jitter.
- **Sandbox limits.** A process cannot have more than 20,000 open files and the limit cannot be raised (not in the container either), so F1 runs with 19,000 streams (`GWT_STREAMS`), the load generator is split over several `sseload` processes, and checks connect to container IPs instead of published ports (docker-proxy is one process). `tcp_tw_reuse` and a wider ephemeral port range (20000-65000, above the published ports) are set by the checks so successive F1 runs do not run out of ports.
- **Load balancer.** nginx OSS has no active health checks, so "readiness fails, the LB stops routing" is emulated: a draining gateway answers new streams with 503 and nginx retries the backup (`proxy_next_upstream http_503`). gateway-2 is a `backup` server so that all streams start on gateway-1.
