# harness

Shared tooling for the groundwork-tests scenarios. Stdlib only, except for groundwork itself (used by `faults`).

| Package | Role |
| --- | --- |
| `compose` | Drive `docker compose` for a scenario: up with per-service env overrides, stop (with the grace period), kill with a signal, pause, network disconnect, logs, exit codes. |
| `toxi` | Toxiproxy HTTP client: create proxies, add/remove toxics (latency, reset_peer, timeout, ...), enable/disable. |
| `probe` | Poll `/readyz` every 250 ms and record status transitions with timestamps. |
| `load` | Constant-rate HTTP load generator with per-status counts, transport error classes and latency percentiles. Also an SSE client fleet (`StartSSE`) that follows `retry:` hints, reconnects with `Last-Event-ID`, detects gaps and measures publish-to-client latency; `StartSSEProcs` splits a large fleet over several `cmd/sseload` processes. |
| `logs` | Parse JSON log lines; find lifecycle messages, stack traces, crash dumps and leaked secrets. |
| `report` | Collect check results and write `checks.md` and `results.json` to the run's output directory (`$GWT_OUT`, default `out/<scenario>/`). |
| `common` | The common checks C1 to C13 (C1 to C12 from the Tests page, C13 added after the first canary run), run against any service that follows the contract below. |
| `faults` | The service side of the contract: debug services and `/debug/` endpoints. |

## The fault-injection contract

Every service in every scenario must implement this, so the common checks can run against it without knowing anything else about it.

### Configuration

- Load config with `conf.Load` and a prefix, with `conf.Strict()`.
- Embed `faults.Config` in the config struct with `env:",inline"`. That adds `<PREFIX>_DEBUG_FAULTS`, `_DEBUG_START_DELAY`, `_DEBUG_LATE_START`, `_DEBUG_LATE_ADDR`, `_DEBUG_LINGER`, `_DEBUG_SLOW_STOPS`, `_DEBUG_SLOW_STOP`.
- Have these fields, applied to the app with `WithStartTimeout`, `WithStopTimeout` and `WithDrainDelay`:
  - `<PREFIX>_START_TIMEOUT` (default 0, no timeout, the groundwork default; C13 sets it)
  - `<PREFIX>_STOP_TIMEOUT` (default 15s, the groundwork default)
  - `<PREFIX>_DRAIN_DELAY`
- At the top of `main`, `if faults.ConfigCommand[Config](os.Args, opts...) { return }` so `<binary> config markdown` and `<binary> config dotenv` print the docs. `make docs S=<scenario>` writes their output to `cmd/<svc>/CONFIG.md` and `cmd/<svc>/.env.example`. Like the rest of the generated code, they go into the run's zip, never into git.

### Logging

- JSON to stdout with `slog.NewJSONHandler`, set as `slog.Default` and passed to `app.WithLogger`. The checks parse groundwork's lifecycle messages (`starting`, `stopping`, `start failed`, `service failure`, `second signal, forcing exit`).
- When `app.Run` returns, call `faults.AfterRun(cfg.Debug, err)`. It logs `exit` with the goroutine count and lingers when asked.

### Admin server

A separate HTTP server (its own port) serving:

- `GET /healthz`: 200 while the process is alive.
- `GET /readyz`: 200 only when `app.State()` is `StateRunning` and dependencies are usable; 503 otherwise.
- `/debug/`: `faults.Register(...).Handler()`. It is a 404 unless `<PREFIX>_DEBUG_FAULTS=true`.

Register the admin server **first** so it stops last and readiness stays observable through the whole shutdown. Call `faults.Register(a, cfg.Debug)` **after** the service's own `Add` calls.

### Debug endpoints (POST, admin port)

| Endpoint | Effect |
| --- | --- |
| `/debug/panic` | Panic inside the handler. |
| `/debug/panic-go` | Panic in a bare goroutine (crashes the process). |
| `/debug/panic-appgo` | Panic inside `app.Go`. |
| `/debug/panic-worker` | Panic inside the debug `RunFunc` worker. |
| `/debug/worker-exit` | The debug `RunFunc` worker returns nil while the app runs. |
| `/debug/fail` | The debug worker returns an error. |
| `/debug/fail-after?d=500ms` | `app.Fail` after a delay (works during the drain). |

### Compose

- One compose file per scenario, project name `gwt-<scenario>`. Publish the admin port of every service on the host.
- Every backing piece is reached through Toxiproxy (`toxiproxy.json` mounted into the `toxiproxy` service, API on a published port).
- `stop_grace_period: 30s` on every service; no `init: true` (the binary is PID 1, as in Kubernetes).
- Secrets come from files via `<NAME>_FILE`.
- Service images use the inline Dockerfile at the top of each scenario's `docker-compose.yml` (`x-service-dockerfile`), with the binary built on the host (`make build S=<scenario>`). It is inline because Compose builds through Buildx Bake, which refuses to read a Dockerfile outside the build context. Third-party images come from `mirror.gcr.io` where possible.

See `scenarios/canary` for a minimal service that follows all of this.

## Writing a scenario's checks

```go
s := &common.Suite{Project: project, Report: rep, Targets: targets}
s.RunAll(t)            // C1 to C13 for every target
```

Scenario checks (P1, T3, ...) are ordinary tests in the same package that call `rep.Add(report.Result{...})`. A failed expectation is a `report.Fail` result, not `t.Fatal`: the report is the output. Use `t.Fatal` only when the harness itself cannot run.

The harness writes `checks.md` and `results.json` to the run's output directory. The written part of a run's report (verdict, bugs, missing features, friction, extra-code ledger) is `report.md`, written by the Analyse step (see `RUNBOOK.md`). Nothing in the output directory is committed.

## Running in a sandboxed container

Notes from building the harness in a cloud agent container:

- If `docker info` cannot reach the daemon, start it with `dockerd > /tmp/dockerd.log 2>&1 &` (as root) and wait a few seconds.
- Docker Hub rate-limits anonymous pulls (HTTP 429). Use `mirror.gcr.io/library/<image>` for official images (`postgres`, `redis`, `alpine`) and `mirror.gcr.io/<org>/<image>` for others (`nats` is `mirror.gcr.io/library/nats`). Images on ghcr.io may be blocked by the network policy; prefer building from Go source as the Makefile does for Toxiproxy.
- Containers often cannot reach the internet through the agent's proxy. That is why binaries are built on the host and only copied into images.
- groundwork needs Go 1.26; with `GOTOOLCHAIN=auto` an older local Go downloads it automatically.
- A full common-check run takes about 3 minutes per service, most of it C11 waiting out the 30s grace period.
- A process cannot hold more than 20,000 open files, and neither `ulimit` nor `docker run --ulimit` can raise it. For tens of thousands of connections, split clients over processes (`load.StartSSEProcs`) and connect to container IPs on a fixed compose subnet instead of published ports (docker-proxy is a single process). Set `net.ipv4.tcp_tw_reuse=1` and widen `ip_local_port_range` (keeping it above the published ports, e.g. 20000-65000) when runs reconnect many sockets (see `scenarios/live-feed/checks`).
