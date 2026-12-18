#!/usr/bin/env python3
"""Generate proposal facts from the current repository."""

from __future__ import annotations

import json
import re
import subprocess
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CONFIG = ROOT / "docs/facts.env"
OUTPUT = ROOT / "docs/FACTS.md"
REQUIRED_KEYS = {
    "gemini_model_dev",
    "gemini_model_demo",
    "features_working",
    "features_coming_soon",
    "approval_token_ttl_minutes",
}


def command(*args: str) -> str:
    return subprocess.check_output(args, cwd=ROOT, text=True).strip()


def config() -> dict[str, str]:
    values: dict[str, str] = {}
    for line in CONFIG.read_text().splitlines():
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        key, separator, value = line.partition("=")
        if not separator or not key or not value:
            raise SystemExit(f"konfigurasi fakta tidak valid: {line!r}")
        if key in values:
            raise SystemExit(f"kunci fakta duplikat: {key}")
        values[key] = value
    if set(values) != REQUIRED_KEYS:
        missing = ", ".join(sorted(REQUIRED_KEYS - set(values)))
        extra = ", ".join(sorted(set(values) - REQUIRED_KEYS))
        raise SystemExit(f"kunci konfigurasi fakta salah; kurang: {missing or '-'}; lebih: {extra or '-'}")
    return values


def count_matches(path: Path, pattern: re.Pattern[str]) -> int:
    return sum(len(pattern.findall(file.read_text())) for file in path.rglob("*_test.go"))


def has_pending_commit() -> bool:
    return bool(command("git", "status", "--porcelain", "--untracked-files=all"))


def main() -> None:
    values = config()
    commits = int(command("git", "rev-list", "--count", "HEAD"))
    # `make facts` runs before the slice commit, so include that pending commit in its count.
    if has_pending_commit():
        commits += 1
    go_tests = count_matches(ROOT, re.compile(r"^func\s+Test\w*\s*\(", re.MULTILINE))
    web_tests = sum(
        len(re.findall(r"\btest\s*\(", file.read_text()))
        for file in (ROOT / "web/test").rglob("*.test.mjs")
    )
    demo_cases = len(json.loads((ROOT / "seed/cases.json").read_text()))
    facts = {
        "commit_count": str(commits),
        "go_test_count": str(go_tests),
        "web_test_count": str(web_tests),
        "demo_case_count": str(demo_cases),
        **values,
        "last_updated": datetime.now(timezone.utc).date().isoformat(),
    }
    lines = [
        "# Fakta Proposal",
        "File ini dibuat ulang dengan `make facts`; angka dihitung dari repositori dan fakta tetap dibaca dari `docs/facts.env`.",
        *(f"{key}: {value}" for key, value in facts.items()),
        "",
    ]
    OUTPUT.write_text("\n".join(lines))


if __name__ == "__main__":
    main()
