#!/usr/bin/env python3
"""Create the Markdown migration baseline used for word-count fidelity checks."""
from __future__ import annotations

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SECTIONS = {
    "a-latar-belakang": "a-latar-belakang.tex",
    "b-solusi": "b-solusi.tex",
    "c-rancangan-teknis": "c-rancangan-teknis.tex",
    "d-rencana-pengerjaan": "d-rencana-pengerjaan.tex",
    "f-dampak": "f-dampak.tex",
    "g-kesimpulan": "g-kesimpulan.tex",
}


def plain(tex: str) -> str:
    facts_path = ROOT / "generated" / "facts.tex"
    if facts_path.exists():
        for macro, value in re.findall(r"\\newcommand\{\\(fact[A-Za-z]+)\}\{([^{}]+)\}", facts_path.read_text(encoding="utf-8")):
            tex = tex.replace(f"\\{macro}{{}}", value).replace(f"\\{macro}", value)
    tex = re.sub(r"\\proposalSection\{[^{}]+\}\{([^{}]+)\}", r"# \1", tex)
    tex = re.sub(r"\\subsection\*?\{([^{}]+)\}", r"## \1", tex)
    tex = re.sub(r"\\caption\{([^{}]+)\}", r"Gambar: \1", tex)
    tex = re.sub(r"\\cite\{[^{}]+\}", "", tex)
    tex = re.sub(r"\\includegraphics\[[^\]]*\]\{[^{}]+\}", "", tex)
    tex = re.sub(r"\\begin\{[^{}]+\}(?:\{[^{}]+\})?", "", tex)
    tex = re.sub(r"\\end\{[^{}]+\}", "", tex)
    tex = tex.replace(r"\produk{}", "<app-name>")
    tex = tex.replace(r"\produk", "<app-name>")
    tex = re.sub(r"\\fact[A-Za-z]+\{\}", "FAKTA", tex)
    tex = re.sub(r"\\fact[A-Za-z]+", "FAKTA", tex)
    for _ in range(4):
        tex = re.sub(r"\\(?:texttt|textit|textbf|raggedright|arraybackslash)\{([^{}]*)\}", r"\1", tex)
    tex = tex.replace(r"\toprule", "").replace(r"\midrule", "").replace(r"\bottomrule", "")
    tex = tex.replace(r"\leq", "<=").replace(r"\_", "_")
    tex = tex.replace("&", " | ").replace(r"\\", "\n")
    tex = tex.replace("--", "-").replace("---", "-")
    tex = re.sub(r"\\[A-Za-z]+(?:\[[^\]]*\])?", "", tex)
    tex = tex.replace("{", "").replace("}", "")
    tex = tex.replace("[htbp]", "")
    tex = re.sub(r">p[0-9.]+|>X", "", tex)
    tex = re.sub(r"[ \t]+", " ", tex)
    tex = re.sub(r" *\n *", "\n", tex)
    tex = re.sub(r"\n{3,}", "\n\n", tex)
    return tex.strip() + "\n"


def main() -> None:
    target = ROOT / "source" / "sections"
    target.mkdir(parents=True, exist_ok=True)
    for stem, filename in SECTIONS.items():
        source = ROOT / "sections" / filename
        output = target / f"{stem}.md"
        output.write_text(plain(source.read_text(encoding="utf-8")), encoding="utf-8")
        print(output.relative_to(ROOT))


if __name__ == "__main__":
    main()
