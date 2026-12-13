#!/usr/bin/env python3
"""Hasilkan web/css/tokens.css dari design/tokens.json (satu-satunya sumber nilai visual).

Pakai:
  python3 design/tools/tokens_to_css.py           # tulis web/css/tokens.css
  python3 design/tools/tokens_to_css.py --check   # exit 1 kalau tokens.css tidak sesuai tokens.json,
                                                  # atau app.css memuat warna heks (semua warna harus lewat token)

Isi hasilnya:
  1. variabel kanonik, namanya dari jalur token (--color-neutral-50, --font-ui, --text-md, ...);
  2. nama pendek yang dipakai app.css (--bg, --ink, --blue, ...), semuanya merujuk ke variabel kanonik.
Hanya stdlib Python.
"""
import json
import os
import re
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))
SRC = os.path.join(ROOT, "design", "tokens.json")
OUT = os.path.join(ROOT, "web", "css", "tokens.css")
APP_CSS = os.path.join(ROOT, "web", "css", "app.css")
HEX = re.compile(r"#[0-9A-Fa-f]{3,8}\b")

# Nama pendek (dipakai app.css) -> jalur token. Mengubah pemetaan ini berarti mengubah tampilan.
ALIASES = {
    "bg": "color.neutral.50", "sunk": "color.neutral.100", "surf": "color.neutral.0",
    "line": "color.neutral.200", "n400": "color.neutral.400", "muted": "color.neutral.600",
    "n800": "color.neutral.800", "ink": "color.neutral.900",
    "blue": "color.brand.blue", "blueT": "color.text-on-light.blue", "blueTint": "color.tint.blue",
    "yel": "color.brand.yellow", "yelT": "color.text-on-light.yellow", "yelTint": "color.tint.yellow",
    "grn": "color.brand.green", "grnT": "color.text-on-light.green", "grnTint": "color.tint.green",
    "red": "color.brand.red", "redT": "color.text-on-light.red", "redTint": "color.tint.red",
}
# Tidak dihasilkan: font display hanya untuk poster dan pitch deck, bukan UI aplikasi (AGENTS.md).
SKIP = {"font.display"}
# Awalan variabel kanonik per kelompok token; sisanya memakai jalur apa adanya.
PREFIX = {"size.text": "text", "size.space": "space", "size.radius": "radius", "size.border": "border"}


def flatten(node, path=()):
    """Ambil daun ({"$value": ...}) sebagai (jalur, nilai), urutannya sama dengan berkas."""
    if isinstance(node, dict):
        if "$value" in node:
            yield ".".join(path), node["$value"]
            return
        for k, v in node.items():
            if not k.startswith("$"):
                yield from flatten(v, path + (k,))


def var_name(path):
    for p, short in PREFIX.items():
        if path.startswith(p + "."):
            return f"--{short}-{path[len(p) + 1:].replace('.', '-')}"
    return "--" + path.replace(".", "-")


def render():
    with open(SRC, encoding="utf-8") as f:
        tokens = dict(flatten(json.load(f)))

    def resolve(v):
        if isinstance(v, list):  # daftar font
            return ", ".join(f'"{x}"' if " " in x else x for x in v)
        m = re.fullmatch(r"\{([^}]+)\}", v)
        return resolve(tokens[m.group(1)]) if m else v

    lines = [
        "/* DIHASILKAN dari design/tokens.json oleh design/tools/tokens_to_css.py. Jangan edit tangan. */",
        ":root {",
        "  color-scheme: light;",
        "",
        "  /* token kanonik */",
    ]
    for path, val in tokens.items():
        if path in SKIP or path.startswith("semantic."):
            continue  # semantic.* hanya alias dari neutral/brand; app.css memakai nama pendek di bawah
        lines.append(f"  {var_name(path)}: {resolve(val)};")
    lines += ["", "  /* nama pendek untuk app.css */"]
    for short, path in ALIASES.items():
        if path not in tokens:
            sys.exit(f"alias --{short} merujuk token yang tidak ada: {path}")
        lines.append(f"  --{short}: var({var_name(path)});")
    lines += ["}", ""]
    return "\n".join(lines)


def main():
    css = render()
    if "--check" in sys.argv:
        cur = open(OUT, encoding="utf-8").read() if os.path.exists(OUT) else ""
        if cur != css:
            sys.exit("web/css/tokens.css tidak sesuai design/tokens.json; jalankan: make tokens")
        bad = [(n, m) for n, line in enumerate(open(APP_CSS, encoding="utf-8"), 1) for m in HEX.findall(line)]
        if bad:
            sys.exit("app.css memuat warna heks di luar token: " + ", ".join(f"baris {n} {m}" for n, m in bad))
        print("tokens.css sesuai tokens.json; app.css tanpa warna heks")
        return
    with open(OUT, "w", encoding="utf-8") as f:
        f.write(css)
    print("ditulis", os.path.relpath(OUT, ROOT))


if __name__ == "__main__":
    main()
