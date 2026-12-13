#!/usr/bin/env python3
"""Bangun layar ReturJaga di design/screens/ (--in components-returjaga.figcraft).
Tahap v3 (prompt v3 §4): S1 Antrean, S3-viewport, S7 Masuk, S8a/S8b Hubungkan toko, M3 Menu akun.
S2 dan S3 (penuh) ikut dibangun ulang karena memakai kerangka kasus yang sama dengan S3-viewport; ditinjau di tahap berikutnya.
S4–S6, S7m, M1, M2 belum dibuat (menunggu persetujuan).
Semua Button, StatusBadge, Countdown, AppHeader, CaseHero, CaseRow, InstallCard, EvidencePair, VerdictBar, OptionRow, FindingItem,
ProcessSummary, ApprovalPanel v3, GoogleButton, MarketplaceCard, AccountMenu adalah INSTANCE komponen, bukan gambar ulang.
Tata letak dan teks mengikuti design/references/returjaga-prototipe.html (kontainer 1376 px, isi 1312 px; antrean 1200 px).
Jalankan:  python3 design/tools/gen_screens.py s1 s3v s7 s8a s8b m3     (tanpa argumen: semua yang ada)
"""
import os, subprocess, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from fcb import Builder
from dsl import *
from comp import *
import proses_data as PD
from proses_ui import proses_list

BASE = os.path.join(DESIGN, "components-returjaga.figcraft")
SCR = os.path.join(DESIGN, "screens")
os.makedirs(SCR, exist_ok=True)
PAGE_MAX = 1376   # lebar kontainer maksimal; padding 32 -> isi 1312 px (antrean: 1200 px)


class Screen:
    def __init__(self, key, page, fname):
        self.b = Builder(BASE, os.path.join(DESIGN, ".build", "gs-" + key))
        self.c = self.b.components()
        self.page, self.fname, self.key = page, fname, key
        self.b.do("page.add", {"name": page})
        self.b.do("page.setBackground", {"color": C["n50"]})

    def inst(self, name, parent, props=None, **node):
        i = self.b.do("instance.create", {"component": self.c[name], "parent": parent})["id"]
        if props:
            self.b.do("instance.setProperties", {"ids": [i], "properties": props})
        if node:
            self.b.do("node.set", {"ids": [i], **node})
        return i

    def nested(self, inst_id):
        """instance anak -> {nama: [id,...]} (urut pembuatan)."""
        out = {}
        for i in sorted(self.b.find(inst_id, type="INSTANCE")):
            out.setdefault(self.b.do("node.get", {"id": i, "fields": ["name"]})["name"], []).append(i)
        return out

    def set_props(self, ids, props):
        self.b.do("instance.setProperties", {"ids": ids, "properties": props})

    def text_in(self, inst, name):
        for i in self.b.find(inst, type="text", name=name):
            if self.b.do("node.get", {"id": i, "fields": ["name"]})["name"] == name:
                return i
        raise KeyError(name)

    def header(self, slot, alert, store="Normal", active="Antrean", tg="Aktif", count=None, layout="Desktop"):
        """AppHeader v3. alert: True = UrgentAlert tampil (kasus kritis ada, dan layar ini bukan antrean / bukan kasus itu sendiri).
        tg: Aktif | Belum. count: angka di tab Antrean. layout: Desktop | HP."""
        i = self.inst("AppHeader", slot, {"Alert": "On" if alert else "Off", "Store": store, "Active": active, "Telegram": tg, "Layout": layout}, sizingH="fill")
        if count is not None:
            self.set_props([i], {"Jumlah": str(count)})
        return i

    def named(self, root, name, type=None):
        """id layer bernama persis `name` di dalam `root` (instance)."""
        kw = {"name": name}
        if type:
            kw["type"] = type
        out = [i for i in self.b.find(root, **kw) if self.b.do("node.get", {"id": i, "fields": ["name"]})["name"] == name]
        assert out, f"layer tidak ada: {name}"
        return out

    def hide(self, root, *names):
        for n in names:
            self.b.do("node.set", {"ids": self.named(root, n), "visible": False})

    def button_small(self, parent, state, label, **node):
        """Button 40 px / 14 px (InstallCard, kartu contoh S7)."""
        i = self.inst("Button", parent, {"State": state, "Label": label}, height=40, **node)
        self.b.do("node.set", {"ids": [self.text_in(i, "Label")], "fontSize": TEXT["sm"]})
        return i

    def finish(self):
        b = self.b
        b.do("select.none", {})
        out_json = os.path.join(SCR, self.fname + ".json")
        out_fc = os.path.join(SCR, self.fname + ".figcraft")
        n = b.finish(out_json, out_fc)
        b.cleanup()
        png = os.path.join(SCR, self.fname + ".png")
        subprocess.run(["figcraft-cli", "render", out_fc, "-o", png, "--page", self.page, "--scale", "1"], check=True)
        print(f"{self.fname}: {n} langkah, verifikasi run penuh OK")


def slot(name, w=1376, h=65):
    return F(name, layout="vertical", w=w, h=h, sh="fill", sv="hug")


# ======================== S1 — Antrean retur (+ M3: menu akun terbuka) ========================
# v4 (S1b): CaseRow v3 (kolom terakhir = Saran / Status), data dari prototipe v4: 5 retur menunggu, 4 di "Perlu keputusanmu", 2 diproses, 1 selesai.
QUEUE = [  # (kelompok, jenis, id, alasan, barang, nilai, label_terakhir, nilai_terakhir, (level, sisa, keterangan))
    ("RowsPerlu", "Saran", "R-01", "Barang tidak lengkap", "Botol minum 1 L + tutup", "Rp89.000", "Saran", "Ajukan banding", ("Dekat", "5 j 19 m", "sisa waktu respons")),
    ("RowsPerlu", "Saran", "R-04", "Warna tidak sesuai", "Sarung bantal katun, sage", "Rp64.000", "Saran", "Tawarkan refund 30%", ("Dekat", "9 j 04 m", "sisa waktu respons")),
    ("RowsPerlu", "Saran", "R-06", "Barang rusak", "Mangkuk keramik 18 cm", "Rp72.000", "Saran", "Tawarkan refund 30%", ("Dekat", "11 j 39 m", "sisa waktu respons")),
    ("RowsPerlu", "Saran", "R-07", "Barang tidak lengkap", "Set gelas kaca isi 6", "Rp96.000", "Saran", "Refund harga 1 gelas", ("Normal", "1 hari", "sisa waktu respons")),
    ("RowsProses", "Biru", "R-02", "Salah ukuran", "Sandal rumah, ukuran 40", "Rp55.000", "Status", "Sedang dicek", ("Normal", "1 h 3 j", "sisa waktu respons")),
    ("RowsProses", "Biru", "R-05", "Barang tidak diterima", "Rak bumbu 2 susun", "Rp112.000", "Status", "Banding diproses", ("Normal", "—", "menunggu keputusan marketplace")),
    ("RowsSelesai", "Hijau", "R-08", "Barang rusak", "Kaus kaki katun isi 3", "Rp45.000", "Status", "Selesai", ("Normal", "—", "retur diterima, 10 Des")),
]


def queue_rows(s, m, data, layout="Desktop"):
    b = s.b
    seen = set()
    for box, kind, idr, alasan, barang, nilai, ll, lv, (lvl, sisa, ket) in data:
        props = {"Status": kind, "Layout": layout, "Id": idr, "Alasan": alasan, "LastLabel": ll if layout == "Desktop" else ll + ":", "LastValue": lv}
        if layout == "Desktop":
            props.update({"Barang": barang, "Nilai": nilai})
        i = s.inst("CaseRow", one(m, box), props, sizingH="fill")
        if box not in seen:       # baris pertama tiap kelompok: tanpa garis atas
            b.do("node.set", {"ids": [i], "strokeTopWeight": 0}); seen.add(box)
        cd = s.nested(i)["Countdown"]
        s.set_props(cd, {"Level": lvl, "Sisa": sisa, "Keterangan": ket})
        s.b.do("node.set", {"ids": cd, "sizingH": "fill"})      # keterangan panjang ("menunggu keputusan marketplace") membungkus, tidak terpotong
        s.b.do("node.set", {"ids": [s.text_in(cd[0], "Keterangan")], "sizingH": "fill", "textAutoResize": "height"})


def s1(menu=False, key=None):
    s = Screen("m3" if menu else "s1", "M3 Menu akun" if menu else "S1 Antrean", "m3-menu-akun" if menu else "s1-antrean")
    b = s.b
    def group(title, content):
        return F("Grup " + title, [T("GrupJudul " + title, title, TEXT["lg"], W_SEMI, C["n900"]), content],
                 layout="vertical", gap=SP["3"], w=1200, h=200, sh="fill", sv="hug")
    def rows(name):
        return F(name, layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=1200, h=160, sh="fill", sv="hug")
    spec = F("M3 Menu akun" if menu else "S1b Antrean retur", [
        slot("SlotHeader"),
        F("Isi", [F("Antrean", [
            F("Kepala", [T("Judul", "Antrean retur", TEXT["2xl"], W_SEMI, C["n900"]),
                         T("Ringkasan", "5 retur menunggu keputusanmu, 1 di antaranya tinggal kurang dari 2 jam.", TEXT["md"], W_REG, C["n800"], wrap=True)],
              layout="vertical", gap=SP["2"], w=1200, h=80, sh="fill", sv="hug"),
            group("Paling mendesak", slot("SlotHero", 1200, 182)),
            group("Perlu keputusanmu (4)", rows("RowsPerlu")),
            group("Sedang diproses (2)", rows("RowsProses")),
            group("Selesai (1)", rows("RowsSelesai")),
            # ajakan pasang: paling bawah, setelah semua kelompok (jarak 48 = gap 32 + pad 16)
            F("InstallWrap", [slot("SlotInstall", 1200, 80)], layout="vertical", pad=[SP["4"], 0, 0, 0], w=1200, h=96, sh="fill", sv="hug")],
            layout="vertical", gap=SP["8"], w=1200, h=800, sh="fixed", sv="hug")],
          layout="vertical", pad=[SP["6"], SP["8"], SP["12"], SP["8"]], w=1376, h=800, sh="fill", sv="hug", maxWidth=PAGE_MAX)],
        layout="vertical", cross="center", fill=C["n50"], w=1440, h=900, sh="fixed", sv="hug", x=0, y=0)
    res = b.create(spec); m = idmap(spec, res)
    s.header(one(m, "SlotHeader"), alert=False, count=5)   # kasus kritis (R-03) sudah di CaseHero di halaman ini
    hero = s.inst("CaseHero", one(m, "SlotHero"), {"Saran": "Saran: Terima retur. Video unboxing pembeli lengkap dan lampunya memang retak."}, sizingH="fill")
    b.do("node.set", {"ids": [s.text_in(hero, "Saran")], "fontWeight": W_REG, "start": 0, "end": 80})
    b.do("node.set", {"ids": [s.text_in(hero, "Saran")], "fontWeight": W_SEMI, "start": 7, "end": 19})
    queue_rows(s, m, QUEUE)
    s.inst("InstallCard", one(m, "SlotInstall"), {"State": "Default"}, sizingH="fill")
    if menu:   # popover di bawah avatar: kanan sejajar tepi isi (1376), 4 px di bawah avatar
        s.inst("AccountMenu", res["id"], None, absolute=True, x=1440 - 64 - 280, y=60)
    s.finish()


def m3():
    s1(menu=True)


# ======================== S2 / S3 — Kasus R-01 ========================
OPTIONS_R01 = [("Default", "Terima retur", "Rp89.000", "Tanpa bukti, hari ini", "Kasus langsung selesai, tapi kamu tanggung seluruh nilai barang."),
               ("Default", "Tawarkan refund 30%", "Rp26.700", "Sedang, 1–2 hari kerja", "Kalau pembeli menolak, kamu masih bisa ajukan banding."),
               ("Suggested", "Ajukan banding", "Rp0", "Kuat, 5–7 hari kerja", "Rp89.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.")]
FINDINGS_R01 = [("Seller", "Di video packing detik 0:14 tutupnya ikut dikemas", "Dari video packing 0:14, jelas, menguatkan posisimu"),
                ("Buyer", "Foto pembeli cuma memperlihatkan botol, tanpa video unboxing", "Dari foto pembeli, cukup jelas, menguatkan posisi pembeli"),
                ("Netral", "Retur diajukan sehari setelah barang diterima", "Dari data retur, jelas, tidak memihak")]


def meta_item(label, value, mono=False, bold=True):
    return F("Meta " + label, [T("MetaLabel " + label, label, TEXT["sm"], W_REG, C["n600"]),
                               T("MetaNilai " + label, value, TEXT["sm"], W_SEMI if bold else W_REG, C["n900"] if bold else C["n600"], mono=mono, tnum=not mono)],
             layout="horizontal", gap=SP["1"], cross="baseline")


def case_content(fixed_width):
    """Isi layar kasus R-01 (tanpa gerbang). fixed_width=True: lebar 1440 tetap (untuk bingkai viewport)."""
    back = F("Kembali", [icon("arrow-left", C["tol_blue"]), T("KembaliTeks", "Antrean retur", TEXT["sm"], W_SEMI, C["tol_blue"])],
             layout="horizontal", gap=SP["2"], cross="center")
    meta = F("Meta", [meta_item("Kasus", "R-01", mono=True), meta_item("Barang", "Botol minum 1 L + tutup"), meta_item("Nilai", "Rp89.000"),
                      meta_item("Pesanan", "261209HC4P7R1D", mono=True, bold=False), meta_item("Pembeli", "n***a")],
             layout="horizontal", gap=SP["6"], crossGap=SP["1"], wrap=True, w=800, h=20, sh="fill", sv="hug")
    head = F("Kepala", [
        F("Judul", [T("JudulKasus", "Pembeli bilang tutup botolnya tidak ada", TEXT["2xl"], W_SEMI, C["n900"], wrap=True), meta],
          layout="vertical", gap=SP["2"], w=800, h=80, sh="fill", sv="hug"),
        F("Jam", layout="horizontal", gap=SP["4"], cross="center", sh="hug", sv="hug")],
        layout="horizontal", gap=SP["6"], main="spaceBetween", cross="max", pad=[0, 0, SP["2"], 0], w=1312, h=90, sh="fill", sv="hug")
    kiri = F("Kiri", [F("SlotBukti", layout="vertical", w=758, h=520, sh="fill", sv="hug"),
                      F("SecProses", [T("SecJudul Proses", "Proses", TEXT["lg"], W_SEMI, C["n900"]), F("Daftar", layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=758, h=300, sh="fill", sv="hug")],
                        layout="vertical", gap=SP["3"], w=758, h=400, sh="fill", sv="hug")],
             layout="vertical", gap=SP["8"], w=758, h=600, sh="fixed", sv="hug")
    colh = F("KolomJudul", [T("KolPilihan", "Pilihan", TEXT["xs"], W_REG, C["n600"], wrap=True),
                            T("KolRugi", "Rugi", TEXT["xs"], W_REG, C["n600"], w=130, align="right"),
                            T("KolBukti", "Bukti, lama proses", TEXT["xs"], W_REG, C["n600"], w=124)],
             layout="horizontal", gap=SP["4"], pad=[0, SP["4"], SP["1"], SP["4"]], w=522, h=20, sh="fill", sv="hug")
    kanan = F("Kanan", [
        F("SlotSaran", layout="vertical", w=522, h=220, sh="fill", sv="hug"),
        F("SecPilihan", [T("PilihanJudul", "Pilihan", TEXT["lg"], W_SEMI, C["n900"]),
                         F("Tabel", [colh, F("Opsi", layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=522, h=300, sh="fill", sv="hug")],
                           layout="vertical", w=522, h=330, sh="fill", sv="hug")],
          layout="vertical", gap=SP["3"], w=522, h=380, sh="fill", sv="hug"),
        F("SecTemuan", [T("TemuanJudul", "Yang ditemukan", TEXT["lg"], W_SEMI, C["n900"]), F("Temuan", layout="vertical", w=522, h=210, sh="fill", sv="hug")],
          layout="vertical", gap=SP["3"], w=522, h=260, sh="fill", sv="hug")],
        layout="vertical", gap=SP["8"], w=522, h=900, sh="fill", sv="hug")
    isi = F("Isi", [back, head, F("Grid", [kiri, kanan], layout="horizontal", gap=SP["8"], cross="min", w=1312, h=900, sh="fill", sv="hug")],
            layout="vertical", gap=SP["4"], pad=[SP["6"], SP["8"], SP["12"], SP["8"]], w=1376, h=900, sh="fill", sv="hug", maxWidth=PAGE_MAX)
    return F("Konten", [slot("SlotHeader"), isi], layout="vertical", cross="center", w=1440, h=900, sh="fixed" if fixed_width else "fill", sv="hug",
             **({"x": 0, "y": 0} if fixed_width else {}))


def fill_case_r01(s, m):
    """Isi instance ke dalam kerangka case_content. Semua komponen memakai isi bawaan R-01 kecuali yang di bawah."""
    b = s.b
    s.header(one(m, "SlotHeader"), alert=True, count=5)                # R-03 masih kritis dan kita tidak sedang membukanya
    cd = s.inst("Countdown", one(m, "Jam"), {"Level": "Dekat", "Sisa": "5 j 20 m", "Keterangan": "sisa waktu respons"})
    b.do("node.set", {"ids": [s.text_in(cd, "Sisa")], "fontSize": TEXT["2xl"]})
    s.inst("StatusBadge", one(m, "Jam"), {"Status": "Pending", "Label": "Perlu keputusanmu"})
    s.inst("EvidencePair", one(m, "SlotBukti"))                    # bawaan = R-01: Tidak cocok, detik 0:14 dan 0:21 dirujuk
    proses_list(s, one(m, "Daftar"), PD.waiting("R-01"))
    s.inst("VerdictBar", one(m, "SlotSaran"), sizingH="fill")      # bawaan = "Ajukan banding"
    for k, (st, nama, rugi, bukti, ket) in enumerate(OPTIONS_R01):
        i = s.inst("OptionRow", one(m, "Opsi"), {"State": st, "Nama": nama, "Rugi": rugi, "Bukti": bukti, "Keterangan": ket}, sizingH="fill")
        if k == 0:
            b.do("node.set", {"ids": [i], "strokeTopWeight": 0})   # baris pertama: tanpa garis atas
    for sup, klaim, sumber in FINDINGS_R01:
        s.inst("FindingItem", one(m, "Temuan"), {"Supports": sup, "Pernyataan": klaim, "Sumber": sumber}, sizingH="fill")


def dock_spec(fixed_width, y=0):
    return F("Dock", [F("SlotGerbang", layout="vertical", w=1376, h=150, sh="fill", sv="hug")], layout="vertical",
             pad=[SP["3"], SP["8"], SP["3"], SP["8"]], fill=C["n50"], w=1440, h=180, sh="fixed" if fixed_width else "fill", sv="hug",
             **side(top=1), **({"x": 0, "y": y} if fixed_width else {}))


def s2():
    s = Screen("s2", "S2 Kasus R-01", "s2-berkas-r01")
    spec = F("S2 Kasus R-01", [case_content(False)], layout="vertical", fill=C["n50"], w=1440, h=900, sh="fixed", sv="hug", x=0, y=0)
    res = s.b.create(spec); m = idmap(spec, res)
    fill_case_r01(s, m)
    s.finish()


def s3():
    s = Screen("s3", "S3 Kasus R-01 + gerbang", "s3-berkas-r01-g2")
    spec = F("S3 Kasus R-01 + gerbang", [case_content(False), dock_spec(False)], layout="vertical", fill=C["n50"], w=1440, h=900, sh="fixed", sv="hug", x=0, y=0)
    res = s.b.create(spec); m = idmap(spec, res)
    fill_case_r01(s, m)
    s.inst("ApprovalPanel v5", one(m, "SlotGerbang"), sizingH="fill")   # bawaan = gerbang R-01 (returns.dispute + returns.upload_proof)
    s.finish()


def s3v():
    """Layar pertama S3 apa adanya di viewport 1440×900: panel menempel di bawah, isi di belakangnya terpotong."""
    s = Screen("s3v", "S3 viewport", "s3-viewport")
    dock = dock_spec(True, y=700)
    spec = F("S3 viewport 1440x900", [case_content(True), dock], fill=C["n50"], clip=True, w=1440, h=900, sh="fixed", sv="fixed", x=0, y=0)
    res = s.b.create(spec); m = idmap(spec, res)
    fill_case_r01(s, m)
    s.inst("ApprovalPanel v5", one(m, "SlotGerbang"), sizingH="fill")
    h = s.b.do("node.get", {"id": one(m, "Dock"), "fields": ["height"]})["height"]
    s.b.do("node.set", {"ids": [one(m, "Dock")], "y": 900 - h})
    s.finish()


# ======================== S7 — Masuk (desktop) ========================
def demo_gambar(name, icon_name, caption, ref):
    """Gambar bukti kecil 4:3 (placeholder: kotak neutral.100 + ikon + label "contoh"). Dirujuk = garis biru 2 px."""
    box = F(name, [icon(icon_name, C["n400"], size=24), tag_contoh(name + "Contoh", SP["2"], 150 - SP["2"] - 23)],
            layout="vertical", main="center", cross="center", fill=C["n100"], stroke=C["blue"] if ref else C["n200"], sw=BORDER_STRONG if ref else 1,
            strokeAlign="inside", radius=R["sm"], w=200, h=150, sh="fill", sv="fixed")
    return F(name + "Kolom", [box, T(name + "Cap", caption, TEXT["xs"], W_REG, C["n600"])], layout="vertical", gap=SP["1"], w=200, h=180, sh="fill", sv="hug")


def s7():
    s = Screen("s7", "S7 Masuk", "s7-masuk")
    b = s.b
    LEGAL = ("Dengan masuk, kamu menyetujui Ketentuan layanan dan Kebijakan privasi ReturJaga. "
             "Dari akun Google-mu, kami hanya membaca nama, email, dan foto profil.")
    kartu = F("Contoh", [
        F("Pasangan", [demo_gambar("Foto", "image", "Foto dari pembeli", False),
                       F("Pil", [T("PilTeks", "Tidak cocok", TEXT["xs"], W_SEMI, C["n900"])], layout="horizontal", main="center", cross="center",
                         pad=[SP["1"], SP["3"], SP["1"], SP["3"]], fill=C["n0"], stroke=C["n200"], radius=R["pill"], sh="hug", sv="hug"),
                       demo_gambar("Video", "video", "Video packing, detik 0:14", True)],
          layout="horizontal", gap=SP["3"], cross="center", w=512, h=180, sh="fill", sv="hug"),
        F("Saran", [F("SaranTeks", [T("SaranLabel", "Saran ReturJaga", TEXT["xs"], W_REG, C["n600"]), T("SaranJudul", "Ajukan banding", TEXT["md"], W_SEMI, C["n900"])],
                      layout="vertical", gap=0), F("SlotAjukan", layout="horizontal", w=140, h=40, sh="hug", sv="hug")],
          layout="horizontal", main="spaceBetween", cross="center", pad=[SP["4"], 0, 0, 0], w=512, h=60, sh="fill", sv="hug", **side(top=1))],
        layout="vertical", gap=SP["4"], pad=SP["6"], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=560, h=300, sh="fixed", sv="hug")
    kiri = F("Kiri", [
        brand("BrandKiri"),
        F("Tengah", [F("Judul", [T("H2a", "Pembeli bilang tutupnya tidak ada.", TEXT["2xl"], W_SEMI, C["n900"], wrap=True),
                                 T("H2b", "Video packing-mu bilang lain.", TEXT["2xl"], W_SEMI, C["n600"], wrap=True)], layout="vertical", gap=0, w=560, h=80, sh="fixed", sv="hug"),
                     kartu], layout="vertical", gap=SP["6"], w=560, h=420, sh="hug", sv="hug"),
        T("Penutup", "ReturJaga menyiapkan jawaban retur dan buktinya. Tidak ada yang dikirim ke marketplace sebelum kamu menekan tombolnya.", TEXT["sm"], W_REG, C["n600"], w=520)],
        layout="vertical", main="spaceBetween", pad=SP["12"], fill=C["n100"], w=754, h=900, sh="fixed", sv="fill")
    kolom = F("Kolom", [
        F("BrandWrap", [brand("BrandKanan")], layout="vertical", pad=[0, 0, SP["8"], 0], sh="fill", sv="hug", w=400, h=60),
        T("Judul", "Masuk", TEXT["2xl"], W_SEMI, C["n900"]),
        F("KetWrap", [T("Ket", "Pakai akun Google yang kamu gunakan untuk mengurus toko.", TEXT["md"], W_REG, C["n600"], wrap=True)],
          layout="vertical", pad=[SP["2"], 0, SP["8"], 0], w=400, h=80, sh="fill", sv="hug"),
        slot("SlotGoogle", 400, 48),
        F("Atau", [F("GarisKiri", w=1, h=1, sh="fill", sv="fixed", fill=C["n200"]), T("AtauTeks", "atau", TEXT["sm"], W_REG, C["n600"]),
                   F("GarisKanan", w=1, h=1, sh="fill", sv="fixed", fill=C["n200"])],
          layout="horizontal", gap=SP["3"], cross="center", pad=[SP["6"], 0, SP["6"], 0], w=400, h=60, sh="fill", sv="hug"),
        slot("SlotDemo", 400, 48),
        F("HintWrap", [T("Hint", "Tanpa akun. Ada 5 retur contoh yang bisa langsung kamu putuskan.", TEXT["sm"], W_REG, C["n600"], wrap=True, align="center")],
          layout="vertical", pad=[SP["2"], 0, 0, 0], w=400, h=60, sh="fill", sv="hug"),
        F("LegalWrap", [F("Legal", [T("LegalTeks", LEGAL, TEXT["xs"], W_REG, C["n600"], wrap=True)], layout="vertical", pad=[SP["4"], 0, 0, 0], w=400, h=80, sh="fill", sv="hug", **side(top=1))],
          layout="vertical", pad=[SP["8"], 0, 0, 0], w=400, h=120, sh="fill", sv="hug")],
        layout="vertical", gap=0, w=400, h=520, sh="fixed", sv="hug")
    kanan = F("Kanan", [kolom], layout="vertical", main="center", cross="center", pad=[SP["12"], SP["8"], SP["12"], SP["8"]], fill=C["n50"], w=686, h=900, sh="fill", sv="fill")
    spec = F("S7 Masuk", [kiri, kanan], layout="horizontal", fill=C["n50"], w=1440, h=900, sh="fixed", sv="fixed", x=0, y=0)
    res = b.create(spec); m = idmap(spec, res)
    s.button_small(one(m, "SlotAjukan"), "Approve", "Ajukan banding")
    s.inst("GoogleButton", one(m, "SlotGoogle"), None, sizingH="fill")
    s.inst("Button", one(m, "SlotDemo"), {"State": "Neutral", "Label": "Coba dengan toko contoh"}, sizingH="fill")
    # tautan di teks persetujuan: garis bawah + warna neutral.800
    for frag in ("Ketentuan layanan", "Kebijakan privasi"):
        a = LEGAL.index(frag)
        b.do("node.set", {"ids": [one(m, "LegalTeks")], "textDecoration": "underline", "start": a, "end": a + len(frag)})
        b.do("node.set", {"ids": [one(m, "LegalTeks")], "fill": C["n800"], "start": a, "end": a + len(frag)})
    s.finish()


# ======================== S8a / S8b — Hubungkan toko ========================
def s8(connected):
    s = Screen("s8b" if connected else "s8a", "S8b Hubungkan toko terhubung" if connected else "S8a Hubungkan toko", "s8b-hubungkan-terhubung" if connected else "s8a-hubungkan-belum")
    b = s.b
    isi = F("Konten", [
        F("Atas", [brand("BrandAtas"), T("Langkah", "Langkah 2 dari 3", TEXT["sm"], W_REG, C["n600"])], layout="horizontal", main="spaceBetween", cross="center",
          pad=[0, 0, SP["12"], 0], w=600, h=76, sh="fill", sv="hug"),
        T("Judul", "Hubungkan tokomu", TEXT["2xl"], W_SEMI, C["n900"], wrap=True, align="center"),
        F("KetWrap", [T("Ket", "ReturJaga membaca retur yang masuk ke tokomu dan menyiapkan jawabannya. Jawaban baru dikirim ke marketplace setelah kamu menyetujuinya.",
                        TEXT["md"], W_REG, C["n600"], wrap=True, align="center")], layout="vertical", pad=[SP["2"], 0, SP["6"], 0], w=600, h=90, sh="fill", sv="hug"),
        slot("SlotKartu", 600, 360)],
        layout="vertical", pad=[SP["12"], SP["8"], SP["12"], SP["8"]], w=664, h=700, sh="fixed", sv="hug")   # kolom satu tugas: isi maksimal 600 px, di tengah (DESIGN.md #17)
    spec = F("S8b Hubungkan toko (terhubung)" if connected else "S8a Hubungkan toko (belum terhubung)", [isi],
             layout="vertical", cross="center", fill=C["n50"], w=1440, h=900, sh="fixed", sv="fixed", x=0, y=0)
    res = b.create(spec); m = idmap(spec, res)
    if connected:
        s.inst("MarketplaceCard", one(m, "SlotKartu"), {"State": "Terhubung", "Status": "Rumah Rapi terhubung"}, sizingH="fill")
    else:
        s.inst("MarketplaceCard", one(m, "SlotKartu"), {"State": "Belum terhubung", "Status": "Belum terhubung"}, sizingH="fill")
    s.finish()


def s8a(): s8(False)
def s8b(): s8(True)


if __name__ == "__main__":
    todo = sys.argv[1:] or ["s1", "s2", "s3", "s3v", "s8b", "m3"]   # s7 (Masuk) dan s8a (Hubungkan, belum terhubung) diganti p10 dan p11 di gen_proses.py
    for k in todo:
        globals()[k]()
