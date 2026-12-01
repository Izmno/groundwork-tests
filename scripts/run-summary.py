#!/usr/bin/env python3
"""Print a Markdown summary of one run, for the workflow's job summary.

Usage: scripts/run-summary.py <scenario>   (reads $GWT_OUT, default out/<scenario>)
"""

import json
import os
import pathlib
import re
import subprocess
import sys


def main():
    scenario = sys.argv[1]
    root = pathlib.Path(subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True).strip())
    out = pathlib.Path(os.environ.get("GWT_OUT") or root / "out" / scenario)
    lines = [f"## {scenario}", ""]
    lines.append(f"- groundwork: `{os.environ.get('GROUNDWORK_SHA', 'unknown')}`")

    results = out / "results.json"
    if results.exists():
        counts = json.loads(results.read_text()).get("counts", {})
        order = ["Pass", "Fail", "Partial", "Observed", "Error", "Skipped"]
        lines.append("- Checks: " + ", ".join(f"{counts.get(k, 0)} {k.lower()}" for k in order))
    else:
        lines.append("- Checks: not run")

    cost = out / "cost.json"
    if cost.exists():
        c = json.loads(cost.read_text())
        steps = ", ".join(f"{name} ${s.get('cost_usd', 0):.2f} of ${s.get('budget_usd', 0):.2f}"
                          for name, s in c.get("steps", {}).items())
        lines.append(f"- Cost: ${c.get('total_cost_usd', 0):.2f} of ${c.get('total_budget_usd', 0):.2f} ({steps})")
        model = next((s.get("model") for s in c.get("steps", {}).values()), None)
        if model:
            lines.append(f"- Model: `{model}`")
    if (out / "BUDGET_EXHAUSTED").exists():
        lines.append(f"- **Stopped by budget:** {(out / 'BUDGET_EXHAUSTED').read_text().strip()}")

    report = out / "report.md"
    if report.exists():
        m = re.search(r"#+\s*Summary\s*\n(.*?)(\n#+\s|\Z)", report.read_text(), re.S)
        if m:
            lines += ["", m.group(1).strip()]
    else:
        lines.append("- Report: not written")
    print("\n".join(lines) + "\n")


if __name__ == "__main__":
    main()
