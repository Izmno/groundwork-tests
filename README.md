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

Nothing is implemented yet. The planned layout is:

```text
scenarios/<name>/README.md   scenario spec: use case, services, checks, expectations
scenarios/<name>/...         the services an agent built for the latest run
harness/                     shared tooling to start stacks, inject faults, and record results
runs/<date>-<name>.md        findings from each run
```

## License

MIT. Copyright 2026 Simon De Meyere.
