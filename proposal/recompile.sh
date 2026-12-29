#!/usr/bin/env bash
# Kompilasi proposal lengkap dari direktori mana pun tanpa mengubah cwd pemanggil:
# sinkronisasi generated/*.tex, BibTeX, ToC/bookmark, dan cross-reference.
# Gunakan `--docker` untuk menjalankannya di texlive/texlive:latest dengan satu
# bind mount ke folder proposal ini saja.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

if [[ "${1:-}" == "--docker" ]]; then
  exec docker run --rm --user "$(id -u):$(id -g)" \
    -v "$SCRIPT_DIR:/work" -w /work -e HOME=/tmp \
    texlive/texlive:latest bash ./recompile.sh
fi

(
  cd "$SCRIPT_DIR"

  mkdir -p build
  rm -f build/proposal.aux build/proposal.bbl build/proposal.blg build/proposal.log \
        build/proposal.out build/proposal.pdf build/proposal.toc build/proposal.lof \
        build/proposal.lot build/proposal.xdv

  if ! command -v xelatex >/dev/null 2>&1 || ! command -v bibtex >/dev/null 2>&1; then
    echo "xelatex/bibtex tidak ditemukan; jalankan dengan: $0 --docker" >&2
    exit 1
  fi

  # Saat hanya folder proposal yang di-mount di Docker, ../docs/FACTS.md tidak ada:
  # pertahankan generated/facts.tex yang sudah disinkronkan di host.
  if [[ -f ../docs/FACTS.md ]]; then
    python3 scripts/sync.py
  else
    echo "catatan: ../docs/FACTS.md tidak tersedia; memakai generated/facts.tex yang sudah ada"
  fi
  python3 scripts/export_baseline.py

  run_tex() {
    xelatex -jobname=proposal -interaction=nonstopmode -halt-on-error \
      -output-directory=build main.tex > build/proposal-pass.log 2>&1
  }

  run_tex                  # pass 1: .aux, ToC awal, daftar sitasi
  bibtex build/proposal    # .bbl dari ref.bib
  run_tex                  # pass 2: isi daftar pustaka & nomor sitasi
  run_tex                  # pass 3: ToC, bookmark, dan cross-reference final
  cp build/proposal-pass.log build/proposal.log

  echo "Selesai: build/proposal.pdf"
  pdfinfo build/proposal.pdf | grep -E '^(Pages|Page size|File size):' || true
)
