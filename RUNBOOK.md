# Runbook

What an agent does in a scenario run. The **Scenario run** workflow (`.github/workflows/scenario-run.yml`) runs one job per scenario with these steps:

1. **Generate** (agent): write the scenario's services from its spec. Part 1 below is the agent's prompt.
2. **Verify** (no AI): nothing outside the generated paths changed, and `make docs` builds every binary and writes its config docs.
3. **Check** (no AI): `make check` runs the common and scenario checks and writes `checks.md`, `results.json` and logs to the output directory. Failing checks are findings, not a failed job.
4. **Analyse** (agent): write the run report. Part 2 below is the agent's prompt.
5. **Package** (no AI): zip the generated code and the output directory and upload it as the workflow run's artifact.

`scripts/agent.py` starts the agent for steps 1 and 4 and enforces the budget: at most $10 of API usage per scenario. Generate may use $7 and Analyse what is left of $9; the last $1 is a reserve, because a step is stopped only after the response that passes its budget. When Generate runs out of budget, the run stops after it and the zip holds what exists. The wrapper writes the agent's transcript to `<output>/agent/<step>.jsonl` and the cost of each step to `<output>/cost.json`.

The wrapper replaces `{{SCENARIO}}`, `{{GROUNDWORK_SHA}}`, `{{OUT}}` and `{{BUDGET_USD}}` below before passing a part as the prompt. Everything between a `<!-- prompt:NAME -->` marker and the next marker is one prompt.

<!-- prompt:generate -->
## Part 1: Generate

You are running scenario `{{SCENARIO}}` of groundwork-tests against groundwork commit `{{GROUNDWORK_SHA}}`. The working directory is the root of the groundwork-tests repo. Your job is to write the scenario's services from their spec, using groundwork, so that the checks can run against them afterwards. Someone else runs the checks; you build the services.

Read these first, in this order:

1. `SPEC-COMMON.md`: the ground rules. Follow them exactly. In particular, use `conf` for all configuration and `app` for all lifecycle, and never fix or patch groundwork.
2. `scenarios/{{SCENARIO}}/SPEC.md`: what to build. Its last section, "Contract with the checks", lists what the checks rely on beyond the requirements.
3. `harness/README.md`: the fault-injection contract every service must implement, and `scenarios/canary/cmd/canary/main.go`, a small service that follows it.
4. `scenarios/{{SCENARIO}}/docker-compose.yml` and `scenarios/{{SCENARIO}}/checks/`: they fix binary names, ports, environment variables, secrets and the exact behaviour the checks look for. Read the checks closely; they are the test.

Then build the services:

- Write the code under `scenarios/{{SCENARIO}}/cmd/<binary>/` (one directory per binary, each with its own `main` using `app.Main`) and, for shared code, `scenarios/{{SCENARIO}}/internal/`. groundwork is already pinned in `scenarios/{{SCENARIO}}/go.mod`; add other dependencies with `go get` in that directory.
- Don't change anything else: not `checks/`, `harness/`, `docker-compose.yml`, the specs, seed data, secrets, the Makefile or this runbook. The run fails if anything outside `cmd/`, `internal/`, `go.mod` and `go.sum` of this scenario changes. Hand-written fixtures already under `cmd/` (such as `partner-fake`) are part of the test: use them, don't change them.
- Don't look for earlier implementations of this scenario in git history or elsewhere. Write it from the spec.

You are done when all of these pass, run from the repo root:

- `make docs S={{SCENARIO}}` (builds every binary and writes its `CONFIG.md` and `.env.example`)
- `make up S={{SCENARIO}}`, after which every service's admin `/readyz` answers 200 (ports are in `docker-compose.yml`)
- `make down S={{SCENARIO}}`

While working you may run single checks to find problems, for example `GWT_REPEAT=1 make check S={{SCENARIO}} RUN='TestCommon/C1'`. Those runs don't count and cost time, so run only what helps. Always end with `make down S={{SCENARIO}}`.

Write notes for the report to `{{OUT}}/notes/generate.md` as you go, and finish them before you stop:

- Every dependency besides groundwork and the harness, with one sentence on why it was needed.
- An extra-code ledger: every piece of non-business code you wrote (HTTP server wrapper, health handlers, retry loops, logger setup, shutdown sequencing, and so on), with its file, approximate line count, and whether it belongs in groundwork, in a groundwork integration module, or in the service.
- Every place where groundwork got in the way, surprised you, or where you had to work around it, with the file where the workaround lives.
- Choices you made where the spec left room.

Your budget for this step is ${{BUDGET_USD}} of API usage, and the session is stopped when it runs out. A complete stack that builds and starts matters more than polish. Keep the notes current so they survive if you are stopped.

<!-- prompt:analyse -->
## Part 2: Analyse

You are writing the report of a run of scenario `{{SCENARIO}}` of groundwork-tests against groundwork commit `{{GROUNDWORK_SHA}}`. The working directory is the root of the groundwork-tests repo. Another agent wrote the services under `scenarios/{{SCENARIO}}/cmd/` and `internal/` from the spec, then the checks ran against them.

Inputs:

- `{{OUT}}/checks.md` and `{{OUT}}/results.json`: the result of every check, with expected and observed behaviour and evidence.
- `{{OUT}}/logs/`: the full output of the check run and the containers' logs.
- `{{OUT}}/notes/generate.md`: the notes of the agent that wrote the services (dependencies, extra-code ledger, workarounds, choices). It may be missing or incomplete.
- The generated code, `SPEC-COMMON.md` and `scenarios/{{SCENARIO}}/SPEC.md`.

Write `{{OUT}}/report.md` with these sections, in this order:

1. **Summary**: scenario, groundwork commit, run date, the counts of pass, fail, partial, observed, error and skipped, and a one-paragraph verdict on how groundwork did in this scenario.
2. **Check results**: a table with every check (ID, target, status, one line on what was observed). Don't copy the full evidence; `checks.md` has it.
3. **Bugs**: places where groundwork did something wrong. For each, the checks that show it, the evidence, and a minimal reproduction that doesn't need the scenario stack, where you can write one.
4. **Missing features**: code from the extra-code ledger that should move into groundwork or an integration module, each with a short API sketch.
5. **Friction**: anything in groundwork that was confusing, undocumented or easy to misuse, even if it worked in the end.
6. **Extra-code ledger**: the full table (file, lines, purpose, belongs in: groundwork / integration / service). Check the notes against the code and correct them.
7. **Suspects**: every suspect in the specs this run tested, Confirmed / Refuted / Inconclusive, with evidence.
8. **Problems in the generated services**: failures caused by the generated code rather than by groundwork. Keep these apart from groundwork's bugs, so nobody files them against the library.

Be specific: name checks, files, log lines and numbers. A failing check is not automatically a groundwork bug; look at the logs and the code to decide where the fault is, and say when you can't tell.

Only write files under `{{OUT}}/`. Don't change the code, don't run the checks, and don't start Docker.

Your budget for this step is ${{BUDGET_USD}} of API usage, and the session is stopped when it runs out. Write the report early and refine it, so a stopped session still leaves a usable report.

<!-- prompt:end -->
