#!/usr/bin/env python3
"""Bangun design/components-returjaga.json  (--in components.figcraft -> components-returjaga.figcraft + .png).
Komponen ReturJaga v2 (prompt v2 §4): EvidencePair v2, VerdictBar, OptionRow, FindingItem v2, ProcessSummary,
TimelineRow, CaseHero, CaseRow v2, ApprovalPanel v3. Tetap dari v1: SimulationBanner, Countdown (diubah: bukan mono,
tabular-nums, keterangan baru). OptionCard dan StepItem di layar kasus sudah tidak dipakai.
Prompt v3 §3: AppHeader v2, UrgentAlert, AccountMenu, GoogleButton, MarketplaceCard, PermissionList, InstallCard
(baru); CaseHero dan ApprovalPanel v3 diperbarui teksnya; CaseRow: badge "Banding diproses" biru; FindingItem: ikon netral.
Dibangun dari komponen dasar (Button, StatusBadge) dan token. Data contoh sintetis, konteks Indonesia.
Jalankan setelah gen_components.py:  python3 design/tools/gen_returjaga.py
"""
import os, subprocess, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fcb import Builder
from dsl import *
from comp import *
from kondisi import *

BASE = os.path.join(DESIGN, "components.figcraft")
OUT = os.path.join(DESIGN, "components-returjaga.json")
b = Builder(BASE, os.path.join(DESIGN, ".build", "gr"))
base = b.components()
BTN, BADGE = base["Button"], base["StatusBadge"]
env = Env(b, 0, BTN, BADGE)

b.do("page.add", {"name": "Komponen ReturJaga"})
b.do("page.setBackground", {"color": C["n50"]})
SHEET_W = 1600
bg = b.create(F("Background", w=SHEET_W, h=9000, sh="fixed", sv="fixed", fill=C["n50"], x=0, y=0))["id"]
b.create(T("Title", "Komponen ReturJaga", TEXT["xl"], W_SEMI, C["n900"], x=64, y=48))
b.create(T("Sub", "Dibangun dari tokens.json dan komponen dasar (Button, StatusBadge). Data contoh sintetis. Placeholder bukti = kotak netral + ikon Lucide (belum ada foto).",
           TEXT["sm"], W_REG, C["n600"], x=64, y=84))
y = 136


def section(label, caption):
    global y
    b.create(T("SectionTitle", label, TEXT["sm"], W_SEMI, C["n800"], x=64, y=y))
    b.create(T("SectionCaption", caption, TEXT["xs"], W_REG, C["n600"], x=240, y=y + 2))
    y += 32


def advance(node_id, gap=40):
    global y
    y += size_of(b, node_id)[1] + gap


def nested(parent, comp, props):
    i = b.do("instance.create", {"component": comp, "parent": parent})["id"]
    b.do("instance.setProperties", {"ids": [i], "properties": props})
    return i


def text_in(inst, name):
    """id layer teks bernama `name` (persis) di dalam instance."""
    for i in b.find(inst, type="text", name=name):
        if b.do("node.get", {"id": i, "fields": ["name"]})["name"] == name:
            return i
    raise KeyError(name)


def set_countdown_size(inst, size):
    b.do("node.set", {"ids": [text_in(inst, "Sisa")], "fontSize": size})


def contoh(comp, x, y_, props, caption):
    """Instance contoh di lembar komponen (bukan komponen baru): memperlihatkan properti opsional."""
    b.create(T("ContohLabel", caption, TEXT["xs"], W_SEMI, C["n600"], x=x, y=y_))
    i = b.do("instance.create", {"component": comp, "x": x, "y": y_ + 20})["id"]
    b.do("instance.setProperties", {"ids": [i], "properties": props})
    return i


# ================= SimulationBanner =================
section("SimulationBanner", "1 komponen · satu baris · netral · tanpa logo · label mode simulasi (FR-19) · tidak dipakai di header v3, lihat catatan laporan")
sim_id, _ = make_component(b, F("SimulationBanner", [
    T("Teks", "Mode simulasi — kompatibel dengan Shopee Returns API v2", TEXT["xs"], W_REG, C["n600"])],
    layout="horizontal", cross="center", pad=[SP["2"], SP["3"], SP["2"], SP["3"]], fill=C["n0"], stroke=C["n200"],
    radius=R["sm"], w=420, h=32, sh="hug", sv="hug", kind="component"), 64, y)
advance(sim_id)

# ================= Countdown =================
section("Countdown", "Level · Normal · Dekat · Kritis · Plus Jakarta Sans 600, tabular-nums (bukan mono) · selalu disertai keterangan teks (kritis: \"lewat ini, refund otomatis\") · ukuran diatur per pemakaian (20/24/32)")
def countdown(col, note):
    return F("Countdown", [T("Sisa", "5 j 20 m", TEXT["xl"], W_SEMI, col, tnum=True), T("Keterangan", note, TEXT["xs"], W_REG, C["n600"])],
             layout="vertical", gap=SP["1"], w=144, h=48, sh="hug", sv="hug", kind="component")
cd_set, _, _ = make_set(b, "Countdown", "Level", [
    ("Normal", countdown(C["n900"], "sisa waktu respons")),
    ("Dekat", countdown(C["tol_yellow"], "sisa waktu respons")),
    ("Kritis", countdown(C["tol_red"], "lewat ini, refund otomatis")),
], 64, y, text_props={"Sisa": ("5 j 20 m", "Sisa"), "Keterangan": ("sisa waktu respons", "Keterangan")})
advance(cd_set)

# ================= UrgentAlert =================
TOOLTIP = "Kalau waktunya habis, retur otomatis disetujui dan uang kembali penuh ke pembeli."
section("UrgentAlert", "1 komponen · peringatan batas waktu kritis di header · latar merah tint, ikon timer merah · teks tooltip ada di deskripsi komponen")
ua_spec = F("UrgentAlert", [
    icon("timer", C["red"]),
    F("Teks", [T("Judul", "Sisa 1 jam 35 menit untuk menjawab", TEXT["sm"], W_SEMI, C["tol_red"]),
               T("Keterangan", "Retur Lampu meja LED", TEXT["xs"], W_REG, C["tol_red"])], layout="vertical", gap=0, sh="hug", sv="hug")],
    layout="horizontal", gap=SP["2"], pad=[SP["1"], SP["4"], SP["1"], SP["3"]], cross="center", fill=C["tint_red"], radius=R["md"],
    w=300, h=40, sh="hug", sv="hug", kind="component")
ua_id, uam = make_component(b, ua_spec, 64, y)
for nm, layer, default in [("Judul", "Judul", "Sisa 1 jam 35 menit untuk menjawab"), ("Keterangan", "Keterangan", "Retur Lampu meja LED")]:
    b.do("component.addProperty", {"id": ua_id, "name": nm, "type": "text", "layer": one(uam, layer), "default": default})
b.do("node.set", {"ids": [ua_id], "description": "Tooltip: " + TOOLTIP})
b.create(T("TooltipContoh", "Tooltip: " + TOOLTIP, TEXT["xs"], W_REG, C["n600"], x=64 + 340, y=y + 12))
advance(ua_id)

# ================= AppHeader =================
section("AppHeader", "Alert On/Off · Store Normal/Demo · Active Antrean/Unggah/Riwayat · Telegram Aktif/Belum · Layout Desktop/HP (27 varian) · tinggi 64 · neutral.0 · garis bawah 1 px · tab aktif: garis bawah 2 px · merah hanya lewat UrgentAlert · HP: tanda brand saja, label tab pendek, tanpa pil toko/Telegram/alert")
def tab(label, active, count):
    kids = [T("Teks " + label, label, TEXT["sm"], W_SEMI, C["n900"] if active else C["n600"])]
    if count:
        kids.append(F("Jumlah", [T("JumlahTeks", "3", TEXT["xs"], W_SEMI, C["tol_yellow"])], layout="horizontal", main="center", cross="center",
                      pad=[0, SP["1"], 0, SP["1"]], fill=C["tint_yellow"], radius=R["pill"], w=20, h=20, sh="hug", sv="fixed", minWidth=20))
    ul = dict(stroke=C["n900"], strokeTopWeight=0, strokeRightWeight=0, strokeBottomWeight=BORDER_STRONG, strokeLeftWeight=0, strokeAlign="inside") if active else {}
    return F("Tab " + label, kids, layout="horizontal", gap=SP["2"], main="center", cross="center", pad=[0, SP["3"], 0, SP["3"]], w=100, h=64, sh="hug", sv="fill", **ul)
def toko(demo):
    kids = [F("Inisial", [T("InisialTeks", "RR", TEXT["xs"], W_SEMI, C["n800"])], layout="horizontal", main="center", cross="center", fill=C["n100"],
              radius=R["pill"], w=24, h=24, sh="fixed", sv="fixed"),
            T("NamaToko", "Rumah Rapi", TEXT["sm"], W_REG, C["n900"])]
    if demo:   # netral, bukan kuning: kuning khusus "perlu penilaian manusia"
        kids.append(F("TokoContoh", [T("TokoContohTeks", "Toko contoh", TEXT["xs"], W_SEMI, C["n600"])], layout="horizontal", main="center", cross="center",
                      pad=[0, SP["2"], 0, SP["2"]], fill=C["n0"], stroke=C["n200"], radius=R["pill"], w=80, h=20, sh="hug", sv="fixed"))
    return F("Toko", kids, layout="horizontal", gap=SP["2"], cross="center", pad=[SP["1"], SP["2"], SP["1"], SP["1"]], fill=C["n50"], stroke=C["n200"],
             radius=R["pill"], w=140, h=34, sh="hug", sv="hug")
def telegram(tg_on):
    if tg_on:
        return F("Telegram", [F("Titik", w=8, h=8, sh="fixed", sv="fixed", fill=C["green"], radius=R["pill"]),
                              T("TelegramTeks", "Notifikasi Telegram aktif", TEXT["xs"], W_REG, C["n600"])], layout="horizontal", gap=SP["2"], cross="center", w=170, h=16, sh="hug", sv="hug")
    return F("Telegram", [icon("bell", C["tol_blue"], size=16), T("TelegramTeks", "Hubungkan Telegram", TEXT["xs"], W_SEMI, C["tol_blue"])],
             layout="horizontal", gap=SP["2"], cross="center", w=170, h=16, sh="hug", sv="hug")
def avatar():
    return F("Avatar", [T("AvatarTeks", "DW", TEXT["xs"], W_SEMI, C["n800"])], layout="horizontal", main="center", cross="center", fill=C["n100"], radius=R["pill"],
             w=32, h=32, sh="fixed", sv="fixed")
def app_header(alert, demo, active, tg_on, hp=False):
    if hp:
        mark = F("Brand", [F("Tanda", [icon("undo-2", C["n0"], size=16)], layout="horizontal", main="center", cross="center", fill=C["n900"], radius=R["md"], w=28, h=28, sh="fixed", sv="fixed")],
                 layout="horizontal", cross="center", w=28, h=28, sh="hug", sv="hug")
        isi = F("Isi", [mark, F("Nav", [tab("Antrean", active == "Antrean", True), tab("Unggah", active == "Unggah", False), tab("Riwayat", active == "Riwayat", False)],
                                layout="horizontal", gap=0, w=250, h=64, sh="fill", sv="fill"), avatar()],
                layout="horizontal", gap=SP["2"], cross="center", pad=[0, SP["4"], 0, SP["4"]], w=390, h=64, sh="fill", sv="fixed")
        return F("AppHeader", [isi], layout="vertical", fill=C["n0"], w=390, h=65, sh="fixed", sv="hug", kind="component", **side(bottom=1))
    kanan = ([F("SlotAlert", layout="vertical", w=300, h=40, sh="hug", sv="hug")] if alert else []) + [telegram(tg_on), avatar()]
    isi = F("Isi", [brand(), toko(demo),
                    F("Nav", [tab("Antrean retur", active == "Antrean", True), tab("Unggah packing", active == "Unggah", False), tab("Riwayat", active == "Riwayat", False)],
                      layout="horizontal", gap=SP["1"], pad=[0, 0, 0, SP["2"]], w=400, h=64, sh="hug", sv="fill"),
                    F("Kanan", kanan, layout="horizontal", gap=SP["4"], main="max", cross="center", w=500, h=48, sh="fill", sv="hug")],
            layout="horizontal", gap=SP["4"], cross="center", pad=[0, SP["8"], 0, SP["8"]], w=1376, h=64, sh="fill", sv="fixed", maxWidth=1376)
    return F("AppHeader", [isi], layout="vertical", cross="center", fill=C["n0"], w=1440, h=65, sh="fixed", sv="hug", kind="component", **side(bottom=1))
hdr_variants = [(f"Alert={'On' if a else 'Off'}, Store={'Demo' if d else 'Normal'}, Active={act}, Telegram={'Aktif' if tg else 'Belum'}, Layout=Desktop", app_header(a, d, act, tg))
                for a in (False, True) for d in (False, True) for act in ("Antrean", "Unggah", "Riwayat") for tg in (True, False)]
hdr_variants += [(f"Alert=Off, Store=Normal, Active={act}, Telegram=Aktif, Layout=HP", app_header(False, False, act, True, hp=True)) for act in ("Antrean", "Unggah", "Riwayat")]
env.y = y
hdr_set, hdr_ids, hdr_maps = env.vset("AppHeader", hdr_variants, direction="vertical", gap=16,
                                      text_props={"Jumlah": ("3", "JumlahTeks"), "Toko": ("Rumah Rapi", "NamaToko")})
for (name, _spec), m in zip(hdr_variants, hdr_maps):
    if "SlotAlert" in m:
        b.do("instance.create", {"component": ua_id, "parent": one(m, "SlotAlert")})
y = env.y
advance(hdr_set)

# ================= AccountMenu =================
section("AccountMenu", "1 komponen · popover 280 px di bawah avatar · radius 8 · garis 1 px (belum ada aturan bayangan) · nama + email, lalu Toko terhubung, Pasang di HP, Keluar")
def menu_row(icon_name, label, sub=None):
    kids = [icon(icon_name, C["n800"]), T("Teks", label, TEXT["sm"], W_REG, C["n800"], wrap=True)]
    if sub:
        kids.append(T("Sub", sub, TEXT["xs"], W_REG, C["n600"]))
    return F("Baris " + label, kids, layout="horizontal", gap=SP["3"], cross="center", pad=[0, SP["3"], 0, SP["3"]], radius=R["sm"], w=264, h=40, sh="fill", sv="fixed")
menu_spec = F("AccountMenu", [
    F("Siapa", [T("Nama", "Dewi Wulandari", TEXT["sm"], W_SEMI, C["n900"]), T("Email", "dewi@rumahrapi.test", TEXT["xs"], W_REG, C["n600"])],
      layout="vertical", gap=0, pad=SP["3"], w=264, h=60, sh="fill", sv="hug", **side(bottom=1)),
    F("Daftar", [menu_row("store", "Toko terhubung", "Shopee"), menu_row("smartphone", "Pasang di HP"), menu_row("log-out", "Keluar")],
      layout="vertical", gap=0, pad=[SP["2"], 0, 0, 0], w=264, h=130, sh="fill", sv="hug")],
    layout="vertical", gap=0, pad=SP["2"], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=280, h=220, sh="fixed", sv="hug", kind="component")
menu_id, mm = make_component(b, menu_spec, 64, y)
for nm, layer, default in [("Nama", "Nama", "Dewi Wulandari"), ("Email", "Email", "dewi@rumahrapi.test")]:
    b.do("component.addProperty", {"id": menu_id, "name": nm, "type": "text", "layer": one(mm, layer), "default": default})
advance(menu_id)

# ================= CaseHero =================
section("CaseHero", "1 komponen · kasus paling mendesak di antrean · thumbnail 4:3 (200×150, placeholder) · ID mono · hitung mundur · tombol biru \"Buka kasus\"")
thumb_h = F("Thumb", [icon("image", C["n400"], label="Ikon foto", size=24), T("ThumbKet", "Video unboxing pembeli", TEXT["xs"], W_REG, C["n600"], w=160, align="center"),
                      tag_contoh("ThumbContoh", SP["2"], 150 - SP["2"] - 23)],
            layout="vertical", gap=SP["2"], main="center", cross="center", fill=C["n100"], radius=R["md"], w=200, h=150, sh="fixed", sv="fixed")
hero_spec = F("CaseHero", [
    thumb_h,
    F("Body", [T("Id", "R-03", TEXT["sm"], W_REG, C["n600"], mono=True),
               T("Judul", "Pembeli bilang kap lampunya retak", TEXT["lg"], W_SEMI, C["n900"], wrap=True),
               T("Barang", "Lampu meja LED, Rp149.000", TEXT["sm"], W_REG, C["n600"], tnum=True),
               F("SaranWrap", [T("Saran", "Saran: Terima retur. Video unboxing pembeli lengkap dan lampunya memang retak, padahal waktu packing masih utuh.",
                                 TEXT["sm"], W_REG, C["n900"], wrap=True, wrapStyle="pretty")], layout="vertical", pad=[SP["2"], 0, 0, 0], sh="fill", sv="hug")],
      layout="vertical", gap=SP["1"], sh="fill", sv="hug"),
    F("Aksi", [F("SlotHitung", layout="vertical", sh="hug", sv="hug"), F("SlotTombol", layout="vertical", sh="hug", sv="hug")],
      layout="vertical", gap=SP["3"], cross="max", sh="hug", sv="hug")],
    layout="horizontal", gap=SP["6"], pad=SP["4"], cross="center", fill=C["n0"], stroke=C["n200"], radius=R["md"],
    w=1200, h=182, sh="fixed", sv="hug", kind="component")
hero_id, hm = make_component(b, hero_spec, 64, y)
hcd = nested(one(hm, "SlotHitung"), cd_set, {"Level": "Kritis", "Sisa": "1 j 35 m", "Keterangan": "lewat ini, refund otomatis"})
b.do("node.set", {"ids": [hcd], "crossAlign": "max"})
nested(one(hm, "SlotTombol"), BTN, {"State": "Primary", "Label": "Buka kasus"})
for nm, layer, default in [("Id", "Id", "R-03"), ("Judul", "Judul", "Pembeli bilang kap lampunya retak"), ("Barang", "Barang", "Lampu meja LED, Rp149.000"),
                           ("Saran", "Saran", "Saran: Terima retur. Video unboxing pembeli lengkap dan lampunya memang retak, padahal waktu packing masih utuh."),
                           ("KeteranganFoto", "ThumbKet", "Video unboxing pembeli")]:
    b.do("component.addProperty", {"id": hero_id, "name": nm, "type": "text", "layer": one(hm, layer), "default": default})
bold(b, one(hm, "Saran"), 7, 19)   # "Terima retur"
advance(hero_id)

# ================= CaseRow =================
section("CaseRow", "v3 · Status · Saran (kolom terakhir = \"Saran\", tanpa badge) · Biru/Kuning/Hijau/Merah (kolom terakhir = \"Status\": titik 8 px + teks) × Layout Desktop/HP · semua kolom: label kecil neutral.600 di atas, isi di bawah")
def case_row(kind, layout):
    thumb = F("Thumb", [icon("image", C["n400"], label="Ikon foto", size=24)], layout="horizontal", main="center", cross="center",
              fill=C["n100"], radius=R["sm"], w=56, h=56, sh="fixed", sv="fixed")
    dot = {"Biru": C["blue"], "Kuning": C["yellow"], "Hijau": C["green"], "Merah": C["red"]}
    def last(hp):
        if kind == "Saran":
            return F("ColLast", [T("LastLabel", "Saran:" if hp else "Saran", TEXT["sm"], W_REG, C["n600"]), T("LastValue", "Ajukan banding", TEXT["sm"] if hp else TEXT["md"], W_REG, C["n900"], wrap=not hp)],
                     layout="horizontal" if hp else "vertical", gap=SP["1"], cross="baseline" if hp else "min", w=230, h=44, sh="hug" if hp else "fill", sv="hug")
        st = F("StatusRow", [F("Titik", w=8, h=8, sh="fixed", sv="fixed", fill=dot[kind], radius=R["pill"]),
                             T("LastValue", "Sedang dicek", TEXT["sm"] if hp else TEXT["md"], W_REG, C["n900"])], layout="horizontal", gap=SP["2"], cross="center", sh="hug", sv="hug")
        return F("ColLast", [T("LastLabel", "Status:" if hp else "Status", TEXT["sm"], W_REG, C["n600"]), st],
                 layout="horizontal" if hp else "vertical", gap=SP["1"], cross="center" if hp else "min", w=230, h=44, sh="hug" if hp else "fill", sv="hug")
    if layout == "Desktop":
        cols = [thumb, F("SlotHitung", layout="vertical", w=140, h=48, sh="fixed", sv="hug"),
                F("ColCase", [T("Id", "R-01", TEXT["sm"], W_REG, C["n600"], mono=True), T("Alasan", "Barang tidak lengkap", TEXT["md"], W_SEMI, C["n900"])],
                  layout="vertical", w=320, h=44, sh="fixed", sv="hug"),
                F("ColItem", [T("BarangLabel", "Barang", TEXT["sm"], W_REG, C["n600"]), T("Barang", "Botol minum 1 L + tutup", TEXT["md"], W_REG, C["n900"], wrap=True)],
                  layout="vertical", w=230, h=44, sh="fixed", sv="hug"),
                F("ColNilai", [T("NilaiLabel", "Nilai", TEXT["sm"], W_REG, C["n600"], w=110, align="right"), T("Nilai", "Rp89.000", TEXT["md"], W_SEMI, C["n900"], tnum=True, w=110, align="right")],
                  layout="vertical", w=110, h=44, sh="fixed", sv="hug"),
                last(False)]
        return F("CaseRow", cols, layout="horizontal", gap=SP["4"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], cross="center", fill="none",
                 w=1200, h=80, sh="fixed", sv="hug", kind="component", **side(top=1))
    info = F("Info", [F("Atas", [F("ColCase", [T("Id", "R-01", TEXT["sm"], W_REG, C["n600"], mono=True), T("Alasan", "Barang tidak lengkap", TEXT["md"], W_SEMI, C["n900"], wrap=True)],
                                  layout="vertical", w=160, h=44, sh="fill", sv="hug"),
                                F("SlotHitung", layout="vertical", w=124, h=48, sh="fixed", sv="hug")], layout="horizontal", gap=SP["2"], cross="min", w=270, h=48, sh="fill", sv="hug"),
                     last(True)], layout="vertical", gap=SP["2"], w=270, h=80, sh="fill", sv="hug")
    return F("CaseRow", [thumb, info], layout="horizontal", gap=SP["3"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], cross="min", fill="none",
             w=358, h=100, sh="fixed", sv="hug", kind="component", **side(top=1))
row_kinds = ["Saran", "Biru", "Kuning", "Hijau", "Merah"]
env.y = y
row_set, row_ids, row_maps = env.vset("CaseRow", [(f"Status={k}, Layout={l}", case_row(k, l)) for l in ("Desktop", "HP") for k in row_kinds],
    text_props={"Id": ("R-01", "Id"), "Alasan": ("Barang tidak lengkap", "Alasan"), "Barang": ("Botol minum 1 L + tutup", "Barang"), "Nilai": ("Rp89.000", "Nilai"),
                "LastLabel": ("Saran", "LastLabel"), "LastValue": ("Ajukan banding", "LastValue")}, gap=0)
for k, m in enumerate(row_maps):
    c = nested(one(m, "SlotHitung"), cd_set, {"Level": "Dekat", "Sisa": "5 j 20 m", "Keterangan": "sisa waktu respons"})
    set_countdown_size(c, TEXT["lg"])
    if k >= len(row_kinds):   # HP: sisa waktu rata kanan
        b.do("node.set", {"ids": [c], "crossAlign": "max"})
y = env.y
advance(row_set)

# ================= EvidenceEmpty / EvidencePlaceholder =================
section("EvidenceEmpty", "EvidenceEmpty (kiri) dan EvidencePlaceholder (kanan) · EvidenceEmpty: kotak putus-putus untuk \"Tidak ada video packing\" (ikon video coret, nomor pesanan mono, tombol kecil) · EvidencePlaceholder: kotak neutral.100 + ikon + teks, mis. \"Pembeli tidak melampirkan foto\" (prompt menyebut warna #E9E3D8; dipakai neutral.100 karena tidak boleh ada warna di luar tokens.json)")
IMG_W, IMG_H = 277, 208     # prototipe v4: kolom tengah 156 px, jadi gambar (710 - 156) / 2 = 277 px, 4:3
ee_spec = F("EvidenceEmpty", [
    icon("video-off", C["n600"], size=24),
    T("Judul", "Tidak ada video packing", TEXT["md"], W_SEMI, C["n900"], align="center", wrap=True),
    T("Ket", "Belum ada video yang tersambung ke pesanan", TEXT["sm"], W_REG, C["n600"], align="center", wrap=True),
    T("Pesanan", "261210GL8Q1N4S", TEXT["sm"], W_REG, C["n600"], mono=True, align="center"),
    F("SlotTombol", layout="vertical", pad=[SP["2"], 0, 0, 0], sh="hug", sv="hug", w=180, h=48)],
    layout="vertical", gap=SP["1"], main="center", cross="center", pad=SP["4"], fill=C["n0"], stroke=C["n400"], radius=R["md"], dashes=[4, 4],
    w=IMG_W, h=IMG_H, sh="fixed", sv="hug", minHeight=IMG_H, kind="component")
ee_id, eem = make_component(b, ee_spec, 64, y)
for pname, layer, default in [("Pesanan", "Pesanan", "261210GL8Q1N4S"), ("Judul", "Judul", "Tidak ada video packing"), ("Keterangan", "Ket", "Belum ada video yang tersambung ke pesanan")]:
    b.do("component.addProperty", {"id": ee_id, "name": pname, "type": "text", "layer": one(eem, layer), "default": default})
bt = nested(one(eem, "SlotTombol"), BTN, {"State": "Neutral", "Label": "Unggah video packing"})
b.do("node.set", {"ids": [bt], "height": 40})
b.do("node.set", {"ids": [text_in(bt, "Label")], "fontSize": TEXT["sm"]})
ep_spec = F("EvidencePlaceholder", [icon("info", C["n600"], size=24), T("Ket", "Pembeli tidak melampirkan foto", TEXT["sm"], W_REG, C["n600"], w=240, align="center")],
            layout="vertical", gap=SP["2"], main="center", cross="center", fill=C["n100"], stroke=C["n200"], radius=R["md"], w=IMG_W, h=IMG_H, sh="fixed", sv="fixed", kind="component")
ep_id, epm = make_component(b, ep_spec, 64 + 400, y)
b.do("component.addProperty", {"id": ep_id, "name": "Keterangan", "type": "text", "layer": one(epm, "Ket"), "default": "Pembeli tidak melampirkan foto"})
advance(ee_id)

# ================= EvidencePair =================
section("EvidencePair", "v3 · Kiri Foto/Kosong · Kanan Video/Kosong · Layout Desktop/HP (8 varian) · meja periksa neutral.100 · dua gambar 4:3 (placeholder + label \"contoh\") · Kosong = EvidencePlaceholder (pembeli) / EvidenceEmpty (video packing) · pil hasil tegas atau putus-putus (\"Tidak bisa dibandingkan\") · rujukan = garis biru 2 px · strip 8 detik · catatan")
def ev_fig(pre, label, meta, kind, ket, caption, support, hp):
    """kind: media (placeholder gambar + label contoh) | kosong (EvidencePlaceholder / EvidenceEmpty di slot)."""
    head = F(pre + "Head", [T(pre + "Label", label, TEXT["xs"], W_SEMI, C["n600"])] + ([T(pre + "Meta", meta, TEXT["sm"], W_REG, C["n600"], tnum=True)] if meta else []),
             layout="horizontal", main="spaceBetween", cross="center", w=IMG_W, h=20, sh="fill", sv="fixed")   # tinggi tetap: kotak kiri dan kanan sejajar walau meta kosong
    if kind == "media":
        box = F(pre + "Box", [
            icon("image", C["n400"], label=pre + "IkonFoto", size=24),
            icon("video", C["n400"], label=pre + "IkonVideo", size=24),
            T(pre + "Ket", ket, TEXT["sm"], W_REG, C["n600"], w=240, align="center"),
            F(pre + "Ring", w=IMG_W, h=IMG_H, sh="fixed", sv="fixed", stroke=C["blue"], sw=BORDER_STRONG, strokeAlign="inside", radius=R["md"],
              absolute=True, x=0, y=0),
            tag_contoh(pre + "Contoh", SP["2"], IMG_H - SP["2"] - 23)],
            layout="vertical", gap=SP["2"], main="center", cross="center", fill=C["n100"], stroke=C["n200"], radius=R["md"],
            w=IMG_W, h=245 if hp else IMG_H, sh="fill", sv="fixed")
    else:
        box = F(pre + "Box", layout="vertical", w=IMG_W, h=IMG_H, sh="fill", sv="hug")
    kids = [head, box]
    if caption is not None:
        kids.append(F(pre + "Cap", [T(pre + "Caption", caption, TEXT["md"], W_REG, C["n900"], wrap=True)] +
                      ([T(pre + "Support", support, TEXT["sm"], W_REG, C["n600"], wrap=True)] if support is not None else []),
                      layout="vertical", gap=SP["1"], pad=[SP["1"], 0, 0, 0], sh="fill", sv="hug"))
    return F(pre + "Fig", kids, layout="vertical", gap=SP["2"], w=IMG_W, h=330, sh="fill", sv="hug")
times, refs = ["0:02", "0:06", "0:09", "0:14", "0:17", "0:21", "0:25", "0:29"], {"0:14", "0:21"}
def thumb(t):
    r = t in refs
    box = F(f"Frame {t}", fill=C["tint_blue"] if r else C["n200"], stroke=C["blue"] if r else None, sw=BORDER_STRONG,
            radius=R["sm"], w=82, h=40 if r else 32, sh="fill", sv="fixed", strokeAlign="inside")
    return F(f"Thumb {t}", [box, T(f"Waktu {t}", t, TEXT["xs"], W_SEMI if r else W_REG, C["tol_blue"] if r else C["n600"], tnum=True)],
             layout="vertical", gap=SP["1"], cross="center", w=82, h=60, sh="fill", sv="hug")
def pill(name, dashed):
    kw = dict(dashes=[3, 3]) if dashed else {}
    return F(name, [T(name + "Teks", "Tidak cocok", TEXT["sm"], W_SEMI, C["n900"], wrap=True, align="center")], layout="vertical", main="center", cross="center",
             pad=[SP["1"], SP["3"], SP["1"], SP["3"]], fill=C["n0"], stroke=C["n200"] if not dashed else C["n400"], radius=R["pill"], w=156, h=32, sh="fixed", sv="hug", **kw)
def tengah(hp):
    pills = [pill("PilTegas", False), pill("PilRagu", True)]
    if hp:
        return F("Tengah", pills, layout="vertical", main="center", cross="center", pad=[SP["3"], 0, SP["3"], 0], w=326, h=56, sh="fill", sv="hug")
    return F("Tengah", [F("GarisAtas", w=1, h=48, sh="fixed", sv="fixed", fill=C["n200"])] + pills + [F("GarisBawah", w=1, h=48, sh="fixed", sv="fixed", fill=C["n200"])],
             layout="vertical", gap=SP["2"], main="center", cross="center", pad=[SP["8"], 0, 0, 0], w=156, h=244, sh="fixed", sv="fixed")
def ev_pair(kiri, kanan, hp):
    kf = ev_fig("Kiri", "Foto dari pembeli", "foto 1 dari 1", "media" if kiri == "Foto" else "kosong", "Foto botol tanpa tutup", "Kata pembeli: tutupnya tidak ada", "Foto hanya menampilkan botol", hp)
    if kanan == "Video":
        rf = ev_fig("Kanan", "Video packing kamu", "0:14 / 0:31", "media", "Frame video: tutup dimasukkan ke kardus", "Detik 0:14: tutup dimasukkan ke kardus", "Botol dan tutup masuk paket yang sama", hp)
    else:
        rf = ev_fig("Kanan", "Video packing kamu", "", "kosong", None, "Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan.", None, hp)
    if hp:
        pasang = F("Pasangan", [kf, tengah(True), rf], layout="vertical", cross="min", w=326, h=900, sh="fill", sv="hug")
        strip_w, wid, pad_ = 326, 358, SP["4"]
    else:
        pasang = F("Pasangan", [kf, tengah(False), rf], layout="horizontal", cross="min", w=710, h=330, sh="fill", sv="hug")
        strip_w, wid, pad_ = 710, 758, SP["6"]
    return F("EvidencePair", [
        pasang,
        F("Strip", [thumb(t) for t in times], layout="horizontal", gap=SP["2"], cross="max", w=strip_w, h=60, sh="fill", sv="hug"),
        T("Catatan", "Detik yang ditandai biru dipakai sebagai bukti. Di detik 0:21 kardus ditutup dengan tutup botol masih di dalam.", TEXT["xs"], W_REG, C["n600"], wrap=True)],
        layout="vertical", gap=SP["6"], pad=pad_, fill=C["n100"], radius=R["md"], w=wid, h=520, sh="fixed", sv="hug", kind="component")
ev_variants = [(f"Kiri={ki}, Kanan={ka}, Layout={lay}", ev_pair(ki, ka, lay == "HP")) for lay in ("Desktop", "HP") for ka in ("Video", "Kosong") for ki in ("Foto", "Kosong")]
env.y = y
ev_id, _ev_ids, ev_maps = env.vset("EvidencePair", ev_variants, direction="vertical", gap=24, wrap_w=1600,
    text_props={"LabelKiri": ("Foto dari pembeli", "KiriLabel"), "MetaKiri": ("foto 1 dari 1", "KiriMeta"), "KeteranganKiri": ("Foto botol tanpa tutup", "KiriKet"),
                "CaptionKiri": ("Kata pembeli: tutupnya tidak ada", "KiriCaption"), "PendukungKiri": ("Foto hanya menampilkan botol", "KiriSupport"),
                "LabelKanan": ("Video packing kamu", "KananLabel"), "MetaKanan": ("0:14 / 0:31", "KananMeta"),
                "KeteranganKanan": ("Frame video: tutup dimasukkan ke kardus", "KananKet"),
                "CaptionKanan": ("Detik 0:14: tutup dimasukkan ke kardus", "KananCaption"), "PendukungKanan": ("Botol dan tutup masuk paket yang sama", "KananSupport"),
                "Hasil": ("Tidak cocok", ["PilTegasTeks", "PilRaguTeks"]),
                "Catatan": ("Detik yang ditandai biru dipakai sebagai bukti. Di detik 0:21 kardus ditutup dengan tutup botol masih di dalam.", "Catatan")},
    bool_props={"RujukKiri": (False, "KiriRing"), "RujukKanan": (True, "KananRing"), "StripDetik": (True, "Strip"), "TampilPilTegas": (True, "PilTegas"), "TampilPilRagu": (False, "PilRagu")})
# ikon default: kiri = foto, kanan = video (yang lain disembunyikan; layar bisa menukar lewat override visible)
for m in ev_maps:
    for hid in ("KiriIkonVideo", "KananIkonFoto"):
        if hid in m:
            b.do("node.set", {"ids": [one(m, hid)], "visible": False})
    for side_, comp_ in (("Kiri", ep_id), ("Kanan", ee_id)):
        if side_ + "Box" in m and side_ + "Ket" not in m:       # varian Kosong: pasang placeholder / empty di slot
            i = nested(one(m, side_ + "Box"), comp_, {})
            b.do("node.set", {"ids": [i], "sizingH": "fill"})
y = env.y
advance(ev_id)

# ================= VerdictBar =================
section("VerdictBar", "1 komponen · satu-satunya blok neutral.900 per layar kasus · teks neutral.0 · label, saran 24 px, alasan, 3 fakta (angka 20 px + label 12 px)")
def fact(i, val, lab):
    return F(f"Fakta{i}", [T(f"Fakta{i}Nilai", val, TEXT["lg"], W_SEMI, C["n0"], tnum=True), T(f"Fakta{i}Label", lab, TEXT["xs"], W_REG, C["n200"])],
             layout="vertical", gap=0, sh="hug", sv="hug")
vb_spec = F("VerdictBar", [
    F("Kepala", [T("Label", "Saran ReturJaga", TEXT["sm"], W_REG, C["n200"]), T("Judul", "Ajukan banding", TEXT["xl"], W_SEMI, C["n0"], wrap=True)],
      layout="vertical", gap=SP["1"], sh="fill", sv="hug"),
    T("Isi", "Di video packing detik 0:14 tutupnya jelas ikut masuk kardus. Foto pembeli tidak menunjukkan isi paket waktu dibuka, jadi peluang banding kamu bagus.",
      TEXT["sm"], W_REG, C["n0"], wrap=True),
    F("Fakta", [fact(1, "Kuat", "bukti kamu"), fact(2, "Rp0", "rugi kalau menang"), fact(3, "5–7 hari kerja", "lama proses")],
      layout="horizontal", gap=SP["6"], crossGap=SP["2"], wrap=True, pad=[SP["2"], 0, 0, 0], w=474, h=60, sh="fill", sv="hug")],
    layout="vertical", gap=SP["2"], pad=SP["6"], fill=C["n900"], radius=R["md"], w=522, h=220, sh="fixed", sv="hug", kind="component")
vb_id, vm = make_component(b, vb_spec, 64, y)
for pname, layer, default in [
        ("Label", "Label", "Saran ReturJaga"), ("Judul", "Judul", "Ajukan banding"),
        ("Isi", "Isi", "Di video packing detik 0:14 tutupnya jelas ikut masuk kardus. Foto pembeli tidak menunjukkan isi paket waktu dibuka, jadi peluang banding kamu bagus."),
        ("Fakta1Nilai", "Fakta1Nilai", "Kuat"), ("Fakta1Label", "Fakta1Label", "bukti kamu"),
        ("Fakta2Nilai", "Fakta2Nilai", "Rp0"), ("Fakta2Label", "Fakta2Label", "rugi kalau menang"),
        ("Fakta3Nilai", "Fakta3Nilai", "5–7 hari kerja"), ("Fakta3Label", "Fakta3Label", "lama proses")]:
    b.do("component.addProperty", {"id": vb_id, "name": pname, "type": "text", "layer": one(vm, layer), "default": default})
for pname, layer in [("TampilFakta", "Fakta"), ("TampilFakta3", "Fakta3")]:
    b.do("component.addProperty", {"id": vb_id, "name": pname, "type": "boolean", "layer": one(vm, layer), "default": True})
contoh(vb_id, 64 + 522 + 32, y, {"Label": "Sedang dicek", "Judul": "Saran belum ada", "TampilFakta": False,
       "Isi": "ReturJaga sedang mencocokkan foto pembeli dengan video packing. Kamu dapat notifikasi Telegram begitu selesai."},
       "Contoh: saran belum ada (S6), fakta disembunyikan")
advance(vb_id)

# ================= OptionRow =================
section("OptionRow", "State · Default · Suggested (garis biru 2 px + badge \"Disarankan\") · Selected (latar neutral.50) · kolom Pilihan, Rugi (rata kanan), Bukti + lama proses, satu baris keterangan")
def option(state):
    name_kids = [T("Nama", "Ajukan banding", TEXT["md"], W_SEMI, C["n900"], wrap=True)]
    if state == "Suggested":
        name_kids.append(F("SlotBadge", layout="vertical", w=100, h=24, sh="hug", sv="hug"))
    top = F("Baris", [F("KolNama", name_kids, layout="vertical", gap=SP["1"], sh="fill", sv="hug"),
                      T("Rugi", "Rp0", TEXT["lg"], W_SEMI, C["n900"], tnum=True, w=130, align="right"),
                      T("Bukti", "Kuat, 5–7 hari kerja", TEXT["sm"], W_REG, C["n600"], w=124)],
            layout="horizontal", gap=SP["4"], cross="min", w=490, h=30, sh="fill", sv="hug")
    kw = dict(layout="vertical", gap=SP["1"], pad=SP["4"], w=522, h=100, sh="fixed", sv="hug", kind="component")
    kids = [top, T("Keterangan", "Rp89.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.", TEXT["sm"], W_REG, C["n600"], wrap=True)]
    if state == "Suggested":
        return F("OptionRow", kids, stroke=C["blue"], sw=BORDER_STRONG, strokeAlign="inside", strokesIncluded=False, radius=R["md"], fill="none", **kw)
    return F("OptionRow", kids, fill=C["n50"] if state == "Selected" else "none", **side(top=1), **kw)
opt_set, _, opt_maps = make_set(b, "OptionRow", "State", [("Default", option("Default")), ("Suggested", option("Suggested")), ("Selected", option("Selected"))], 64, y,
    text_props={"Nama": ("Ajukan banding", "Nama"), "Rugi": ("Rp0", "Rugi"), "Bukti": ("Kuat, 5–7 hari kerja", "Bukti"),
                "Keterangan": ("Rp89.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.", "Keterangan")}, gap=0, direction="vertical")
nested(one(opt_maps[1], "SlotBadge"), BADGE, {"Status": "Running", "Label": "Disarankan"})
advance(opt_set)

# ================= FindingItem =================
section("FindingItem", "Supports · Seller (check, menguatkan posisimu) · Buyer (user, menguatkan posisi pembeli) · Netral (minus, tidak memihak) · ikon netral.600 semua (bentuk yang membedakan, bukan warna) · baris biasa, bukan kartu")
def finding(icon_name, icon_col):
    return F("FindingItem", [icon(icon_name, icon_col),
                             F("Isi", [T("Pernyataan", "Di video packing detik 0:14 tutupnya ikut dikemas", TEXT["md"], W_REG, C["n900"], wrap=True),
                                       T("Sumber", "Dari video packing 0:14, jelas, menguatkan posisimu", TEXT["sm"], W_REG, C["n600"], wrap=True)],
                               layout="vertical", gap=SP["1"], sh="fill", sv="hug")],
             layout="horizontal", gap=SP["3"], pad=[SP["3"], 0, SP["3"], 0], cross="min", w=522, h=70, sh="fixed", sv="hug", kind="component", **side(bottom=1))
fi_set, _, _ = make_set(b, "FindingItem", "Supports", [
    ("Seller", finding("check", C["n600"])), ("Buyer", finding("user", C["n600"])), ("Netral", finding("minus", C["n600"]))], 64, y,
    text_props={"Pernyataan": ("Di video packing detik 0:14 tutupnya ikut dikemas", "Pernyataan"), "Sumber": ("Dari video packing 0:14, jelas, menguatkan posisimu", "Sumber")},
    gap=0, direction="vertical")
advance(fi_set)

# ================= TimelineRow =================
section("TimelineRow", "State · Done · Running (durasi diganti \"berjalan\", biru) · Queued (opacity 50%) · varian keempat v4: nomor dan \"gagal\" merah · nomor, nama langkah, durasi di kanan, nama tool (mono) di bawah · tanpa badge")
def tl(dur, dur_col, dur_w, opacity=None, num=(C["n600"], W_REG)):
    extra = {"opacity": opacity} if opacity else {}
    return F("TimelineRow", [
        T("Nomor", "1", TEXT["sm"], num[1], num[0], w=28),
        F("Isi", [T("Nama", "Ambil detail retur", TEXT["md"], W_REG, C["n900"]), T("Tool", "returns.get_return_detail", TEXT["sm"], W_REG, C["n600"], mono=True)],
          layout="vertical", gap=SP["1"], sh="fill", sv="hug"),
        T("Durasi", dur, TEXT["sm"], dur_w, dur_col)],
        layout="horizontal", gap=SP["3"], pad=[SP["3"], 0, SP["3"], 0], cross="baseline", w=522, h=62, sh="fixed", sv="hug", kind="component", **side(bottom=1), **extra)
tl_set, _, tl_maps = make_set(b, "TimelineRow", "State", [
    ("Done", tl("0,3 s", C["n600"], W_REG)), ("Running", tl("berjalan", C["tol_blue"], W_SEMI)), ("Queued", tl("antre", C["n600"], W_REG, 0.5)), ("Failed", tl("gagal", C["tol_red"], W_SEMI, num=(C["tol_red"], W_SEMI)))], 64, y,
    text_props={"Nomor": ("1", "Nomor"), "Nama": ("Ambil detail retur", "Nama"), "Tool": ("returns.get_return_detail", "Tool"), "Durasi": ("0,3 s", "Durasi")},
    gap=0, direction="vertical")
advance(tl_set)

# ================= ProcessSummary =================
section("ProcessSummary", "State · Collapsed · Expanded (berisi TimelineRow; daftar = slot, bisa ditambah) · satu baris: centang, \"7 langkah selesai\" dalam 4,2 detik, tautan biru \"Lihat detail\"")
STEPS = [("Ambil detail retur", "returns.get_return_detail", "0,3 s"), ("Ambil detail pesanan", "orders.get_order_detail", "0,2 s"),
         ("Cari video packing", "evidence.find_packing_media", "0,1 s"), ("Ambil potongan video", "evidence.extract_frames", "0,9 s"),
         ("Bandingkan bukti", "vision.compare_evidence", "2,1 s"), ("Cek kebijakan retur", "policy.check", "0,1 s"),
         ("Hitung tiga pilihan", "options.calculate", "0,5 s")]
def summary(state):
    ringkas = F("Ringkas", [
        F("Kiri", [icon("check", C["n900"]), F("Teks", [T("Jumlah", "7 langkah selesai", TEXT["md"], W_SEMI, C["n900"]), T("Durasi", "dalam 4,2 detik", TEXT["md"], W_REG, C["n900"])],
                                              layout="horizontal", gap=SP["1"], cross="center")],
          layout="horizontal", gap=SP["3"], cross="center"),
        F("Kanan", [T("Lihat", "Lihat detail", TEXT["sm"], W_SEMI, C["tol_blue"]), icon("chevron-up" if state == "Expanded" else "chevron-down", C["tol_blue"])],
          layout="horizontal", gap=SP["1"], cross="center")],
        layout="horizontal", main="spaceBetween", cross="center", w=758, h=24, sh="fill", sv="hug")
    kids = [ringkas] + ([F("Daftar", layout="vertical", w=758, h=300, sh="fill", sv="hug")] if state == "Expanded" else [])
    return F("ProcessSummary", kids, layout="vertical", gap=SP["4"], pad=[SP["4"], 0, 0, 0], w=758, h=56, sh="fixed", sv="hug", kind="component", **side(top=1))
ps_set, ps_ids, ps_maps = make_set(b, "ProcessSummary", "State", [("Collapsed", summary("Collapsed")), ("Expanded", summary("Expanded"))], 64, y,
    text_props={"Jumlah": ("7 langkah selesai", "Jumlah"), "Durasi": ("dalam 4,2 detik", "Durasi")}, gap=24, direction="vertical")
for n, (nama, tool, dur) in enumerate(STEPS, 1):
    r = nested(one(ps_maps[1], "Daftar"), tl_set, {"State": "Done", "Nomor": str(n), "Nama": nama, "Tool": tool, "Durasi": dur})
    b.do("node.set", {"ids": [r], "sizingH": "fill"})
b.do("component.makeSlot", {"id": one(ps_maps[1], "Daftar"), "name": "Langkah"})
advance(ps_set)

# ================= ApprovalPanel v4 =================
section("ApprovalPanel v4", "State · Menyiapkan · Siap · Mengirim · NominalSalah · BelumTerkirim (merah tint, \"Coba lagi\" biru) · Kedaluwarsa · KasusBerubah (netral) · G3 (tiga tombol) · HPTertutup · HPTerbuka · baris kunci: gembok + kode + hitung mundur (Siap) · \"Tidak bisa ditarik kembali\" tetap terlihat di HP")
PAYLOAD_G2 = ("returns.dispute\n  return_sn 2612110187\n  alasan barang dikirim sesuai pesanan\nreturns.upload_proof\n  return_sn 2612110187\n"
              "  berkas paket-bukti-2612110187.pdf, 2 potongan video packing")
SETELAH_G2 = "Marketplace akan meninjau banding ini. Dananya ditahan sampai ada keputusan."
TITLE_G2 = "Ajukan banding untuk retur Botol minum 1 L + tutup, lengkap dengan buktinya?"
def kunci():
    return F("Kunci", [icon("lock", C["n600"], size=14), T("KunciA", "Terkunci ke isi ini, kode", TEXT["xs"], W_REG, C["n600"]),
                       T("KunciKode", "4d26064a,", TEXT["xs"], W_REG, C["n800"], mono=True), T("KunciB", "berlaku", TEXT["xs"], W_REG, C["n600"]),
                       T("KunciTtl", "29:59", TEXT["xs"], W_SEMI, C["n800"], tnum=True)], layout="horizontal", gap=SP["1"], cross="center", pad=[SP["1"], 0, 0, 0], sh="hug", sv="hug")
def nominal(salah=False):
    inp = F("NominalInput", [T("NominalIsi", "Rp 90000" if salah else "Rp 19.200", TEXT["md"], W_REG, C["n900"], tnum=True)], layout="horizontal", cross="center",
            pad=[0, SP["3"], 0, SP["3"]], fill=C["n0"], stroke=C["red"] if salah else C["n200"], radius=R["md"], w=120, h=40, sh="fixed", sv="fixed")
    if salah:
        return F("NominalS", [T("NominalLabel", "Nominal tawaran", TEXT["sm"], W_REG, C["n900"]), inp], layout="horizontal", gap=SP["2"], cross="center", pad=[SP["1"], 0, 0, 0], sh="hug", sv="hug")
    return F("Nominal", [T("NominalLabel", "Nominal tawaran", TEXT["sm"], W_REG, C["n900"]), inp, T("NominalPersen", "30% dari nilai barang", TEXT["sm"], W_REG, C["n600"])],
             layout="horizontal", gap=SP["2"], cross="center", pad=[SP["1"], 0, 0, 0], sh="hug", sv="hug")
def irr():
    return F("TidakBisaDitarik", [icon("circle-alert", C["tol_red"]), T("TidakBisaTeks", "Tidak bisa ditarik kembali", TEXT["sm"], W_SEMI, C["tol_red"])],
             layout="horizontal", gap=SP["2"], cross="center", pad=[SP["1"], 0, 0, 0])
def judul(ic, col, text, wrap=True):
    return F("Judul", [icon(ic, col), T("Pertanyaan", text, TEXT["md"], W_SEMI, C["n900"], wrap=True)], layout="horizontal", gap=SP["2"], cross="center", sh="fill", sv="hug")
def blok(label, text, mono=True):
    return F("Blok", [T("JalankanLabel", label, TEXT["xs"], W_REG, C["n600"]), T("Jalankan", text, TEXT["sm"], W_REG, C["n800"], mono=True, wrap=True)], layout="vertical", gap=SP["1"], sh="fill", sv="hug")
def skel_lines(widths=(1.0, 0.6)):
    return [F(f"Skel{i}", w=int(300 * f), h=14, sh="fixed", sv="fixed", fill=C["n100"], radius=R["sm"]) for i, f in enumerate(widths)]
GATE = dict(layout="horizontal", gap=SP["8"], crossGap=SP["3"], wrap=True, cross="center", pad=[SP["4"], SP["6"], SP["4"], SP["6"]], radius=R["md"], w=1376, h=150, sh="fixed", sv="hug", kind="component")
def tombol():
    return F("Tombol", [], layout="horizontal", gap=SP["2"], crossGap=SP["2"], wrap=True, cross="center", w=200, h=48, sh="hug", sv="hug")
def kiri(kids):
    return F("Kiri", kids, layout="vertical", gap=SP["2"], w=520, h=140, sh="fill", sv="hug", minWidth=280)
def tengah(kids, wide=False):
    return F("Tengah", kids, layout="vertical", gap=SP["1"], w=480, h=100, sh="fill", sv="hug", minWidth=240, maxWidth=440)
def ap_state(state):
    yel = dict(fill=C["tint_yellow"], stroke=C["yellow"])
    if state == "Menyiapkan":
        return F("ApprovalPanel v4", [
            kiri([judul("triangle-alert", C["tol_yellow"], "Menyiapkan yang akan dikirim…"),
                  F("Blok", [T("JalankanLabel", "Yang dikirim ke marketplace", TEXT["xs"], W_REG, C["n600"])] + skel_lines(), layout="vertical", gap=SP["2"], sh="fill", sv="hug")]),
            tengah([T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"])] + skel_lines((1.0,))), tombol()], **GATE, **yel)
    if state in ("Siap", "Mengirim", "G3"):
        return F("ApprovalPanel v4", [
            kiri([judul("triangle-alert", C["tol_yellow"], TITLE_G2), blok("Yang dikirim ke marketplace", PAYLOAD_G2), kunci()]),
            tengah([T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"]), T("Setelah", SETELAH_G2, TEXT["sm"], W_REG, C["n900"], wrap=True), nominal(), irr()]), tombol()], **GATE, **yel)
    if state == "NominalSalah":
        return F("ApprovalPanel v4", [
            kiri([judul("triangle-alert", C["tol_yellow"], "Tawarkan refund Rp19.200 ke pembeli?"), blok("Yang dikirim ke marketplace", "returns.offer\n  return_sn 2612110204\n  nominal Rp19.200"), kunci()]),
            tengah([T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"]),
                    T("Setelah", "Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.", TEXT["sm"], W_REG, C["n900"], wrap=True),
                    nominal(True), T("NominalPesan", "Nominal harus antara Rp1 dan Rp63.999.", TEXT["sm"], W_SEMI, C["tol_red"], wrap=True)]), tombol()], **GATE, **yel)
    if state == "BelumTerkirim":
        return F("ApprovalPanel v4", [
            kiri([judul("circle-alert", C["tol_red"], "Belum terkirim. Marketplace tidak menjawab."),
                  T("Pesan", "Marketplace tidak menjawab dalam 10 detik. Tidak ada yang berubah di marketplace, dan percobaan ini tercatat di riwayat keputusan.", TEXT["sm"], W_REG, C["n800"], wrap=True)]),
            tengah([blok("Yang akan dikirim ulang", PAYLOAD_G2)]), tombol()], **GATE, fill=C["tint_red"], stroke=C["red"])
    if state == "Kedaluwarsa":
        return F("ApprovalPanel v4", [
            kiri([judul("timer", C["n600"], "Persetujuan kedaluwarsa"),
                  T("Pesan", "Persetujuan hanya berlaku 30 menit setelah disiapkan, supaya yang dikirim selalu sesuai data terbaru. Tidak ada yang dikirim ke marketplace.", TEXT["sm"], W_REG, C["n800"], wrap=True)]),
            tombol()], **GATE, fill=C["n0"], stroke=C["n400"])
    if state == "KasusBerubah":
        return F("ApprovalPanel v4", [
            kiri([judul("info", C["n600"], "Kasusnya berubah sejak saran ini dibuat"),
                  T("Pesan", "Ada data baru di kasus ini, jadi persetujuan tadi dibatalkan dan tidak ada yang dikirim. Muat ulang untuk melihat saran dengan data terbaru.", TEXT["sm"], W_REG, C["n800"], wrap=True)]),
            tombol()], **GATE, fill=C["n0"], stroke=C["n400"])
    # HP: 358 px, ringkas
    hp = dict(layout="vertical", gap=SP["2"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], radius=R["md"], w=358, h=200, sh="fixed", sv="hug", kind="component", **yel)
    lihat = lambda t_, ic: F("Lihat", [T("LihatTeks", t_, TEXT["sm"], W_SEMI, C["tol_blue"]), icon(ic, C["tol_blue"], size=16)], layout="horizontal", gap=SP["1"], cross="center", sh="hug", sv="hug")
    btns = F("Tombol", [], layout="horizontal", gap=SP["2"], cross="center", w=326, h=48, sh="fill", sv="hug")
    if state == "HPTertutup":
        return F("ApprovalPanel v4", [judul("triangle-alert", C["tol_yellow"], TITLE_G2), lihat("Lihat yang dikirim", "chevron-down"), nominal_hp(), irr(), btns], **hp)
    return F("ApprovalPanel v4", [judul("triangle-alert", C["tol_yellow"], TITLE_G2), lihat("Sembunyikan", "chevron-up"), blok("Yang dikirim ke marketplace", PAYLOAD_G2), kunci(),
                                  F("Setelah", [T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"]), T("Setelah", SETELAH_G2, TEXT["sm"], W_REG, C["n900"], wrap=True)],
                                    layout="vertical", gap=SP["1"], sh="fill", sv="hug"), nominal_hp(), irr(), btns], **hp)
def nominal_hp():
    return F("Nominal", [T("NominalLabel", "Nominal tawaran", TEXT["sm"], W_REG, C["n900"]),
                         F("NominalInput", [T("NominalIsi", "Rp 19.200", TEXT["md"], W_REG, C["n900"], tnum=True)], layout="horizontal", cross="center", pad=[0, SP["3"], 0, SP["3"]],
                           fill=C["n0"], stroke=C["n200"], radius=R["md"], w=120, h=40, sh="fixed", sv="fixed"),
                         T("NominalPersen", "30% dari nilai barang", TEXT["sm"], W_REG, C["n600"])], layout="horizontal", gap=SP["2"], cross="center", wrap=True, crossGap=SP["1"], pad=[SP["1"], 0, 0, 0], sh="fill", sv="hug")
AP_STATES = ["Siap", "Menyiapkan", "Mengirim", "NominalSalah", "BelumTerkirim", "Kedaluwarsa", "KasusBerubah", "G3", "HPTertutup", "HPTerbuka"]
env.y = y
ap_id, _ap_ids, ap_maps = env.vset("ApprovalPanel v4", [(f"State={s}", ap_state(s)) for s in AP_STATES], direction="vertical", gap=16, wrap_w=1600,
    text_props={"Pertanyaan": (TITLE_G2, "Pertanyaan"), "Jalankan": (PAYLOAD_G2, "Jalankan"), "JalankanLabel": ("Yang dikirim ke marketplace", "JalankanLabel"),
                "Setelah": (SETELAH_G2, "Setelah"), "Pesan": ("Marketplace tidak menjawab dalam 10 detik.", "Pesan"),
                "NominalIsi": ("Rp 19.200", "NominalIsi"), "NominalPersen": ("30% dari nilai barang", ["NominalPersen", "NominalPesan"]),
                "KunciKode": ("4d26064a,", "KunciKode"), "KunciTtl": ("29:59", "KunciTtl")},
    bool_props={"TampilNominal": (False, "Nominal"), "TampilTidakBisaDitarik": (True, "TidakBisaDitarik"), "TampilKunci": (True, "Kunci")})
# tombol per varian (instance Button bersarang: urutan = Approve/Primary, [Neutral], Reject)
BTNS = {"Siap": [("Approve", "Ajukan banding"), ("Reject", "Batal")], "Menyiapkan": [("Approve", "Menyiapkan…"), ("Reject", "Batal")],
        "Mengirim": [("Approve", "Mengirim…"), ("Reject", "Batal")], "NominalSalah": [("Approve", "Kirim tawaran Rp90.000"), ("Reject", "Batal")],
        "BelumTerkirim": [("Primary", "Coba lagi"), ("Reject", "Batal")], "Kedaluwarsa": [("Primary", "Siapkan ulang"), ("Reject", "Batal")],
        "KasusBerubah": [("Primary", "Muat ulang kasus")], "G3": [("Approve", "Setujui Rp25.600"), ("Neutral", "Ajukan banding"), ("Reject", "Batal")],
        "HPTertutup": [("Approve", "Ajukan banding"), ("Reject", "Batal")], "HPTerbuka": [("Approve", "Ajukan banding"), ("Reject", "Batal")]}
for s_, m in zip(AP_STATES, ap_maps):
    for k, (st_, lb) in enumerate(BTNS[s_]):
        i = nested(one(m, "Tombol"), BTN, {"State": st_, "Label": lb})
        if s_.startswith("HP"):
            b.do("node.set", {"ids": [i], "sizingH": "fill"})
        elif (s_ in ("Menyiapkan",) and k == 0) or (s_ == "NominalSalah" and k == 0):
            b.do("node.set", {"ids": [i], "opacity": 0.55})
        elif s_ == "Mengirim":
            b.do("node.set", {"ids": [i], "opacity": 0.75 if k == 0 else 0.55})
y = env.y
advance(ap_id)

# ================= GoogleButton =================
section("GoogleButton", "1 komponen · tinggi 48 · pil · lebar penuh · warna netral (latar neutral.0, garis neutral.400, teks neutral.900) · slot logo 20 px KOSONG bergaris putus-putus: di aplikasi asli dipakai tombol resmi Google, logo tidak digambar")
gb_spec = F("GoogleButton", [
    F("SlotLogo", w=20, h=20, sh="fixed", sv="fixed", stroke=C["n400"], sw=1, radius=R["sm"], dashes=[3, 3]),
    T("Label", "Masuk dengan Google", TEXT["md"], W_SEMI, C["n900"])],
    layout="horizontal", gap=SP["3"], main="center", cross="center", fill=C["n0"], stroke=C["n400"], radius=R["pill"], w=400, h=48, sh="fixed", sv="fixed", kind="component")
gb_id, gbm = make_component(b, gb_spec, 64, y)
b.do("component.addProperty", {"id": gb_id, "name": "Label", "type": "text", "layer": one(gbm, "Label"), "default": "Masuk dengan Google"})
advance(gb_id)

# ================= PermissionList =================
section("PermissionList", "1 komponen · dua kolom · kiri \"Yang bisa dilakukan ReturJaga\": check hijau + teks neutral.900 · kanan \"Yang tidak bisa\": x + teks neutral.600")
def perm_item(icon_name, icon_col, text, text_col):
    return F("Item", [icon(icon_name, icon_col), T("ItemTeks", text, TEXT["sm"], W_REG, text_col, wrap=True)], layout="horizontal", gap=SP["3"], cross="min", w=280, h=22, sh="fill", sv="hug")
def perm_col(name, title, items, icon_name, icon_col, text_col):
    return F(name, [T(name + "Judul", title, TEXT["sm"], W_SEMI, C["n900"], wrap=True),
                    F(name + "Daftar", [perm_item(icon_name, icon_col, t, text_col) for t in items], layout="vertical", gap=SP["3"], w=280, h=120, sh="fill", sv="hug")],
             layout="vertical", gap=SP["3"], w=280, h=160, sh="fill", sv="hug")
perm_spec = F("PermissionList", [
    perm_col("Bisa", "Yang bisa dilakukan ReturJaga", ["Melihat daftar dan detail retur", "Mengirim jawaban retur, hanya setelah kamu menekan setuju",
                                                       "Mengunggah bukti saat kamu mengajukan banding"], "check", C["tol_green"], C["n900"]),
    perm_col("Tidak", "Yang tidak bisa", ["Mengubah harga, stok, atau produk", "Menarik atau memindahkan saldo", "Membalas chat pembeli"], "x", C["n600"], C["n600"])],
    layout="horizontal", gap=SP["6"], pad=SP["6"], cross="min", w=656, h=200, sh="fixed", sv="hug", kind="component")
perm_id, _ = make_component(b, perm_spec, 64, y)
advance(perm_id)

# ================= MarketplaceCard =================
section("MarketplaceCard", "State · Belum terhubung · Menunggu izin (tombol biru redup) · Terhubung (badan = kotak sukses) · Pengaturan (v4: sudah terhubung, tautan merah \"Putus koneksi\") · baris \"Server tiruan, mengikuti format Shopee Returns API\" di bawah \"Shopee\" · logo = kotak 40 px bertuliskan \"Logo\" (logo Shopee tidak digambar)")
def mk_card(state):
    logo = F("Logo", [T("LogoTeks", "Logo", TEXT["xs"], W_SEMI, C["n600"])], layout="horizontal", main="center", cross="center", fill=C["n100"], radius=R["md"], w=40, h=40, sh="fixed", sv="fixed")
    info = F("Info", [T("Nama", "Shopee", TEXT["md"], W_SEMI, C["n900"]),
                      T("Status", "Rumah Rapi terhubung" if state in ("Terhubung", "Pengaturan") else "Belum terhubung", TEXT["sm"], W_REG, C["n600"]),
                      T("Sim", "Server tiruan, mengikuti format Shopee Returns API", TEXT["xs"], W_REG, C["n600"])],   # v4 keputusan #7: satu-satunya keterangan simulasi
             layout="vertical", gap=0, w=300, h=60, sh="fill", sv="hug")
    kepala = F("Kepala", [logo, info] + ([] if state == "Terhubung" else [F("SlotTombol", layout="vertical", w=200, h=48, sh="hug", sv="hug")]),
               layout="horizontal", gap=SP["4"], cross="center", pad=[SP["4"], SP["6"], SP["4"], SP["6"]], minHeight=80, w=656, h=80, sh="fill", sv="hug", **side(bottom=1))
    if state == "Terhubung":
        badan = F("Sukses", [
            F("Lingkaran", [icon("check", C["tol_green"])], layout="horizontal", main="center", cross="center", fill=C["tint_green"], radius=R["pill"], w=40, h=40, sh="fixed", sv="fixed"),
            F("Teks", [T("SuksesJudul", "5 retur ditemukan", TEXT["md"], W_SEMI, C["n900"]),
                       T("SuksesIsi", "3 di antaranya menunggu keputusanmu, 1 tinggal kurang dari 2 jam.", TEXT["sm"], W_REG, C["n600"], wrap=True)],
              layout="vertical", gap=0, w=300, h=60, sh="fill", sv="hug"),
            F("SlotLihat", layout="vertical", w=200, h=48, sh="hug", sv="hug")],
            layout="horizontal", gap=SP["4"], cross="center", pad=SP["6"], w=656, h=88, sh="fill", sv="hug")
        kids = [kepala, badan]
    elif state == "Pengaturan":
        kaki = F("Kaki", [T("KakiTeks", "Kamu bisa memutus koneksi kapan saja. Retur yang sedang diproses tetap tercatat di marketplace.", TEXT["sm"], W_REG, C["n800"]),
                          T("PutusKoneksi", "Putus koneksi", TEXT["sm"], W_SEMI, C["tol_red"], textDecoration="underline")],
                 layout="horizontal", gap=SP["1"], wrap=True, crossGap=SP["1"], cross="center", pad=[SP["4"], SP["6"], SP["4"], SP["6"]], fill=C["n50"], w=656, h=52, sh="fill", sv="hug", **side(top=1))
        kids = [kepala, F("SlotPermission", layout="vertical", w=656, h=200, sh="fill", sv="hug"), kaki]
    else:
        kaki = F("Kaki", [T("KakiTeks", "Kamu akan dibawa ke halaman Shopee untuk memberi izin, lalu kembali ke sini.", TEXT["sm"], W_REG, C["n800"], wrap=True)],
                 layout="vertical", pad=[SP["4"], SP["6"], SP["4"], SP["6"]], fill=C["n50"], w=656, h=52, sh="fill", sv="hug", **side(top=1))
        kids = [kepala, F("SlotPermission", layout="vertical", w=656, h=200, sh="fill", sv="hug"), kaki]
    return F("MarketplaceCard", kids, layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=656, h=360, sh="fixed", sv="hug", kind="component")
mk_states = ["Belum terhubung", "Menunggu izin", "Terhubung", "Pengaturan"]
mk_set, mk_ids, mk_maps = make_set(b, "MarketplaceCard", "State", [(st, mk_card(st)) for st in mk_states], 64, y,
                                   text_props={"Status": ("Belum terhubung", "Status")}, gap=24, direction="vertical")
for st, m in zip(mk_states, mk_maps):
    if st == "Terhubung":
        nested(one(m, "SlotLihat"), BTN, {"State": "Primary", "Label": "Lihat antrean"})
    else:
        btn = nested(one(m, "SlotTombol"), BTN, {"State": "Neutral" if st == "Pengaturan" else "Primary",
                                                 "Label": {"Belum terhubung": "Hubungkan Shopee", "Menunggu izin": "Menunggu izin dari Shopee…", "Pengaturan": "Kembali ke antrean"}[st]})
        if st == "Menunggu izin":
            b.do("node.set", {"ids": [btn], "opacity": 0.7})
        pl = nested(one(m, "SlotPermission"), perm_id, {})
        b.do("node.set", {"ids": [pl], "sizingH": "fill"})
advance(mk_set)

# ================= InstallCard =================
section("InstallCard", "State · Default · Instruksi (baris tambahan cara pasang) · neutral.100 tanpa garis · tombol 40 px: \"Pasang\" biru, \"Nanti\" netral · hanya di bawah antrean")
def install(state):
    isi = [T("Judul", "Pasang ReturJaga di HP", TEXT["md"], W_SEMI, C["n900"], wrap=True),
           T("Keterangan", "Buka antrean retur langsung dari layar utama, tanpa mencari tab browser.", TEXT["sm"], W_REG, C["n600"], wrap=True)]
    if state == "Instruksi":
        isi.append(F("CaraWrap", [T("Cara", "Di Chrome Android: menu titik tiga, lalu Instal aplikasi. Di iPhone: tombol Bagikan, lalu Tambah ke Layar Utama.",
                                    TEXT["sm"], W_REG, C["n800"], wrap=True)], layout="vertical", pad=[SP["1"], 0, 0, 0], w=500, h=28, sh="fill", sv="hug"))
    return F("InstallCard", [
        F("Ikon", [icon("smartphone", C["tol_blue"])], layout="horizontal", main="center", cross="center", fill=C["tint_blue"], radius=R["md"], w=40, h=40, sh="fixed", sv="fixed"),
        F("Isi", isi, layout="vertical", gap=0, w=700, h=60, sh="fill", sv="hug"),
        F("Aksi", layout="horizontal", gap=SP["2"], cross="center", w=200, h=40, sh="hug", sv="hug")],
        layout="horizontal", gap=SP["4"], cross="center", pad=[SP["4"], SP["6"], SP["4"], SP["6"]], fill=C["n100"], radius=R["md"], w=1200, h=80, sh="fixed", sv="hug", kind="component")
inst_set, _, inst_maps = make_set(b, "InstallCard", "State", [("Default", install("Default")), ("Instruksi", install("Instruksi"))], 64, y,
                                  text_props={"Judul": ("Pasang ReturJaga di HP", "Judul"), "Keterangan": ("Buka antrean retur langsung dari layar utama, tanpa mencari tab browser.", "Keterangan")},
                                  gap=24, direction="vertical")
for m in inst_maps:
    for state, label in [("Primary", "Pasang"), ("Neutral", "Nanti")]:
        i = nested(one(m, "Aksi"), BTN, {"State": state, "Label": label})
        b.do("node.set", {"ids": [i], "height": 40})
        b.do("node.set", {"ids": [text_in(i, "Label")], "fontSize": TEXT["sm"]})
advance(inst_set)

# ================= komponen kondisi layar v4 (kondisi.py): kolom kedua lembar, x = 1700 =================
b.do("node.set", {"ids": [bg], "height": y + 8})
bg2 = b.create(F("Background kondisi", w=SHEET_W, h=9000, sh="fixed", sv="fixed", fill=C["n50"], x=1700, y=0))["id"]
b.create(T("Title2", "Komponen kondisi layar (v4)", TEXT["xl"], W_SEMI, C["n900"], x=1764, y=48))
b.create(T("Sub2", "StateBlock, Callout, Toast, Modal, NetBanner, Skeleton, DoneBar, ResultPanel, CheckFailedPanel, HistoryTable, FilterChip, Upload*, TelegramCode, TelegramPreview, CaseHistory. Data contoh sintetis.",
           TEXT["sm"], W_REG, C["n600"], x=1764, y=84))
env.x0, env.y = 1700, 136
build_small(env)
build_lists(env)
build_upload_tg(env)
b.do("node.set", {"ids": [bg2], "height": env.y + 8})
b.do("select.none", {})
n = b.finish(OUT, os.path.join(DESIGN, "components-returjaga.figcraft"))
b.cleanup()
print(f"components-returjaga.json: {n} langkah, verifikasi run penuh OK")
subprocess.run(["figcraft-cli", "render", os.path.join(DESIGN, "components-returjaga.figcraft"), "-o",
                os.path.join(DESIGN, "components-returjaga.png"), "--page", "Komponen ReturJaga", "--scale", "1"], check=True)
