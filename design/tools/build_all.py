#!/usr/bin/env python3
"""Bangun ulang seluruh rantai desain, berurutan (tiap tahap memakai berkas tahap sebelumnya sebagai --in):
components -> components-returjaga -> screen-test -> screens -> kondisi (v4) -> proses (v5).  Pakai:  python3 design/tools/build_all.py [s1 s2 s3 s3v ...]"""
import os, subprocess, sys
here = os.path.dirname(os.path.abspath(__file__))
py = sys.executable
for g in ["gen_components.py", "gen_returjaga.py", "gen_screen_test.py"]:
    subprocess.run([py, os.path.join(here, g)], check=True)
subprocess.run([py, os.path.join(here, "gen_screens.py"), *sys.argv[1:]], check=True)
if not sys.argv[1:]:   # layar kondisi v4 (Batch A, B, C): hanya saat bangun penuh
    subprocess.run([py, os.path.join(here, "gen_kondisi.py")], check=True)
    subprocess.run([py, os.path.join(here, "gen_proses.py")], check=True)
