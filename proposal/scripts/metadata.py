#!/usr/bin/env python3
"""Read the team and chair macros from meta.tex for the final PDF filename."""
from __future__ import annotations

import argparse
import re
import shutil
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def macro(name: str) -> str:
    text = (ROOT / "meta.tex").read_text(encoding="utf-8")
    match = re.search(rf"\\newcommand\{{\\{re.escape(name)}\}}\{{(.+)\}}", text)
    if not match:
        raise ValueError(f"macro \\{name} tidak ditemukan di meta.tex")
    value = match.group(1).strip()
    detokenized = re.fullmatch(r"(?:\\texttt\{)?\\detokenize\{(.+)\}(?:\})?", value)
    return detokenized.group(1) if detokenized else value


def safe_component(value: str) -> str:
    if not value or any(char in value for char in "/\\\0"):
        raise ValueError(f"nilai nama berkas tidak aman: {value!r}")
    return value


def filename() -> str:
    return f"SoftDev_{safe_component(macro('tim'))}_{safe_component(macro('ketua'))}_Proposal.pdf"


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--filename", action="store_true")
    parser.add_argument("--copy", nargs=2, metavar=("SOURCE_PDF", "DIST_DIR"))
    args = parser.parse_args()
    name = filename()
    if args.filename:
        print(name)
    if args.copy:
        source, destination = map(Path, args.copy)
        destination.mkdir(parents=True, exist_ok=True)
        output = destination / name
        shutil.copy2(source, output)
        print(output)


if __name__ == "__main__":
    main()
