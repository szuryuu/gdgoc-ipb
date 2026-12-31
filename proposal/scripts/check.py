#!/usr/bin/env python3
"""Check the guidebook constraints against the compiled proposal PDF."""
from __future__ import annotations

import argparse
import re
import subprocess
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SECTION_ORDER = (
    ("a", "a-latar-belakang", "a-start"),
    ("b", "b-solusi", "b-start"),
    ("c", "c-rancangan-teknis", "c-start"),
    ("d", "d-rencana-pengerjaan", "d-start"),
    ("f", "f-dampak", "f-start"),
    ("g", "g-kesimpulan", "g-start"),
)
WORD_RE = re.compile(r"[\wÀ-ÖØ-öø-ÿ]+", re.UNICODE)


def run(*args: str) -> str:
    return subprocess.run(args, check=True, text=True, capture_output=True).stdout


def destination_pages(pdf: Path) -> dict[str, tuple[int, float]]:
    pages: dict[str, tuple[int, float]] = {}
    for line in run("pdfinfo", "-dests", str(pdf)).splitlines():
        match = re.match(r'\s*(\d+)\s+\[\s*XYZ\s+[-\d.]+\s+([-\d.]+)\s+null\s*\]\s+"([^"]+)"', line)
        if not match:
            continue
        page, y_from_bottom, name = int(match.group(1)), float(match.group(2)), match.group(3)
        pages[name.split(".", 1)[0]] = (page, y_from_bottom)
    return pages


def pdf_page_count(pdf: Path) -> int:
    match = re.search(r"^Pages:\s+(\d+)", run("pdfinfo", str(pdf)), re.MULTILINE)
    if not match:
        raise ValueError("pdfinfo tidak mengeluarkan jumlah halaman")
    return int(match.group(1))


def require_destinations(pdf: Path) -> dict[str, tuple[int, float]]:
    pages = destination_pages(pdf)
    required = {"body-start", "references-start", "appendix-start"}
    required.update(label for _, _, label in SECTION_ORDER)
    missing = required - pages.keys()
    if missing:
        raise ValueError(f"label PDF tidak ditemukan: {', '.join(sorted(missing))}")
    return pages


def check_pages(pdf: Path, errors: list[str]) -> dict[str, int]:
    destinations = require_destinations(pdf)
    total = pdf_page_count(pdf)
    body = destinations["references-start"][0] - destinations["body-start"][0]
    references = destinations["appendix-start"][0] - destinations["references-start"][0]
    appendix = total - destinations["appendix-start"][0] + 1
    if body > 10:
        errors.append(f"isi B--G {body} halaman; maksimum 10")
    if references > 1:
        errors.append(f"daftar pustaka {references} halaman; maksimum 1")
    if appendix > 5:
        errors.append(f"lampiran {appendix} halaman; maksimum 5")
    return {"body": body, "references": references, "appendix": appendix, "total": total, **{key: value[0] for key, value in destinations.items()}}


def check_a4_and_margins(pdf: Path, errors: list[str]) -> tuple[float, float, tuple[float, float, float, float]]:
    info = run("pdfinfo", str(pdf))
    size = re.search(r"^Page size:\s+([\d.]+) x ([\d.]+) pts", info, re.MULTILINE)
    if not size:
        raise ValueError("ukuran kertas tidak ditemukan")
    width, height = map(float, size.groups())
    if abs(width - 595.28) > 0.5 or abs(height - 841.89) > 0.5:
        errors.append(f"ukuran PDF {width:.2f} x {height:.2f} pt; bukan A4")

    xml = run("pdftotext", "-bbox", str(pdf), "-")
    root = ET.fromstring(xml)
    words = [element for element in root.iter() if element.tag.rsplit("}", 1)[-1] == "word"]
    if not words:
        errors.append("tidak ada teks PDF untuk mengukur margin")
        return width, height, (0, 0, 0, 0)
    left = min(float(word.attrib["xMin"]) for word in words)
    right = max(float(word.attrib["xMax"]) for word in words)
    top = min(float(word.attrib["yMin"]) for word in words)
    bottom = max(float(word.attrib["yMax"]) for word in words)
    expected_left, expected_top = 4 / 2.54 * 72, 3 / 2.54 * 72
    expected_right, expected_bottom = width - 3 / 2.54 * 72, height - 3 / 2.54 * 72
    # Glyph bounding boxes extend slightly beyond their baseline; 3 pt is about 1 mm.
    tolerance = 3.0
    if left < expected_left - tolerance:
        errors.append(f"teks melewati margin kiri: {left:.2f} pt < {expected_left:.2f} pt")
    if top < expected_top - tolerance:
        errors.append(f"teks melewati margin atas: {top:.2f} pt < {expected_top:.2f} pt")
    if right > expected_right + tolerance:
        errors.append(f"teks melewati margin kanan: {right:.2f} pt > {expected_right:.2f} pt")
    if bottom > expected_bottom + tolerance:
        errors.append(f"teks melewati margin bawah: {bottom:.2f} pt > {expected_bottom:.2f} pt")
    return width, height, (left, top, right, bottom)


def check_code_blocks(errors: list[str]) -> None:
    for tex in sorted((ROOT / "sections").glob("*.tex")):
        content = tex.read_text(encoding="utf-8")
        for index, block in enumerate(re.findall(r"\\begin\{lstlisting\}(.*?)\\end\{lstlisting\}", content, re.DOTALL), 1):
            lines = len(block.strip("\n").splitlines())
            if lines > 10:
                errors.append(f"{tex.relative_to(ROOT)} blok kode {index}: {lines} baris; maksimum 10")
            if tex.name != "lampiran.tex":
                errors.append(f"{tex.relative_to(ROOT)} memuat blok kode di luar Lampiran")


def check_placeholders_and_references(errors: list[str]) -> None:
    tex_files = [ROOT / "main.tex", *(ROOT / "sections").glob("*.tex"), ROOT / "generated" / "facts.tex", ROOT / "generated" / "screens.tex"]
    for path in tex_files:
        if not path.exists():
            errors.append(f"berkas wajib hilang: {path.relative_to(ROOT)}")
            continue
        content = path.read_text(encoding="utf-8")
        for token in ("[FACT?]", "TODO", "??"):
            if token in content:
                errors.append(f"placeholder {token!r} tersisa di {path.relative_to(ROOT)}")
    log = ROOT / "build" / "proposal.log"
    if log.exists() and re.search(r"undefined (references|citations)|Reference .+ undefined", log.read_text(encoding="utf-8", errors="replace"), re.IGNORECASE):
        errors.append("referensi atau sitasi LaTeX belum terdefinisi")


def check_name_macros(errors: list[str]) -> None:
    forbidden = ("SaksiRetur", "Air Kampus Enjoyer")
    for path in [ROOT / "main.tex", *(ROOT / "sections").glob("*.tex")]:
        content = path.read_text(encoding="utf-8")
        for value in forbidden:
            if value in content:
                errors.append(f"nama langsung {value!r} ditemukan di {path.relative_to(ROOT)}; gunakan macro meta.tex")


def check_screenshots(errors: list[str]) -> int:
    count = len(list((ROOT / "figures" / "screens").glob("*.png")))
    if not 3 <= count <= 6:
        errors.append(f"tangkapan layar aplikasi {count}; guidebook mewajibkan 3--6")
    return count


def words(text: str) -> int:
    text = re.sub(r"\[\d+(?:,\s*\d+)*\]", "", text)
    text = re.sub(r"\b(?:Figure|Table)\s+\d+:", "", text)
    # pdftotext emits a whitespace after words hyphenated at the rendered line end.
    text = re.sub(r"([A-Za-zÀ-ÖØ-öø-ÿ]+)-\s+([a-zà-öø-ÿ]+)", r"\1\2", text)
    # LaTeX prints automatic section numbering before the number embedded in the source title.
    text = re.sub(r"\b\d+(?:\.\d+)?\s+(?=\d+(?:\.\d+)?\s+)", "", text)
    return len(WORD_RE.findall(text))


def pdf_words(pdf: Path) -> list[tuple[int, float, str]]:
    root = ET.fromstring(run("pdftotext", "-bbox", str(pdf), "-"))
    result: list[tuple[int, float, str]] = []
    page_number = 0
    for element in root.iter():
        if element.tag.rsplit("}", 1)[-1] != "page":
            continue
        page_number += 1
        for word in element.iter():
            if word.tag.rsplit("}", 1)[-1] == "word" and word.text:
                result.append((page_number, float(word.attrib["yMin"]), word.text))
    return result


def word_counts(pdf: Path, errors: list[str]) -> list[tuple[str, int, int, float, str]]:
    destinations = require_destinations(pdf)
    document_words = pdf_words(pdf)
    page_height = 841.89
    starts = [(key, stem, destinations[label]) for key, stem, label in SECTION_ORDER]
    reference_start = destinations["references-start"]
    rows: list[tuple[str, int, int, float, str]] = []
    for index, (key, stem, start) in enumerate(starts):
        end = starts[index + 1][2] if index + 1 < len(starts) else reference_start
        start_page, start_y = start[0], page_height - start[1] - 40
        end_page, end_y = end[0], page_height - end[1] - 40
        extracted = " ".join(
            text for page, y, text in document_words
            if (page > start_page or (page == start_page and y >= start_y))
            and (page < end_page or (page == end_page and y < end_y))
        )
        baseline_path = ROOT / "source" / "sections" / f"{stem}.md"
        if not baseline_path.exists():
            errors.append(f"baseline kata tidak ada: {baseline_path.relative_to(ROOT)}")
            continue
        source_count, extracted_count = words(baseline_path.read_text(encoding="utf-8")), words(extracted)
        delta = abs(extracted_count - source_count) / max(source_count, 1) * 100
        status = "OK" if delta < 3 else "FAIL"
        if status == "FAIL":
            errors.append(f"selisih kata bagian {key.upper()} {delta:.2f}% (batas < 3%)")
        rows.append((key.upper(), source_count, extracted_count, delta, status))
    report = ["# Perbandingan jumlah kata", "", "| Bagian | Source | PDF | Selisih | Status |", "| --- | ---: | ---: | ---: | --- |"]
    report.extend(f"| {key} | {source} | {extracted_words} | {delta:.2f}% | {status} |" for key, source, extracted_words, delta, status in rows)
    (ROOT / "build" / "word-counts.md").write_text("\n".join(report) + "\n", encoding="utf-8")
    return rows


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--pdf", type=Path, required=True)
    args = parser.parse_args()
    pdf = args.pdf.resolve()
    if not pdf.exists():
        raise SystemExit(f"PDF tidak ada: {pdf}")

    errors: list[str] = []
    pages = check_pages(pdf, errors)
    width, height, bounds = check_a4_and_margins(pdf, errors)
    check_code_blocks(errors)
    check_placeholders_and_references(errors)
    check_name_macros(errors)
    screenshot_count = check_screenshots(errors)
    rows = word_counts(pdf, errors)

    print(f"PDF: {pdf}")
    print(f"Halaman: isi {pages['body']}, pustaka {pages['references']}, lampiran {pages['appendix']}, total {pages['total']}")
    print(f"A4: {width:.2f} x {height:.2f} pt")
    print("Batas teks (pt): kiri %.2f, atas %.2f, kanan %.2f, bawah %.2f" % bounds)
    print(f"Tangkapan layar: {screenshot_count}")
    for key, source, pdf_words, delta, status in rows:
        print(f"Kata {key}: source={source}, pdf={pdf_words}, selisih={delta:.2f}% ({status})")
    print(f"Tabel kata: {ROOT / 'build' / 'word-counts.md'}")
    if errors:
        print("\nCHECK GAGAL:", file=sys.stderr)
        for error in errors:
            print(f"- {error}", file=sys.stderr)
        raise SystemExit(1)
    print("CHECK LULUS")


if __name__ == "__main__":
    main()
