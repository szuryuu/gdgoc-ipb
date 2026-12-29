#!/usr/bin/env bash
# Kompilasi proposal lengkap dari direktori mana pun tanpa mengubah cwd pemanggil:
# sinkronisasi generated/*.tex, BibTeX, ToC/bookmark, dan cross-reference.
set -euo pipefail
(
  cd "$(dirname "${BASH_SOURCE[0]}")"

  mkdir -p build
  rm -f build/proposal.aux build/proposal.bbl build/proposal.blg build/proposal.log \
        build/proposal.out build/proposal.pdf build/proposal.toc build/proposal.lof \
        build/proposal.lot build/proposal.xdv

  python3 scripts/sync.py
  python3 scripts/export_baseline.py

  if command -v xelatex >/dev/null 2>&1 && command -v bibtex >/dev/null 2>&1; then
    XELATEX=(xelatex)
    BIBTEX=(bibtex)
  else
    DOCKER_RUN=(docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" -w /work -e HOME=/tmp)
    XELATEX=("${DOCKER_RUN[@]}" texlive/texlive:latest xelatex)
    BIBTEX=("${DOCKER_RUN[@]}" texlive/texlive:latest bibtex)
  fi

  run_tex() {
    "${XELATEX[@]}" -jobname=proposal -interaction=nonstopmode -halt-on-error \
      -output-directory=build main.tex > build/proposal-pass.log 2>&1
  }

  run_tex                        # pass 1: .aux, ToC awal, daftar sitasi
  "${BIBTEX[@]}" build/proposal  # .bbl dari ref.bib
  run_tex                        # pass 2: isi daftar pustaka & nomor sitasi
  run_tex                        # pass 3: ToC, bookmark, dan cross-reference final
  cp build/proposal-pass.log build/proposal.log

  echo "Selesai: build/proposal.pdf"
  pdfinfo build/proposal.pdf | grep -E '^(Pages|Page size|File size):' || true
)
