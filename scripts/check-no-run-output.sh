#!/usr/bin/env bash
# Fails if run output is tracked in git. Run output (generated service code,
# generated config docs, run reports, logs) lives only in the zip artifact of
# the workflow run that produced it. See RUNBOOK.md. Hand-written fixtures
# under cmd/ (the canary, Price Board's partner-fake) are allowed.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

tracked=$(git ls-files -- \
  'out/*' 'runs/*' \
  'scenarios/*/cmd/*' 'scenarios/*/internal/*' \
  'scenarios/*/FINDINGS.md' 'scenarios/*/LEDGER.md' 'scenarios/*/VERDICT.md' \
  'scenarios/*/bin/*' \
  | grep -v '^scenarios/canary/cmd/canary/[^/]*\.go$' \
  | grep -v '^scenarios/price-board/cmd/partner-fake/[^/]*\.go$' || true)

if [ -n "$tracked" ]; then
  echo "Run output must not be committed. Remove these files from git:" >&2
  echo "$tracked" >&2
  exit 1
fi
echo "No run output tracked."
