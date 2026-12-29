TEXLIVE_IMAGE ?= texlive/texlive:latest
LIBREOFFICE_IMAGE ?= linuxserver/libreoffice:latest
DOCKER_RUN = docker run --rm --user "$$(id -u):$$(id -g)" -v "$$(pwd):/work" -w /work
TEX = $(DOCKER_RUN) -e HOME=/tmp $(TEXLIVE_IMAGE)
LIBREOFFICE = docker run --rm --user 0 -e HOME=/tmp -v "$$(pwd):/work" -w /work --entrypoint libreoffice $(LIBREOFFICE_IMAGE)

.PHONY: pdf sync check final clean cover

pdf: sync
	mkdir -p build
	$(TEX) sh -lc 'xelatex -jobname=proposal -interaction=nonstopmode -halt-on-error -output-directory=build main.tex && bibtex build/proposal && xelatex -jobname=proposal -interaction=nonstopmode -halt-on-error -output-directory=build main.tex && xelatex -jobname=proposal -interaction=nonstopmode -halt-on-error -output-directory=build main.tex'

sync:
	python3 scripts/sync.py
	python3 scripts/export_baseline.py

check: pdf
	python3 scripts/check.py --pdf build/proposal.pdf

cover:
	mkdir -p build
	$(LIBREOFFICE) --headless --convert-to pdf --outdir /work/build /work/source/source-proposal.docx
	$(TEX) sh -lc 'xelatex -interaction=nonstopmode -halt-on-error -output-directory=build cover.tex && xelatex -interaction=nonstopmode -halt-on-error -output-directory=build cover.tex'

final: cover check
	$(TEX) sh -lc 'xelatex -interaction=nonstopmode -halt-on-error -output-directory=build final.tex && xelatex -interaction=nonstopmode -halt-on-error -output-directory=build final.tex'
	python3 scripts/metadata.py --copy build/final.pdf dist

clean:
	rm -rf build dist
	rm -f generated/facts.tex generated/screens.tex
	rm -f figures/screens/*.png
