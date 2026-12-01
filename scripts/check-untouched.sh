#!/usr/bin/env bash
# Usage: scripts/check-untouched.sh <scenario>
#
# Fails if a run changed anything besides the generated paths. The agent may
# write only (git-ignored) generated code under scenarios/<scenario>/cmd/ and
# internal/, the run's output under out/, and the scenario's go.mod and
# go.sum. Checks, harness, compose files, specs, fixtures and this repo's
# tooling are the test, so a change to any of them makes the run invalid.
set -euo pipefail
scenario=${1:?usage: check-untouched.sh <scenario>}
cd "$(git rev-parse --show-toplevel)"

changed=$(git status --porcelain --untracked-files=all \
  | cut -c4- \
  | grep -vxE "scenarios/$scenario/go\.(mod|sum)" || true)

if [ -n "$changed" ]; then
  echo "The run changed files outside the generated paths:" >&2
  echo "$changed" >&2
  git diff --stat >&2 || true
  exit 1
fi
echo "Only generated paths changed."
