#!/usr/bin/env python3
"""Bangun design/_scratch/screen-test.json (--in components.figcraft): layar uji yang memakai INSTANCE Button dan
StatusBadge. Perbaikan #1: tata letak auto layout vertikal, jadi teks Sub (3 baris) tidak bisa menimpa
caption di bawahnya. Jalankan setelah gen_components.py."""
import os, subprocess, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fcb import Builder
from dsl import *

SCRATCH = os.path.join(DESIGN, "_scratch")  # keluaran uji tidak boleh mengotori akar design/
os.makedirs(SCRATCH, exist_ok=True)
b = Builder(os.path.join(DESIGN, "components.figcraft"), os.path.join(DESIGN, ".build", "gt"))
comps = b.components()
b.do("page.add", {"name": "Screen Test"})
b.do("page.setBackground", {"color": C["n50"]})
spec = F("Screen Test", [
    T("Title", "Pratinjau Rencana", TEXT["lg"], W_SEMI, C["n900"]),
    T("Sub", "Layar uji: semua tombol dan badge di halaman ini adalah instance komponen dari components.figcraft. Varian dipilih lewat properti, bukan digambar ulang.",
      TEXT["sm"], W_REG, C["n600"], wrap=True),
    T("CaptionBadge", "StatusBadge — properti Status", TEXT["xs"], W_SEMI, C["n600"]),
    F("Badges", layout="horizontal", gap=SP["2"], crossGap=SP["2"], wrap=True, w=342, h=56, sh="fill", sv="hug"),
    T("CaptionButton", "Button — properti State", TEXT["xs"], W_SEMI, C["n600"]),
    F("Buttons", layout="horizontal", gap=SP["3"], crossGap=SP["3"], wrap=True, w=342, h=108, sh="fill", sv="hug"),
    T("Note", "Cek: components.figcraft mencatat 4 instance Button dan 5 instance StatusBadge setelah skrip ini dijalankan.", TEXT["xs"], W_REG, C["n600"], wrap=True)],
    layout="vertical", gap=SP["4"], pad=SP["6"], fill=C["n50"], stroke=C["n200"], w=390, h=844, sh="fixed", sv="fixed", x=0, y=0)
res = b.create(spec); m = idmap(spec, res)
def put(name, parent, props):
    i = b.do("instance.create", {"component": comps[name], "parent": parent})["id"]
    b.do("instance.setProperties", {"ids": [i], "properties": props})
for st, label in [("Running", "Berjalan"), ("Pending", "Menunggu"), ("Approved", "Disetujui"), ("Rejected", "Ditolak"), ("Failed", "Gagal")]:
    put("StatusBadge", one(m, "Badges"), {"Status": st, "Label": label})
for st, label in [("Primary", "Simpan"), ("Approve", "Setujui"), ("Reject", "Tolak"), ("Neutral", "Ubah")]:
    put("Button", one(m, "Buttons"), {"State": st, "Label": label})
b.do("select.none", {})
n = b.finish(os.path.join(SCRATCH, "screen-test.json"), os.path.join(SCRATCH, "screen-test.figcraft"))
b.cleanup()
print(f"screen-test.json: {n} langkah, verifikasi run penuh OK")
subprocess.run(["figcraft-cli", "render", os.path.join(SCRATCH, "screen-test.figcraft"), "-o", os.path.join(SCRATCH, "screen-test.png"),
                "--page", "Screen Test", "--scale", "2"], check=True)
