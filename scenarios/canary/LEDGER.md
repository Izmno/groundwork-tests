## Extra-code ledger

Non-business code in `cmd/canary/main.go`. The fault-injection contract (`harness/faults`) is test scaffolding and not counted.

| What | Lines | Belongs in |
| --- | --- | --- |
| `httpServer` adapter (listen in Start, Serve goroutine, Shutdown in Stop, ErrorLog to slog) | 35 | groundwork (`app` or an `apphttp` module) |
| `/readyz` from `app.State()` + dependency check, `/healthz` | 14 | groundwork |
| Applying config-driven options to the App created by `app.Main` | 9 | groundwork (API change) |
| JSON logger from `LOG_LEVEL` | 2 | groundwork or service |
| Redis TCP ping for readiness | 25 | service |
