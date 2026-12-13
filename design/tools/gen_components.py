#!/usr/bin/env python3
"""Bangun design/components.json -> components.figcraft -> components.png  (Button, StatusBadge, StepItem,
ApprovalPanel, LogEntry, TextInput, Card). Perbaikan §3 prompt ReturJaga:
  2 LogEntry: waktu tidak lagi pindah baris (hug, tanpa lebar tetap)
  3 semua frame anak transparan (fill none)
  4 ikon peringatan dibaca dari assets/icons/lucide/triangle-alert.svg
  5 tombol utama ApprovalPanel memakai kata kerja spesifik, tombol berupa instance Button
  6 sapaan "kamu"
Tambahan teknis: Button/StatusBadge lebar hug (teks bisa diganti per instance tanpa terpotong),
property teks (Label dst.) supaya layar cukup instance.create + instance.setProperties.
Jalankan:  python3 design/tools/gen_components.py
"""
import os, subprocess, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fcb import Builder
from dsl import *
from comp import *

OUT = os.path.join(DESIGN, "components.json")
b = Builder(None, os.path.join(DESIGN, ".build", "gc"))

# latar dibuat dulu supaya berada di belakang; tingginya disesuaikan di akhir
bg = b.create(F("Background", w=1440, h=4000, sh="fixed", sv="fixed", fill=C["n50"], x=0, y=0))["id"]
b.create(T("Title", "Komponen Dasar", TEXT["xl"], W_SEMI, C["n900"], x=64, y=48))
b.create(T("Sub", "Tech League SoftDev — komponen UI, semua nilai dari design/tokens.json", TEXT["sm"], W_REG, C["n600"], x=64, y=84))
y = 136


def section(label, caption):
    global y
    b.create(T("SectionTitle", label, TEXT["sm"], W_SEMI, C["n800"], x=64, y=y))
    b.create(T("SectionCaption", caption, TEXT["xs"], W_REG, C["n600"], x=240, y=y + 2))
    y += 32


def advance(node_id, gap=40):
    global y
    y += size_of(b, node_id)[1] + gap


# ================= Button =================
section("Button", "State · 5 varian · tinggi 48 · pill · lebar mengikuti teks · property Label · Danger (v4): hanya untuk aksi destruktif di Modal Bahaya")
def btn(label, fill, stroke, tfill):
    return F("Button", [T("Label", label, TEXT["md"], W_SEMI, tfill)], layout="horizontal", main="center", cross="center",
             pad=[0, 24, 0, 24], fill=fill, stroke=stroke, radius=R["pill"], w=132, h=48, sh="hug", sv="fixed", kind="component")
btn_set, _, _ = make_set(b, "Button", "State", [
    ("Primary", btn("Simpan", C["blue"], None, C["n0"])),
    ("Approve", btn("Setujui", C["green"], None, C["n0"])),
    ("Reject", btn("Tolak", C["n0"], C["red"], C["tol_red"])),
    ("Neutral", btn("Ubah", C["n0"], C["n200"], C["n800"])),
    ("Danger", btn("Putus koneksi", C["red"], None, C["n0"])),
], 64, y, text_props={"Label": ("Simpan", "Label")})
advance(btn_set)

# ================= StatusBadge =================
section("StatusBadge", "Status · 6 varian (Neutral, v4: Kedaluwarsa dan Dibatalkan) · pill · tint + text-on-light · lebar mengikuti teks · property Label")
def badge(label, tint, tol):
    return F("StatusBadge", [T("Label", label, TEXT["xs"], W_SEMI, tol)], layout="horizontal", main="center", cross="center",
             pad=[0, 12, 0, 12], fill=tint, radius=R["pill"], w=84, h=24, sh="hug", sv="fixed", kind="component")
badge_set, _, _ = make_set(b, "StatusBadge", "Status", [
    ("Running", badge("Berjalan", C["tint_blue"], C["tol_blue"])),
    ("Pending", badge("Menunggu", C["tint_yellow"], C["tol_yellow"])),
    ("Approved", badge("Disetujui", C["tint_green"], C["tol_green"])),
    ("Rejected", badge("Ditolak", C["tint_red"], C["tol_red"])),
    ("Failed", badge("Gagal", C["tint_red"], C["tol_red"])),
    ("Neutral", badge("Kedaluwarsa", C["n100"], C["n800"])),
], 64, y, text_props={"Label": ("Berjalan", "Label")})
advance(badge_set)

# ================= StepItem =================
section("StepItem", "Status · 4 varian · nomor, judul, tool (mono), StatusBadge · property Nomor, Judul, Tool")
def step(num, title, tool, tint, tol):
    circle = F("Nomor", [T("NomorTeks", num, TEXT["xs"], W_SEMI, tol)], layout="horizontal", main="center", cross="center",
               fill=tint, radius=R["pill"], w=24, h=24, sh="fixed", sv="fixed")
    body = F("Body", [T("Judul", title, TEXT["sm"], W_SEMI, C["n900"]), T("Tool", tool, TEXT["sm"], W_REG, C["n600"], mono=True)],
             layout="vertical", gap=SP["1"], sh="fill", sv="hug")
    return F("StepItem", [circle, body], layout="horizontal", gap=SP["3"], pad=SP["4"], cross="center", fill=C["n0"],
             stroke=C["n200"], radius=R["md"], w=300, h=76, sh="fixed", sv="hug", kind="component")
step_defs = [
    ("Running", "1", "Baca aturan desain", "file.read", C["tint_blue"], C["tol_blue"], "Running", "Berjalan"),
    ("Waiting", "2", "Ubah tokens.json", "file.write", C["tint_yellow"], C["tol_yellow"], "Pending", "Menunggu"),
    ("Done", "3", "Render pratinjau", "figcraft.render", C["tint_green"], C["tol_green"], "Approved", "Selesai"),
    ("Failed", "4", "Kirim perubahan", "git.push", C["tint_red"], C["tol_red"], "Failed", "Gagal"),
]
step_set, step_ids, step_maps = make_set(b, "StepItem", "Status",
    [(v, step(n, t, tl, ti, to)) for v, n, t, tl, ti, to, _, _ in step_defs], 64, y,
    text_props={"Nomor": ("1", "NomorTeks"), "Judul": ("Baca aturan desain", "Judul"), "Tool": ("file.read", "Tool")})
for (v, *_rest, bstate, blabel), vid in zip(step_defs, step_ids):
    inst = b.do("instance.create", {"component": badge_set, "parent": vid})["id"]
    b.do("instance.setProperties", {"ids": [inst], "properties": {"Status": bstate, "Label": blabel}})
advance(step_set)

# ================= ApprovalPanel =================
section("ApprovalPanel", "1 komponen · tint.yellow · aksi, target, ringkasan, bisa/tidak bisa ditarik kembali, 3 tombol (instance Button)")
header = F("Header", [icon("triangle-alert", C["tol_yellow"]), T("Action", "Butuh persetujuan kamu", TEXT["sm"], W_SEMI, C["n900"])],
           layout="horizontal", gap=SP["2"], cross="center", sh="fill", sv="hug")
target = F("Target", [T("TargetLabel", "Target", TEXT["xs"], W_REG, C["n600"]),
                      T("TargetValue", "design/tokens.json", TEXT["sm"], W_REG, C["n900"], mono=True)],
           layout="vertical", gap=SP["1"], sh="fill", sv="hug")
summary = F("Summary", [T("SummaryLabel", "Perubahan", TEXT["xs"], W_REG, C["n600"]),
                        T("SummaryBody", "Menambah 12 token warna ke color.brand. File cadangan dibuat otomatis.", TEXT["sm"], W_REG, C["n800"], wrap=True)],
            layout="vertical", gap=SP["1"], sh="fill", sv="hug")
status = T("CancelStatus", "Tidak bisa ditarik kembali", TEXT["xs"], W_SEMI, C["tol_red"])
actions = F("ActionsRow", layout="horizontal", gap=SP["3"], sh="fill", sv="hug", cross="center")
panel_spec = F("ApprovalPanel", [header, target, summary, status, actions], layout="vertical", gap=SP["3"], pad=SP["4"],
               fill=C["tint_yellow"], radius=R["md"], w=520, h=240, sh="fixed", sv="hug", kind="component")
panel_id, pm = make_component(b, panel_spec, 64, y)
for state, label in [("Approve", "Tulis perubahan"), ("Neutral", "Ubah dulu"), ("Reject", "Batal")]:
    i = b.do("instance.create", {"component": btn_set, "parent": one(pm, "ActionsRow")})["id"]
    b.do("instance.setProperties", {"ids": [i], "properties": {"State": state, "Label": label}})
advance(panel_id)

# ================= LogEntry =================
section("LogEntry", "State · 2 varian · semua mono · error tampil apa adanya")
def log(tstamp, tool, inp, result, rcol, dur):
    row1 = F("Row1", [T("Time", tstamp, TEXT["sm"], W_REG, C["n400"], mono=True), T("ToolName", tool, TEXT["sm"], W_SEMI, C["n900"], mono=True)],
             layout="horizontal", gap=SP["2"], cross="center", sh="fill", sv="hug")
    return F("LogEntry", [row1, T("Input", inp, TEXT["sm"], W_REG, C["n600"], mono=True, wrap=True),
                          T("Result", result, TEXT["sm"], W_REG, rcol, mono=True, wrap=True),
                          T("Duration", dur, TEXT["sm"], W_REG, C["n400"], mono=True)],
             layout="vertical", gap=SP["2"], pad=SP["3"], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=380, h=114, sh="fixed", sv="hug", kind="component")
log_set, _, _ = make_set(b, "LogEntry", "State", [
    ("Ok", log("14:02:11", "file.write", "path: src/app.ts · baris: 12", "ok — file tertulis (2,1 KB)", C["tol_green"], "durasi 340 ms")),
    ("Error", log("14:03:45", "git.push", "remote: github.com/techleague/softdev", "error — ditolak: bukan pemilik branch", C["tol_red"], "durasi 1,2 s")),
], 64, y)
advance(log_set)

# ================= TextInput =================
section("TextInput", "1 komponen · label 12 px · radius 8 · border neutral.200")
inp = F("Input", [T("Placeholder", "contoh: docs/panduan.md", TEXT["sm"], W_REG, C["n400"], mono=True)], layout="horizontal", cross="center",
        pad=[0, 12, 0, 12], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=320, h=48, sh="fill", sv="fixed")
ti_id, _ = make_component(b, F("TextInput", [T("Label", "Nama file", TEXT["xs"], W_SEMI, C["n800"]), inp], layout="vertical", gap=SP["2"],
                               w=320, h=72, sh="fixed", sv="hug", kind="component"), 64, y)
advance(ti_id)

# ================= Card =================
section("Card", "1 komponen · radius 8 · border 1 px · padding 16")
card_id, _ = make_component(b, F("Card", [
    T("Title", "Ringkasan eksekusi", TEXT["sm"], W_SEMI, C["n900"]),
    T("Body", "12 langkah selesai, 1 gagal. Perubahan pada 4 file, 2 menunggu persetujuan.", TEXT["sm"], W_REG, C["n600"], wrap=True),
    T("Footer", "12 langkah · 3 menit 40 detik", TEXT["sm"], W_REG, C["n400"])],
    layout="vertical", gap=SP["2"], pad=SP["4"], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=320, h=136, sh="fixed", sv="hug", kind="component"), 64, y)
advance(card_id)

b.do("node.set", {"ids": [bg], "height": y + 24})
b.do("select.none", {})
n = b.finish(OUT, os.path.join(DESIGN, "components.figcraft"))
b.cleanup()
print(f"components.json: {n} langkah, verifikasi run penuh OK")
subprocess.run(["figcraft-cli", "render", os.path.join(DESIGN, "components.figcraft"), "-o", os.path.join(DESIGN, "components.png"), "--scale", "2"], check=True)
