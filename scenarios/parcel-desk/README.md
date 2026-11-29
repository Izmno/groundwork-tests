# Parcel Desk

Scenario 1 from the Tests page: one HTTP API (`cmd/parcel-api`) on Postgres 16, with every database connection through Toxiproxy, and a streaming CSV export of about 2 million rows.

```
make build S=parcel-desk
make check S=parcel-desk            # common checks, P1-P6 (3 runs each), P7, S1-S2; about 30 minutes
make check S=parcel-desk RUN=TestP2 # one check
```

- `GWT_REPEAT=n` sets the number of runs for P1 to P6 (default 3), `GWT_P7=0` skips the 6-minute load test, `GWT_KEEP=1` leaves the stack up.
- The seed (`db/seed.sql`, 2,000,000 delivered parcels for October 2026, built with `generate_series`) is loaded by the checks after parcel-api has applied its migrations. It takes about 15 seconds.
- Streamed at full speed inside the sandbox the export takes about 3 seconds (190 MB), not the 30 to 60 seconds the spec expects, so the export checks read it at 4 MB/s, like a finance laptop on a slow link. That gives an export of about 45 seconds.
- Configuration: [`cmd/parcel-api/CONFIG.md`](cmd/parcel-api/CONFIG.md). Findings for the latest run are in `VERDICT.md`, `FINDINGS.md`, `LEDGER.md` and `runs/`.
