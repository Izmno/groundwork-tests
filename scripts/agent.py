#!/usr/bin/env python3
"""Run one agent step of a scenario run, within its budget.

Usage: scripts/agent.py <generate|analyse> <scenario>

This is the only place that knows which agent runs. The prompts are the
parts of RUNBOOK.md, and the steps talk to each other only through files at
fixed paths, so another agent can be added here later without touching the
workflow or the runbook.

Environment:

  AGENT                    agent to run; only "claude-code" for now
  AGENT_MODEL              model (default: $ANTHROPIC_MODEL, else claude-sonnet-5-5)
  AGENT_TOTAL_BUDGET_USD   hard limit for all agent steps of one scenario (default 10)
  AGENT_RESERVE_USD        kept back from the total for overshoot (default 1)
  AGENT_GENERATE_BUDGET_USD  limit for Generate (default 7)
  AGENT_ANALYSE_BUDGET_USD   limit for Analyse (default: whatever is left)
  AGENT_PRICES             "in,out,cache_write,cache_read" in USD per million
                           tokens; overrides the lookup below
  GWT_OUT                  the run's output directory (default out/<scenario>)
  GROUNDWORK_SHA           groundwork commit under test (default: from go.mod)

Claude Code itself reads ANTHROPIC_API_KEY or ANTHROPIC_AUTH_TOKEN and
ANTHROPIC_BASE_URL from the environment, so pointing it at another
Anthropic-compatible gateway needs no change here beyond prices.

Prices: AGENT_PRICES if set; else, when ANTHROPIC_BASE_URL is OpenRouter,
the model's current prices from OpenRouter's model list (any model slug
works); else PRICES below.

Cost: the wrapper's own estimate from the token usage in the transcript and
those prices. Claude Code's own cost (total_cost_usd, --max-budget-usd) is
used only for a model in PRICES on the Anthropic API: for any other model,
such as an OpenRouter slug, Claude Code doesn't know the model and prices it
at its own fallback rates, which overstated a GLM run about 8x (issue #13).
With OpenRouter, the step also records how much the key's usage grew, as a
check on the estimate; parallel jobs on the same key all count in it.

Outputs, in the output directory:

  agent/<step>.jsonl       the agent's full transcript (stream-json)
  cost.json                cost and tokens per step, and the total
  BUDGET_EXHAUSTED         present when a step was stopped by its budget

Exit codes: 0 done, 3 stopped by the budget, 1 any other failure.
"""

import json
import os
import pathlib
import re
import signal
import subprocess
import sys
import time
import urllib.request

# USD per million tokens: input, output, cache write (5 min), cache read.
PRICES = {
    "claude-sonnet-5-5": (2.00, 10.00, 2.50, 0.10),
    "claude-opus-5-5": (4.00, 20.00, 5.00, 0.20),
}

DEFAULT_MODEL = "claude-sonnet-5-5"

TOOLS = {
    "generate": [
        "Read", "Edit", "Write", "Glob", "Grep", "TodoWrite",
        "Bash(go:*)", "Bash(gofmt:*)", "Bash(make:*)", "Bash(docker:*)",
        "Bash(curl:*)", "Bash(ls:*)", "Bash(cat:*)", "Bash(head:*)",
        "Bash(tail:*)", "Bash(grep:*)", "Bash(find:*)", "Bash(wc:*)",
        "Bash(mkdir:*)", "Bash(cd:*)", "Bash(sleep:*)",
    ],
    "analyse": [
        "Read", "Write", "Edit", "Glob", "Grep", "TodoWrite",
        "Bash(ls:*)", "Bash(cat:*)", "Bash(head:*)", "Bash(tail:*)",
        "Bash(grep:*)", "Bash(wc:*)", "Bash(jq:*)", "Bash(mkdir:*)",
    ],
}
# No subagents (their cost is harder to follow) and no web access.
DISALLOWED = ["Task", "Agent", "WebFetch", "WebSearch"]

EXIT_BUDGET = 3


def env(name, default=""):
    return os.environ.get(name) or default


def repo_root():
    out = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True)
    return pathlib.Path(out.strip())


def groundwork_sha(root, scenario):
    sha = env("GROUNDWORK_SHA")
    if sha:
        return sha
    go_mod = root / "scenarios" / scenario / "go.mod"
    for line in go_mod.read_text().splitlines():
        fields = line.replace("require ", "").split()
        if len(fields) >= 2 and fields[0] == "github.com/Izmno/groundwork":
            return fields[1]
    return "unknown"


def prompt_for(root, step, values):
    text = (root / "RUNBOOK.md").read_text()
    m = re.search(rf"<!-- prompt:{step} -->\n(.*?)<!-- prompt:", text, re.S)
    if not m:
        raise SystemExit(f"RUNBOOK.md has no prompt:{step} section")
    prompt = m.group(1).strip()
    for key, value in values.items():
        prompt = prompt.replace("{{" + key + "}}", value)
    return prompt


OPENROUTER_MODELS = "https://openrouter.ai/api/v1/models"
OPENROUTER_KEY = "https://openrouter.ai/api/v1/key"


def on_openrouter():
    return "openrouter.ai" in env("ANTHROPIC_BASE_URL")


def claude_code_prices(model):
    """Whether Claude Code's own cost figures can be trusted for this model."""
    return model in PRICES and not on_openrouter() and not env("AGENT_PRICES")


def openrouter_key_usage():
    """Total USD the OpenRouter key has spent so far, or None if unknown."""
    token = env("ANTHROPIC_AUTH_TOKEN")
    if not on_openrouter() or not token:
        return None
    req = urllib.request.Request(OPENROUTER_KEY, headers={"Authorization": f"Bearer {token}"})
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return float(json.load(resp)["data"]["usage"])
    except Exception as e:  # a check only: never fail a step over it
        print(f"could not read OpenRouter key usage: {e}", file=sys.stderr)
        return None


def openrouter_prices(model):
    """The model's prices from OpenRouter, in USD per million tokens.

    OpenRouter gives prices per token as strings. A model without cache
    prices is charged as if a cache write costs 1.25x input and a read 0.1x,
    Anthropic's ratios, so the estimate errs on the high side for writes.
    """
    with urllib.request.urlopen(OPENROUTER_MODELS, timeout=30) as resp:
        models = json.load(resp)["data"]
    for m in models:
        if m.get("id") == model:
            p = m.get("pricing") or {}
            per_m = lambda key: float(p[key]) * 1e6 if p.get(key) not in (None, "") else None
            p_in, p_out = per_m("prompt"), per_m("completion")
            if p_in is None or p_out is None:
                raise SystemExit(f"OpenRouter lists no prices for {model}")
            p_cw = per_m("input_cache_write")
            p_cr = per_m("input_cache_read")
            return (p_in, p_out,
                    p_cw if p_cw is not None else p_in * 1.25,
                    p_cr if p_cr is not None else p_in * 0.1)
    raise SystemExit(f"OpenRouter has no model {model!r}; use a slug from https://openrouter.ai/models")


def prices_for(model):
    if env("AGENT_PRICES"):
        parts = [float(p) for p in env("AGENT_PRICES").split(",")]
        if len(parts) != 4:
            raise SystemExit("AGENT_PRICES needs 4 values: in,out,cache_write,cache_read")
        return tuple(parts)
    if "openrouter.ai" in env("ANTHROPIC_BASE_URL"):
        return openrouter_prices(model)
    if model in PRICES:
        return PRICES[model]
    raise SystemExit(f"no prices for model {model}: set AGENT_PRICES, or the budget cannot be enforced")


def estimate(usage_by_message, prices):
    p_in, p_out, p_cw, p_cr = prices
    total = 0.0
    for u in usage_by_message.values():
        # Gateways can send a token field as null (OpenRouter does for cache
        # fields on models without caching), so treat null as 0.
        n = lambda key: u.get(key) or 0
        total += (n("input_tokens") * p_in
                  + n("output_tokens") * p_out
                  + n("cache_creation_input_tokens") * p_cw
                  + n("cache_read_input_tokens") * p_cr) / 1e6
    return total


def load_cost(path):
    if path.exists():
        return json.loads(path.read_text())
    return {"steps": {}}


def step_budget(step, cost):
    """The budget for this step: its own limit, capped by what the total leaves.

    A step is stopped after the response that passes its budget, so it can
    overshoot by up to one response (well under $1 on Sonnet 5.5). The
    reserve keeps the total under the hard limit even then.
    """
    total = float(env("AGENT_TOTAL_BUDGET_USD", "10"))
    reserve = float(env("AGENT_RESERVE_USD", "1"))
    spent = sum(s.get("cost_usd", 0) for name, s in cost["steps"].items() if name != step)
    own = env(f"AGENT_{step.upper()}_BUDGET_USD", "7" if step == "generate" else str(total))
    return total, max(0.0, min(float(own), total - reserve - spent))


def run_claude_code(root, step, prompt, model, budget, prices, transcript):
    """Run Claude Code headless and stop it at the budget.

    The guard is a running estimate from the token usage in the transcript
    that stops the process when it passes the budget. For a model Claude
    Code can price (see claude_code_prices), its own --max-budget-usd is a
    second guard and its total_cost_usd a floor on the cost. Returns
    (cost_usd, usage, stopped_by_budget, ok, claude_code_cost_usd).
    """
    trust_cc = claude_code_prices(model)
    cmd = [
        "claude", "-p", prompt,
        "--model", model,
        *(["--max-budget-usd", f"{budget:.2f}"] if trust_cc else []),
        "--output-format", "stream-json", "--verbose",
        "--permission-mode", "acceptEdits",
        "--no-session-persistence",
        "--allowedTools", *TOOLS[step],
        "--disallowedTools", *DISALLOWED,
    ]
    child_env = dict(os.environ)
    child_env.setdefault("DISABLE_AUTOUPDATER", "1")
    child_env.setdefault("CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "1")

    usage_by_message = {}
    result = None
    stopped = False
    proc = subprocess.Popen(cmd, cwd=root, env=child_env, stdout=subprocess.PIPE,
                            stdin=subprocess.DEVNULL, text=True, bufsize=1)
    with transcript.open("w") as tx:
        for line in proc.stdout:
            tx.write(line)
            tx.flush()
            try:
                event = json.loads(line)
            except json.JSONDecodeError:
                continue
            if event.get("type") == "assistant":
                msg = event.get("message", {})
                if msg.get("id") and msg.get("usage"):
                    usage_by_message[msg["id"]] = msg["usage"]
            elif event.get("type") == "result":
                result = event
            if not stopped and estimate(usage_by_message, prices) > budget:
                stopped = True
                print(f"{step}: estimated cost passed ${budget:.2f}, stopping the agent", file=sys.stderr)
                proc.send_signal(signal.SIGTERM)
                deadline = time.time() + 15
                while proc.poll() is None and time.time() < deadline:
                    time.sleep(0.5)
                if proc.poll() is None:
                    proc.kill()
    code = proc.wait()

    est = estimate(usage_by_message, prices)
    cost = est
    cc_cost = None
    ok = code == 0 and not stopped
    if result:
        cc_cost = float(result.get("total_cost_usd") or 0)
        if trust_cc:
            cost = max(cc_cost, est)
        subtype = str(result.get("subtype", ""))
        if "budget" in subtype:
            stopped = True
        if result.get("is_error"):
            ok = False
    if cost >= budget * 0.98:
        stopped = True
    totals = {}
    for u in usage_by_message.values():
        for k, v in u.items():
            if isinstance(v, int):
                totals[k] = totals.get(k, 0) + v
    return cost, totals, stopped, ok and not stopped, cc_cost


def main():
    if len(sys.argv) != 3 or sys.argv[1] not in TOOLS:
        print(__doc__, file=sys.stderr)
        return 2
    step, scenario = sys.argv[1], sys.argv[2]
    root = repo_root()
    out = pathlib.Path(env("GWT_OUT") or root / "out" / scenario).resolve()
    (out / "agent").mkdir(parents=True, exist_ok=True)
    cost_path = out / "cost.json"
    cost = load_cost(cost_path)

    agent = env("AGENT", "claude-code")
    if agent != "claude-code":
        raise SystemExit(f"agent {agent} is not implemented in scripts/agent.py")
    model = env("AGENT_MODEL") or env("ANTHROPIC_MODEL") or DEFAULT_MODEL
    prices = prices_for(model)
    total, budget = step_budget(step, cost)

    entry = {"agent": agent, "model": model, "budget_usd": round(budget, 2),
             "prices_usd_per_mtok": dict(zip(("in", "out", "cache_write", "cache_read"),
                                             (round(x, 4) for x in prices)))}
    if budget < 0.25:
        print(f"{step}: only ${budget:.2f} of the ${total:.2f} budget left, not starting", file=sys.stderr)
        entry.update(cost_usd=0.0, stopped_by_budget=True, ok=False)
        code = EXIT_BUDGET
    else:
        prompt = prompt_for(root, step, {
            "SCENARIO": scenario,
            "GROUNDWORK_SHA": groundwork_sha(root, scenario),
            "OUT": str(out),
            "BUDGET_USD": f"{budget:.2f}",
        })
        started = time.time()
        key_before = openrouter_key_usage()
        spent, usage, stopped, ok, cc_cost = run_claude_code(
            root, step, prompt, model, budget, prices, out / "agent" / f"{step}.jsonl")
        entry.update(cost_usd=round(spent, 4), usage=usage, stopped_by_budget=stopped,
                     ok=ok, minutes=round((time.time() - started) / 60, 1))
        if cc_cost is not None:
            entry["claude_code_cost_usd"] = round(cc_cost, 4)
            entry["claude_code_cost_used"] = claude_code_prices(model)
        if key_before is not None:
            time.sleep(10)  # OpenRouter books the last requests with a short delay
            key_after = openrouter_key_usage()
            if key_after is not None:
                entry["openrouter_key_usage_delta_usd"] = round(key_after - key_before, 4)
                print(f"{step}: OpenRouter key usage grew ${key_after - key_before:.2f} "
                      f"(estimate ${spent:.2f}; includes parallel jobs on the same key)")
        code = EXIT_BUDGET if stopped else (0 if ok else 1)

    cost["steps"][step] = entry
    cost["total_budget_usd"] = total
    cost["total_cost_usd"] = round(sum(s.get("cost_usd", 0) for s in cost["steps"].values()), 4)
    cost_path.write_text(json.dumps(cost, indent=2) + "\n")
    if code == EXIT_BUDGET:
        (out / "BUDGET_EXHAUSTED").write_text(f"{step} stopped at ${entry.get('cost_usd', 0):.2f} of ${budget:.2f}\n")
    print(f"{step}: ${entry.get('cost_usd', 0):.2f} of ${budget:.2f}, exit {code}")
    return code


if __name__ == "__main__":
    sys.exit(main())
