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
SPEC-COMMON.md               ground rules, standard harness, common checks C1 to C13, report format
RUNBOOK.md                   what the agent does in a run (generate, analyse)
harness/                     shared tooling: compose, toxiproxy, load, probes, logs, reports, common checks
harness/README.md            the fault-injection contract every scenario service follows
scenarios/canary/            a minimal hand-written service that follows the contract; the harness's own e2e test
scenarios/<name>/            one scenario: SPEC.md, docker-compose.yml, checks/, seed data, test secrets
scripts/                     packaging, the agent wrapper, the CI guard
.github/workflows/           CI, and the scenario-run workflow
```

The specs in this repo are the source of truth. Discussion about them (planned changes, new scenarios, how the scenarios compare) happens on the project's Notion pages.

## What is never committed

A run's output is a throwaway product of that run. The generated service code (`scenarios/<name>/cmd/`, `internal/`), its generated `CONFIG.md` and `.env.example`, the check results, logs and the report all go to `out/` and into one zip, which is kept only as the artifact of the workflow run that produced it. `.gitignore` covers these paths and the `no-run-output` CI job fails if any of them is tracked. The exceptions are hand-written fixtures: the canary service and Price Board's `partner-fake`.

Runs from before this layout (2026-11-29) are in git history at commit `5fe16dc`.

## Running in GitHub Actions

Start the **Scenario run** workflow (`scenario-run.yml`) from the Actions tab. Inputs: the scenarios to run, the groundwork branch, tag or commit, `GWT_REPEAT`, and the model. Each scenario is one job: an agent writes the services from the spec, the checks run without AI, the agent writes the report, and the job uploads one zip. Each scenario has a hard budget of $10 of API usage. See `RUNBOOK.md`.

The agent steps run Claude Code through [OpenRouter](https://openrouter.ai), so the repository needs one secret, `OPENROUTER_API_KEY`. The model input takes an OpenRouter model slug (default `anthropic/claude-sonnet-5.5`; see [openrouter.ai/models](https://openrouter.ai/models)). The budget uses that model's current OpenRouter prices, so any slug works, but open models can be weaker at using tools: try one scenario first.

## Running locally

Requirements: Go 1.26, Docker with Compose v2, Linux/amd64 (binaries are built on the host).

```bash
make build S=canary     # build binaries and toxiproxy
make check S=canary     # run every check; results and logs go to out/canary/
make check S=canary RUN='TestCommon/C5'
make down S=canary
```

For a scenario, the services under `cmd/` have to be written first (that is what a run does). `make package S=<name>` zips a run and `make clean-run S=<name>` deletes the generated code so the next run starts empty.

## License

MIT. Copyright 2026 Simon De Meyere.
