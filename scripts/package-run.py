#!/usr/bin/env python3
"""Package one run into out/<date>-<scenario>-<groundwork>.zip.

Usage: scripts/package-run.py <scenario>

The zip holds the generated service code (cmd/, internal/, go.mod and go.sum
as the run left them, without built binaries) under code/, and the run's
output directory (checks.md, results.json, report.md, logs, agent
transcripts, cost.json) under out/. It prints the zip's path.

The zip is the only place a run's output is kept; nothing in it is committed.
The output directory is $OUT, default out/<scenario>. The groundwork commit
in the name is $GROUNDWORK_SHA when set, else the last part of the
pseudo-version in the scenario's go.mod.
"""

import datetime
import os
import pathlib
import subprocess
import sys
import zipfile


def groundwork_commit(go_mod: pathlib.Path) -> str:
    sha = os.environ.get("GROUNDWORK_SHA", "")
    if not sha and go_mod.exists():
        for line in go_mod.read_text().splitlines():
            fields = line.replace("require ", "").split()
            if len(fields) >= 2 and fields[0] == "github.com/Izmno/groundwork":
                sha = fields[1].rsplit("-", 1)[-1]
                break
    return sha[:7] or "unknown"


def add_tree(zf: zipfile.ZipFile, src: pathlib.Path, dest: str) -> None:
    if src.is_file():
        zf.write(src, dest)
        return
    for path in sorted(src.rglob("*")):
        rel = path.relative_to(src)
        if "bin" in rel.parts or not path.is_file():
            continue
        zf.write(path, f"{dest}/{rel.as_posix()}")


def main() -> int:
    if len(sys.argv) != 2:
        print(__doc__, file=sys.stderr)
        return 2
    scenario = sys.argv[1]
    root = pathlib.Path(
        subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True).strip()
    )
    sdir = root / "scenarios" / scenario
    if not sdir.is_dir():
        print(f"no scenario {sdir}", file=sys.stderr)
        return 1
    out = pathlib.Path(os.environ.get("OUT") or root / "out" / scenario)

    date = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%d")
    name = f"{date}-{scenario}-{groundwork_commit(sdir / 'go.mod')}"
    zip_path = root / "out" / f"{name}.zip"
    zip_path.parent.mkdir(parents=True, exist_ok=True)

    with zipfile.ZipFile(zip_path, "w", zipfile.ZIP_DEFLATED) as zf:
        for part in ("cmd", "internal", "go.mod", "go.sum"):
            if (sdir / part).exists():
                add_tree(zf, sdir / part, f"{name}/code/{part}")
        if out.is_dir():
            add_tree(zf, out, f"{name}/out")
    print(zip_path)
    return 0


if __name__ == "__main__":
    sys.exit(main())
