# groundwork-tests

Field tests for [groundwork](https://github.com/Izmno/groundwork), the Go library for struct-driven environment configuration and a graceful process lifecycle.

Unit tests in the main repo check that each function does what it says. This repo checks whether the library does its job inside a real service.

## How it works

An AI coding agent periodically picks a scenario, implements its microservices from scratch with groundwork, and then puts them through a fixed set of checks: startup, shutdown mid-traffic, dependency failures, load, network faults, bad configuration, and so on. Each check states what a mature, well-behaved service is expected to do.

The output of a run is not a pass/fail badge. It is a list of:

- **Bugs**: places where groundwork did something wrong or surprising.
- **Missing features**: code the agent had to write itself that the library could reasonably have provided.
- **Friction**: APIs that were awkward, under-documented, or easy to misuse.

Those findings become issues on the main repo.

## Layout

```text
harness/                     shared tooling: compose, toxiproxy, load, probes, logs, reports, common checks
harness/README.md            the fault-injection contract every scenario service follows
scenarios/canary/            a minimal service that follows the contract; the harness's own e2e test
scenarios/<name>/            one scenario: cmd/<service>/, docker-compose.yml, checks/
runs/<date>-<name>.md        the report of each run
```

The scenario specs live on the project's Notion Tests page until they are copied into each scenario's README.

## Running

Requirements: Go 1.26, Docker with Compose v2, Linux/amd64 (binaries are built on the host).

```bash
make build S=canary     # build binaries and toxiproxy
make check S=canary     # run every check and write runs/<date>-canary.md
make check S=canary RUN='TestCommon/C5'
make down S=canary
```

## License

MIT. Copyright 2026 Simon De Meyere.
