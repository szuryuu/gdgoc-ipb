#!/usr/bin/env python3
"""Layar v5 di design/screens/ (--in components-returjaga.figcraft): linimasa Proses di halaman kasus, panel persetujuan dalam bahasa seller,
Riwayat dengan "Lihat proses", halaman satu tugas (rata tengah), blok kondisi (di tengah area main). Desktop 1280 dan mobile 390 dalam satu berkas
(desktop di kiri, mobile di kanan). Semua komponen adalah INSTANCE. Data contoh sintetis, cocok dengan web/js/fixtures.js.
Jalankan:  python3 design/tools/gen_proses.py p1 p2 ...   (tanpa argumen: semua)"""
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from gen_kondisi import *
import proses_data as PD
from proses_ui import proses_list, detail_on

W_D, W_M, GAP_FRAMES = 1280, 390, 80
LEFT_W = 700
SCROLL_MARGIN = 96      # jarak bagian Proses dari tepi atas viewport saat digulir


# ---------------------------------------------------------------- kerangka halaman kasus (desktop 1280 dan mobile 390)
def head_nodes(d, hp):
    idr, barang, nilai, psn, pembeli = d["meta"]
    back = F("Kembali", [icon("arrow-left", C["tol_blue"]), T("KembaliTeks", "Antrean retur", TEXT["sm"], W_SEMI, C["tol_blue"])], layout="horizontal", gap=SP["2"], cross="center")
    meta = F("Meta", [meta_item("Kasus", idr, mono=True), meta_item("Barang", barang), meta_item("Nilai", nilai), meta_item("Pesanan", psn, mono=True, bold=False), meta_item("Pembeli", pembeli)],
             layout="horizontal", gap=SP["4"] if hp else SP["6"], crossGap=SP["1"], wrap=True, w=358 if hp else 800, h=80 if hp else 20, sh="fill", sv="hug")
    judul = T("JudulKasus", d["title"], TEXT["xl"] if hp else TEXT["2xl"], W_SEMI, C["n900"], wrap=True)
    return back, judul, meta


def case_spec(d, hp, y=0, pos=False):
    """Halaman kasus: desktop = kolom kiri (bukti, Proses) + kolom kanan (keputusan); mobile = bukti, keputusan, Proses (bisa dilipat)."""
    back, judul, meta = head_nodes(d, hp)
    sec_proses = F("SecProses", ([F("SlotFold", layout="vertical", w=358, h=48, sh="fill", sv="hug")] if hp else [sec_title("Proses")]) +
                   ([F("Daftar", layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=LEFT_W, h=300, sh="fill", sv="hug")] if d.get("proses_terbuka", True) else []),
                   layout="vertical", gap=SP["3"], w=LEFT_W, h=400, sh="fill", sv="hug")
    kanan_nodes = right_frames(d)
    if hp:
        w, pad = W_M, [SP["4"], SP["4"], SP["12"], SP["4"]]
        head = F("Kepala", [F("Judul", [judul, meta], layout="vertical", gap=SP["2"], w=358, h=140, sh="fill", sv="hug"),
                            F("Jam", layout="horizontal", gap=SP["3"], cross="center", sh="hug", sv="hug", pad=[SP["2"], 0, SP["2"], 0])],
                    layout="vertical", gap=SP["2"], w=358, h=200, sh="fill", sv="hug")
        isi = F("Isi", [back, head, F("SlotBukti", layout="vertical", w=358, h=700, sh="fill", sv="hug"),
                        F("Kanan", kanan_nodes, layout="vertical", gap=SP["8"], w=358, h=900, sh="fill", sv="hug"), sec_proses],
                layout="vertical", gap=SP["6"], pad=pad, w=w, h=800, sh="fill", sv="hug")
    else:
        w = W_D
        head = F("Kepala", [F("Judul", [judul, meta], layout="vertical", gap=SP["2"], w=800, h=80, sh="fill", sv="hug"), F("Jam", layout="horizontal", gap=SP["4"], cross="center", sh="hug", sv="hug")],
                 layout="horizontal", gap=SP["6"], main="spaceBetween", cross="max", pad=[0, 0, SP["2"], 0], w=W_D - 64, h=90, sh="fill", sv="hug")
        kiri = F("Kiri", [F("SlotBukti", layout="vertical", w=LEFT_W, h=520, sh="fill", sv="hug"), sec_proses], layout="vertical", gap=SP["8"], w=LEFT_W, h=900, sh="fixed", sv="hug")
        kanan = F("Kanan", kanan_nodes, layout="vertical", gap=SP["8"], w=W_D - 64 - LEFT_W - SP["8"], h=900, sh="fill", sv="hug")
        isi = F("Isi", [back, head, F("Grid", [kiri, kanan], layout="horizontal", gap=SP["8"], cross="min", w=W_D - 64, h=900, sh="fill", sv="hug")],
                layout="vertical", gap=SP["4"], pad=[SP["6"], SP["8"], SP["12"], SP["8"]], w=W_D, h=900, sh="fill", sv="hug")
    return F("Konten", [slot("SlotHeader", w, 65), isi], layout="vertical", w=w, h=900, sh="fixed", sv="hug", **({"x": 0, "y": y} if pos else {}))


def fill_case2(s, m, d, hp):
    b = s.b
    s.header(one(m, "SlotHeader"), alert=d.get("alert", not hp), active="Antrean", count=d.get("count"), layout="HP" if hp else "Desktop")
    lv, sisa, ket = d["clock"]
    cd = s.inst("Countdown", one(m, "Jam"), {"Level": lv, "Sisa": sisa, "Keterangan": ket})
    b.do("node.set", {"ids": [s.text_in(cd, "Sisa")], "fontSize": TEXT["xl"] if hp else TEXT["2xl"]})
    s.inst("StatusBadge", one(m, "Jam"), {"Status": d["badge"][0], "Label": d["badge"][1]})
    ev = fill_evidence(s, one(m, "SlotBukti"), d["ev"], hp=hp)
    if not hp:
        b.do("node.set", {"ids": [ev], "sizingH": "fill"})
    if "SlotCalloutAtas" in m:
        callout(s, one(m, "SlotCalloutAtas"), *d["callout_top"])
    if "SlotSaran" in m:
        s.inst("VerdictBar", one(m, "SlotSaran"), d.get("verdict") or {}, sizingH="fill")
    if "SlotCalloutBawah" in m:
        callout(s, one(m, "SlotCalloutBawah"), *d["callout_bawah"])
    if "SlotHasil" in m:
        kind, props = d["hasil"]
        s.inst("CheckFailedPanel" if kind == "cek" else "ResultPanel", one(m, "SlotHasil"), props, sizingH="fill")
    if "Opsi" in m:
        for k, (st, nama, rugi, bukti, ket) in enumerate(d["options"]):
            i = s.inst("OptionRow", one(m, "Opsi"), {"State": st, "Nama": nama, "Rugi": rugi, "Bukti": bukti, "Keterangan": ket}, sizingH="fill")
            if k == 0:
                b.do("node.set", {"ids": [i], "strokeTopWeight": 0})
    if "Temuan" in m:
        for sup, klaim, sumber in d["findings"]:
            s.inst("FindingItem", one(m, "Temuan"), {"Supports": sup, "Pernyataan": klaim, "Sumber": sumber}, sizingH="fill")
    if "SlotRiwayat" in m:
        h = s.inst("CaseHistory", one(m, "SlotRiwayat"), None, sizingH="fill")
        for k, (waktu, teks, _tool) in enumerate(d["history"]):
            r = b.do("instance.slotInsert", {"id": h, "slot": "Baris", "component": s.c["CaseHistoryRow"]})["id"]
            s.set_props([r], {"Waktu": waktu, "Teks": teks})
            b.do("node.set", {"ids": [r], "sizingH": "fill", **({"strokeTopWeight": 0} if k == 0 else {})})
    if hp:
        s.inst("ProcessFold", one(m, "SlotFold"), {"Open": "Ya" if d.get("proses_terbuka", True) else "Tidak", "Ringkas": d["proses_ringkas"]}, sizingH="fill")
    if "Daftar" in m:
        proses_list(s, one(m, "Daftar"), d["proses"], hp)


def dock_node(hp, y):
    return F("Dock", [F("SlotGerbang", layout="vertical", w=358 if hp else W_D - 64, h=150, sh="fill", sv="hug")], layout="vertical",
             pad=[SP["3"], SP["4"], SP["3"], SP["4"]] if hp else [SP["3"], SP["8"], SP["3"], SP["8"]], fill=C["n50"], w=W_M if hp else W_D, h=240 if hp else 180, sh="fixed", sv="hug",
             **side(top=1), x=0, y=y)


class Multi:
    """Satu halaman figcraft, beberapa bingkai berdampingan. Bingkai viewport: isi halaman digulir ke bagian Proses, panel menempel di bawah."""

    def __init__(self, key, page, fname):
        self.s = Screen(key, page, fname)
        self.x = 0

    def case(self, name, d, hp, dock=None, scroll_to=None, h=None, scroll_extra=0):
        s = self.s
        b = s.b
        w = W_M if hp else W_D
        if dock is None and scroll_to is None:      # halaman penuh
            spec = F(name, [case_spec(d, hp)], layout="vertical", fill=C["n50"], w=w, h=900, sh="fixed", sv="hug", x=self.x, y=0)
        else:
            vh = h or (844 if hp else 800)
            spec = F(name, [case_spec(d, hp, pos=True), dock_node(hp, vh - 200)] if dock else [case_spec(d, hp, pos=True)], fill=C["n50"], clip=True, w=w, h=vh, sh="fixed", sv="fixed", x=self.x, y=0)
        res = b.create(spec); m = idmap(spec, res)
        fill_case2(s, m, d, hp)
        if dock is not None or scroll_to is not None:
            vh = h or (844 if hp else 800)
            if dock:
                fill_dock(s, m, dock)
                dh = b.do("node.get", {"id": one(m, "Dock"), "fields": ["height"]})["height"]
                b.do("node.set", {"ids": [one(m, "Dock")], "y": vh - dh})
            if scroll_to:
                ty = self.abs_y(one(m, scroll_to), one(m, "Konten"))
                b.do("node.set", {"ids": [one(m, "Konten")], "y": -(ty - SCROLL_MARGIN + scroll_extra)})
        self.x += w + GAP_FRAMES
        return m

    def abs_y(self, node_id, root_id):
        """Jarak tegak node dari tepi atas root (koordinat halaman)."""
        b = self.s.b
        top = lambda i: b.do("node.get", {"id": i, "fields": ["absoluteBounds"]})["absoluteBounds"]
        return top(node_id)["y"] - top(root_id)["y"]

    def finish(self):
        self.s.finish()


# ---------------------------------------------------------------- data kasus contoh
def ev_r03():
    return dict(kiri="Foto", kanan="Video", pill="Cocok: rusak di jalan", ragu=False, ring=(True, True), strip=False, kiri_icon="video",
                props={"LabelKiri": "Video unboxing pembeli", "MetaKiri": "0:11 / 0:40", "KeteranganKiri": "Frame video unboxing: kap lampu retak",
                       "CaptionKiri": "Kata pembeli: kap lampunya retak", "PendukungKiri": "Paket masih tersegel saat mulai direkam",
                       "LabelKanan": "Video packing kamu", "MetaKanan": "0:09 / 0:24", "KeteranganKanan": "Frame video: lampu dibungkus bubble wrap",
                       "CaptionKanan": "Detik 0:09: lampu utuh dibungkus bubble wrap", "PendukungKanan": "Tidak ada retak sebelum dikirim",
                       "Catatan": "Waktu packing lampunya masih utuh, waktu dibuka pembeli sudah retak. Kemungkinan besar rusak di ekspedisi."})


D_R03 = dict(title="Pembeli bilang kap lampunya retak", meta=("R-03", "Lampu meja LED", "Rp149.000", "261208LM2X9Q4C", "r***i"), clock=("Kritis", "1 j 35 m", "lewat ini, refund otomatis"),
             badge=("Pending", "Perlu keputusanmu"), alert=False, count=5, ev=None,
             verdict={"Label": "Saran ReturJaga", "Judul": "Terima retur",
                      "Isi": "Video unboxing pembeli lengkap dan lampunya memang retak, padahal waktu packing masih utuh. Banding kecil peluangnya. Kasus ini dicatat supaya packing barang pecah belah bisa diperbaiki.",
                      "Fakta1Nilai": "Kuat", "Fakta1Label": "bukti pembeli", "Fakta2Nilai": "Rp149.000", "Fakta2Label": "rugi", "Fakta3Nilai": "Hari ini", "Fakta3Label": "selesai"},
             options=[("Suggested", "Terima retur", "Rp149.000", "Tanpa bukti, hari ini", "Kasus langsung selesai hari ini."),
                      ("Default", "Tawarkan refund 30%", "Rp44.700", "Lemah, 1–2 hari kerja", "Bukti pembeli kuat, jadi kemungkinan besar tawaran ditolak."),
                      ("Default", "Ajukan banding", "Rp0", "Lemah, 5–7 hari kerja", "Rp149.000 kalau banding ditolak, dan kemungkinan besar ditolak.")],
             findings=[("Buyer", "Di video unboxing, kap lampu sudah retak sejak paket dibuka", "Dari video pembeli 0:11, jelas, menguatkan posisi pembeli"),
                       ("Seller", "Di video packing detik 0:09 lampunya utuh dan dibungkus bubble wrap", "Dari video packing 0:09, jelas, menguatkan posisimu"),
                       ("Netral", "Retur diajukan 2 jam setelah barang diterima", "Dari data retur, jelas, tidak memihak")],
             history=[("12 Des, 11.44", "Pembeli mengajukan retur.", "")], right=["putus", "pilihan", "temuan", "riwayat"])
D_R03["ev"] = ev_r03()

PANEL_G1_R03 = panel("Siap", {"Pertanyaan": "Terima retur dan kembalikan Rp149.000 ke pembeli?", "Aksi1": "Terima retur. Dana Rp149.000 dikembalikan ke pembeli.", "TampilAksi2": False,
                              "Setelah": "Dana penuh kembali ke pembeli dan kasus ditutup.", "KunciTtl": "29:58"}, {0: "Terima retur"})
PANEL_G1_R03_HP = panel("HPTertutup", {"Pertanyaan": "Terima retur dan kembalikan Rp149.000 ke pembeli?"}, {0: "Terima retur"})
PANEL_G2_R01 = panel("Siap", {"KunciTtl": "29:58"})
PANEL_G2_R01_HP = panel("HPTerbuka", {"KunciTtl": "29:58"})


def case_d(base, **kw):
    d = dict(base)
    d.update(kw)
    return d


# ---------------------------------------------------------------- data kasus lain
EV_R02 = dict(kiri="Foto", kanan="Video", pill="Sedang dicek", ragu=False, ring=(False, False), strip=False, tanpa_contoh_kanan=True, tanpa_catatan=True,
              props={"LabelKiri": "Foto dari pembeli", "MetaKiri": "foto 1 dari 1", "KeteranganKiri": "Foto sandal rumah", "CaptionKiri": "Kata pembeli: ukurannya kekecilan", "PendukungKiri": "Belum dicocokkan",
                     "LabelKanan": "Video packing kamu", "MetaKanan": "0:27", "KeteranganKanan": "Video 0:27", "CaptionKanan": "Sedang diputar ulang", "PendukungKanan": "Video 0:27"})
D_R02 = dict(title="Pembeli bilang ukurannya kekecilan", meta=("R-02", "Sandal rumah, ukuran 40", "Rp55.000", "261210SD4N6P1M", "m***t"), clock=("Normal", "1 h 3 j", "sisa waktu respons"),
             badge=("Running", "Sedang dicek"), alert=False, count=5, ev=EV_R02, right=["putus"],
             verdict={"Label": "Sedang dicek", "Judul": "Saran belum ada", "TampilFakta": False,
                      "Isi": "ReturJaga sedang mencocokkan bukti pembeli dengan video packing. Kamu dapat notifikasi Telegram begitu selesai."})
EV_R08 = dict(kiri="Foto", kanan="Kosong", pill="Cocok: cacat produksi", ragu=False, ring=(True, False), strip=False, tanpa_catatan=True, kiri_icon="video", pesanan="261204KK3P9L2E",
              props={"LabelKiri": "Video unboxing pembeli", "MetaKiri": "0:08 / 0:19", "KeteranganKiri": "Frame video unboxing: jahitan ujung sobek",
                     "CaptionKiri": "Kata pembeli: jahitan ujungnya sobek", "PendukungKiri": "Sobek di jahitan, bukan bekas pakai",
                     "CaptionKanan": "Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan."})
D_R08 = dict(title="Pembeli bilang kaus kakinya sobek", meta=("R-08", "Kaus kaki katun isi 3", "Rp45.000", "261204KK3P9L2E", "p***a"), clock=("Normal", "—", "kasus selesai"),
             badge=("Approved", "Selesai"), alert=False, count=4, ev=EV_R08, right=["hasil", "temuan", "riwayat"],
             hasil=("hasil", {"Tone": "Netral", "Judul": "Retur diterima", "Isi": "Rp45.000 dikembalikan penuh ke pembeli pada 10 Des, 13.24."}),
             findings=[("Buyer", "Jahitan ujung sobek terlihat sejak paket dibuka", "Dari video pembeli 0:08, jelas, menguatkan posisi pembeli")],
             history=[("10 Des, 13.24", "Kamu menerima retur. Dana penuh dikembalikan ke pembeli.", ""), ("10 Des, 10.04", "Pembeli mengajukan retur.", "")])
D_R04 = dict(title=TITLE_R04, meta=META_R04, clock=("Normal", "1 h 23 j", "sisa waktu respons"), badge=("Pending", "Perlu keputusanmu"), alert=False, count=5, ev=EV_R04,
             verdict={"Label": "Pembeli membalas", "Judul": "Pembeli minta Rp25.600", "TampilFakta3": False,
                      "Isi": "Kamu menawarkan Rp19.200 pada 12 Des, 13.43. Selisihnya Rp6.400, jauh lebih kecil daripada nilai barang kalau banding ditolak.",
                      "Fakta1Nilai": "Rp19.200", "Fakta1Label": "tawaranmu", "Fakta2Nilai": "Rp25.600", "Fakta2Label": "permintaan pembeli"},
             options=[("Suggested", "Setujui Rp25.600", "Rp25.600", "Hari ini", "Kasus selesai, barang tidak dikirim balik."),
                      ("Default", "Ajukan banding", "Rp0", "5–7 hari kerja", "Rp64.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.")],
             findings=F_R04, history=[("12 Des, 13.45", "Pembeli meminta Rp25.600.", ""), ("12 Des, 13.43", "Kamu menawarkan refund Rp19.200.", ""), ("12 Des, 09.43", "Pembeli mengajukan retur.", "")],
             right=["putus", "pilihan", "temuan", "riwayat"])
PANEL_G3 = panel("G3", {"Pertanyaan": "Pembeli minta Rp25.600. Setujui?", "Aksi1": "Terima tawaran balik pembeli Rp25.600.", "TampilAksi2": False,
                        "Setelah": "Rp25.600 dikirim ke pembeli, barang tidak dikirim balik, kasus ditutup.", "KunciTtl": "29:58"})
PANEL_G3_HP = panel("HPG3", {"Pertanyaan": "Pembeli minta Rp25.600. Setujui?"})


def ringkas(rounds):
    """Ringkasan kepala bagian yang bisa dilipat (HP): sama dengan web/js/views/proses.js foldSummary."""
    rd = rounds[-1]["tahap"]
    done = sum(1 for t in rd if t["status"] in ("Selesai", "Dilewati"))
    now = next((t for t in rd if t["status"] not in ("Selesai", "Dilewati", "Belum")), None) or next((t for t in rd if t["status"] == "Belum"), None)
    head = f"Putaran {len(rounds)}: " if len(rounds) > 1 else ""
    return f"{head}{done} dari {len(rd)} tahap selesai" + ("" if done == len(rd) else f", sekarang di {now['judul']}" if now else "")


def pair(name, d_desktop, d_mobile, **kw):
    mu = Multi(*name)
    for dd, hp, extra in ((d_desktop, False, kw.get("d")), (d_mobile, True, kw.get("m"))):
        dd = dict(dd)
        dd["proses_ringkas"] = ringkas(dd["proses"])
        mu.case(f"{name[1]} {'mobile 390' if hp else 'desktop 1280'}", dd, hp, **(extra or {}))
    mu.finish()


# ---------------------------------------------------------------- p1: R-03 menunggu keputusanmu (tahap 4 aktif), panel G1
def p1():
    d = case_d(D_R03, proses=PD.waiting("R-03", "confirm", "G1", "Terima retur"))
    pair(("p1", "P1 Proses: menunggu keputusanmu", "p1-proses-menunggu"), d, d,
         d=dict(dock=PANEL_G1_R03, scroll_to="SecProses"), m=dict(dock=PANEL_G1_R03_HP, scroll_to="SecProses"))


# ---------------------------------------------------------------- p2: R-02 sedang dicek (tahap 2 berjalan)
def p2():
    d = case_d(D_R02, proses=PD.running("R-02"))
    pair(("p2", "P2 Proses: berjalan", "p2-proses-berjalan"), d, d)


# ---------------------------------------------------------------- p3: R-04 putaran kedua (G3)
def p3():
    d = case_d(D_R04, proses=PD.round2("R-04"))
    pair(("p3", "P3 Proses: putaran kedua G3", "p3-proses-putaran-2"), d, d,
         d=dict(dock=PANEL_G3, scroll_to="SecProses", scroll_extra=470), m=dict(dock=PANEL_G3_HP, scroll_to="SecProses", scroll_extra=470))


# ---------------------------------------------------------------- p4: R-08 semua tahap selesai
def p4():
    d = case_d(D_R08, proses=PD.done_accept("R-08"))
    pair(("p4", "P4 Proses: selesai", "p4-proses-selesai"), d, d)


# ---------------------------------------------------------------- p5: R-01, "Lihat detail" membuka tahap Kirim ke marketplace dengan detail teknis
def p5():
    d = D_R01(alert=False, proses=detail_on(PD.waiting("R-01", "dispute", "G2", "Ajukan banding"), 5), right=["putus", "pilihan"])
    d["verdict"] = None
    pair(("p5", "P5 Proses: lihat detail", "p5-proses-detail"), d, d,
         d=dict(dock=PANEL_G2_R01, scroll_to="SecProses"), m=dict(dock=PANEL_G2_R01_HP, scroll_to="SecProses"))


# ---------------------------------------------------------------- p6: R-02 pemeriksaan gagal
def p6():
    d = case_d(D_R02, badge=("Failed", "Pemeriksaan gagal"), right=["hasil"], proses=PD.check_failed("R-02"),
               hasil=("cek", {"Judul": "Gagal di tahap 2: Periksa bukti",
                              "Isi": "Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong. Belum ada saran, dan tidak ada yang dikirim ke marketplace."}))
    pair(("p6", "P6 Proses: pemeriksaan gagal", "p6-proses-cek-gagal"), d, d)


# ---------------------------------------------------------------- bantu: bingkai dan penempatan instance
def viewport(name, w, h, x, y, kids, pad=None, gap=0, main=None):
    """Bingkai halaman (viewport tetap). Anak-anaknya ditumpuk tegak."""
    return F(name, kids, layout="vertical", gap=gap, fill=C["n50"], clip=True, w=w, h=h, sh="fixed", sv="fixed", x=x, y=y, **({"pad": pad} if pad else {}), **({"main": main} if main else {}))


def label_t(text, w=700):
    return T("Label " + text[:20], text, TEXT["sm"], W_SEMI, C["n800"], w=w)


def put_panel(s, slot_id, state, props=None, labels=None):
    p = {"State": state, **PANEL_TEXT.get(state, {}), **(props or {})}
    i = s.inst("ApprovalPanel v5", slot_id, p, sizingH="fill")
    if labels:
        btns = s.nested(i)["Button"]
        for k, lb in labels.items():
            s.set_props([btns[k]], {"Label": lb})
    return i


def put_state(s, slot_id, state, title, text, code, buttons):
    """StateBlock di tengah. buttons: [(State tombol, label)]; tombol bawaan komponen: utama (terlihat) dan netral (tersembunyi)."""
    i = s.inst("StateBlock", slot_id, {"State": state, "Judul": title, "Teks": text, **({"TampilKode": True, "Kode": code} if code else {})}, sizingH="fill")
    btns = s.nested(i)["Button"]
    for k, (st, lb) in enumerate(buttons):
        s.set_props([btns[k]], {"State": st, "Label": lb})
        s.b.do("node.set", {"ids": [btns[k]], "visible": True})
    for k in range(len(buttons), len(btns)):
        s.b.do("node.set", {"ids": [btns[k]], "visible": False})
    return i


# ---------------------------------------------------------------- p7: semua status linimasa (desktop 2 kolom, mobile 1 kolom)
def p7():
    s = Screen("p7", "P7 Proses: semua status", "p7-proses-status")
    b = s.b

    def r06():
        r = PD.waiting("R-06", "offer", "G1", "Tawarkan refund sebagian Rp21.600")
        r[0]["tahap"][1]["open"] = True
        return r

    def r07():
        r = PD.waiting("R-07", "offer", "G1", "Refund harga 1 gelas", t2="tanpa_video")
        r[0]["tahap"][1]["open"] = True
        return r

    items = [("Keyakinan rendah: tag kuning di ringkasan, langkah memakai kata kuning", r06), ("Tidak ada video packing: langkah dilewati, catatan di ringkasan", r07),
             ("Banding diproses: tahap Tunggu hasil berjalan", lambda: PD.appeal("R-05")), ("Banding ditolak: merah, kata Ditolak", lambda: PD.appeal("R-05", True)),
             ("Gagal kirim: tahap Kirim ke marketplace merah, bisa dicoba lagi", lambda: PD.send_failed("R-01")),
             ("Persetujuan kedaluwarsa: netral", lambda: PD.expired("R-01")), ("Kasus berubah: netral", lambda: PD.expired("R-01", True))]
    def col(name, hp, x, entries):
        w = W_M if hp else LEFT_W
        kids = [T("Judul " + name, name, TEXT["xl"], W_SEMI, C["n900"], w=w)]
        for k, (lab, _f) in enumerate(entries):
            kids += [T(f"Lab{k}", lab, TEXT["sm"], W_SEMI, C["n800"], wrap=True), F(f"Daftar{k}", layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=w, h=300, sh="fill", sv="hug")]
        spec = F(name, kids, layout="vertical", gap=SP["3"], pad=SP["8"], fill=C["n50"], w=w + 64, h=900, sh="fixed", sv="hug", x=x, y=0)
        res = b.create(spec); m = idmap(spec, res)
        for k, (_lab, f) in enumerate(entries):
            proses_list(s, one(m, f"Daftar{k}"), f(), hp)
    col("Desktop 1280: kiri", False, 0, items[:4])
    col("Desktop 1280: kanan", False, LEFT_W + 64 + SP["8"], items[4:])
    col("Mobile 390", True, 2 * (LEFT_W + 64) + 3 * SP["8"], [items[0], items[3], items[4]])
    s.finish()


# ---------------------------------------------------------------- p8: panel persetujuan G1, G2, G3 dalam bahasa seller (desktop dan mobile)
def p8():
    s = Screen("p8", "P8 Panel persetujuan", "p8-panel-persetujuan")
    b = s.b
    desk = [("G1: terima retur", "Siap", PANEL_G1_R03[1], PANEL_G1_R03[2]),
            ("G1: tawarkan refund sebagian, nominal bisa diubah", "Siap", {"Pertanyaan": "Tawarkan refund Rp19.200 ke pembeli?", "Aksi1": "Tawarkan refund sebagian Rp19.200 ke pembeli.", "TampilAksi2": False,
                                                                    "Setelah": "Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.", "TampilNominal": True, "NominalIsi": "Rp 19.200",
                                                                    "NominalPersen": "30% dari nilai barang", "TampilTidakBisaDitarik": False, "KunciTtl": "29:58"}, {0: "Kirim tawaran Rp19.200"}),
            ("G2: ajukan banding, lengkap dengan bukti (dua aksi)", "Siap", {"KunciTtl": "29:58"}, None),
            ("G3: terima tawaran balik pembeli", "G3", PANEL_G3[1], None),
            ("Menyiapkan", "Menyiapkan", {}, None), ("Nominal tidak valid", "NominalSalah", {"KunciTtl": "29:58", "TampilNominal": True}, None),
            ("Belum terkirim (gagal kirim)", "BelumTerkirim", {}, None), ("Kedaluwarsa", "Kedaluwarsa", {}, None), ("Kasus berubah", "KasusBerubah", {}, None)]
    kids = [T("JudulD", "Desktop 1280", TEXT["xl"], W_SEMI, C["n900"])]
    for k, (lab, *_r) in enumerate(desk):
        kids += [T(f"LabD{k}", lab, TEXT["sm"], W_SEMI, C["n800"]), F(f"SlotD{k}", layout="vertical", w=1216, h=150, sh="fill", sv="hug")]
    spec = F("Panel desktop 1280", kids, layout="vertical", gap=SP["3"], pad=SP["8"], fill=C["n50"], w=1280, h=900, sh="fixed", sv="hug", x=0, y=0)
    res = b.create(spec); m = idmap(spec, res)
    for k, (lab, state, props, labels) in enumerate(desk):
        put_panel(s, one(m, f"SlotD{k}"), state, props, labels)
    hp = [("Ringkas, tertutup (G1)", "HPTertutup", PANEL_G1_R03_HP[1], PANEL_G1_R03_HP[2]), ("Ringkas, terbuka (G2)", "HPTerbuka", {"KunciTtl": "29:58"}, None),
          ("Ringkas, tertutup (G3, tiga tombol)", "HPG3", PANEL_G3_HP[1], None)]
    kids = [T("JudulM", "Mobile 390", TEXT["xl"], W_SEMI, C["n900"])]
    for k, (lab, *_r) in enumerate(hp):
        kids += [T(f"LabM{k}", lab, TEXT["sm"], W_SEMI, C["n800"]), F(f"SlotM{k}", layout="vertical", w=358, h=200, sh="fill", sv="hug")]
    spec = F("Panel mobile 390", kids, layout="vertical", gap=SP["3"], pad=SP["4"], fill=C["n50"], w=390, h=900, sh="fixed", sv="hug", x=1360, y=0)
    res = b.create(spec); m = idmap(spec, res)
    for k, (lab, state, props, labels) in enumerate(hp):
        put_panel(s, one(m, f"SlotM{k}"), state, props, labels)
    s.finish()


# ---------------------------------------------------------------- p9: Riwayat (desktop dan mobile)
def p9():
    s = Screen("p9", "P9 Riwayat", "p9-riwayat")
    b = s.b
    def page(name, hp, x):
        w = W_M if hp else W_D
        cw = 358 if hp else 1200
        chips = F("Chips", layout="horizontal", gap=SP["2"], crossGap=SP["2"], wrap=True, pad=[SP["6"], 0, SP["4"], 0], w=cw, h=60, sh="fill", sv="hug")
        isi = F("Isi", [F("Kepala", [T("Judul", "Riwayat keputusan", TEXT["xl"] if hp else TEXT["2xl"], W_SEMI, C["n900"]),
                                     T("Ket", "Semua aksi ke marketplace yang pernah kamu setujui, termasuk yang gagal atau dibatalkan. Tidak ada aksi yang dikirim tanpa tercatat di sini.", TEXT["md"], W_REG, C["n800"], wrap=True)],
                           layout="vertical", gap=SP["2"], w=cw, h=80, sh="fill", sv="hug"), chips, F("SlotTabel", layout="vertical", w=cw, h=320, sh="fill", sv="hug"),
                        F("Catatan", [icon("lock", C["n600"], size=14), T("CatatanTeks", "Kode isi adalah sidik dari aksi yang disetujui. Server menolak aksi yang isinya berbeda dari kode ini.", TEXT["xs"], W_REG, C["n600"], wrap=True)],
                          layout="horizontal", gap=SP["1"], cross="min", pad=[SP["4"], 0, 0, 0], w=cw, h=40, sh="fill", sv="hug")],
                layout="vertical", pad=[SP["6"], SP["4"] if hp else SP["8"], SP["12"], SP["4"] if hp else SP["8"]], w=w, h=700, sh="fill", sv="hug")
        spec = F(name, [slot("SlotHeader", w, 65), isi], layout="vertical", fill=C["n50"], w=w, h=800, sh="fixed", sv="hug", x=x, y=0)
        res = b.create(spec); m = idmap(spec, res)
        s.header(one(m, "SlotHeader"), alert=False, active="Riwayat", count=4, layout="HP" if hp else "Desktop")
        for lab, n, act in (("Semua", "4", True), ("Terkirim", "2", False), ("Gagal", "1", False), ("Kedaluwarsa", "1", False), ("Dibatalkan", "0", False)):
            s.inst("FilterChip", one(m, "Chips"), {"State": "Aktif" if act else "Biasa", "Label": lab, "Jumlah": n})
        s.inst("HistoryTable", one(m, "SlotTabel"), {"Layout": "HP" if hp else "Desktop"}, sizingH="fill")
    page("P9 desktop 1280", False, 0)
    page("P9 mobile 390", True, W_D + GAP_FRAMES)
    s.finish()


# ---------------------------------------------------------------- p10: halaman satu tugas, bagian 1: Masuk dan Unggah
COL_W = 600
def task_col(kids, hp, top=True, w=None):
    w = w or (358 if hp else COL_W)
    return F("Kolom", kids, layout="vertical", gap=SP["2"], cross="min", w=w, h=600, sh="fixed", sv="hug")


def heading(title, text, w, hp):
    return F("Judul", [T("H1", title, TEXT["xl"] if hp else TEXT["2xl"], W_SEMI, C["n900"], align="center", wrap=True),
                       T("Ket", text, TEXT["md"], W_REG, C["n800"], align="center", wrap=True)], layout="vertical", gap=SP["2"], cross="center", w=w, h=100, sh="fill", sv="hug")


def p10():
    s = Screen("p10", "P10 Satu tugas: masuk dan unggah", "p10-satu-tugas-masuk-unggah")
    b = s.b
    LEGAL = ("Dengan masuk, kamu menyetujui Ketentuan layanan dan Kebijakan privasi ReturJaga. "
             "Dari akun Google-mu, kami hanya membaca nama, email, dan foto profil.")
    def masuk(name, hp, x, y=0, sesi=False):
        w, h = (W_M, 844) if hp else (W_D, 800)
        cw = 358 if hp else 440
        kids = [F("BrandWrap", [brand("BrandMasuk")], layout="horizontal", main="center", pad=[0, 0, SP["8"], 0], w=cw, h=60, sh="fill", sv="hug"),
                heading("Masuk", "Pakai akun Google yang kamu gunakan untuk mengurus toko.", cw, hp)]
        if sesi:
            kids.append(F("SlotCallout", layout="vertical", pad=[SP["4"], 0, 0, 0], w=cw, h=60, sh="fill", sv="hug"))
        kids += [F("Jarak", w=10, h=SP["4"], sh="fixed", sv="fixed"), slot("SlotGoogle", cw, 48),
                 F("Atau", [F("GarisKiri", w=1, h=1, sh="fill", sv="fixed", fill=C["n200"]), T("AtauTeks", "atau", TEXT["sm"], W_REG, C["n600"]), F("GarisKanan", w=1, h=1, sh="fill", sv="fixed", fill=C["n200"])],
                   layout="horizontal", gap=SP["3"], cross="center", pad=[SP["4"], 0, SP["4"], 0], w=cw, h=60, sh="fill", sv="hug"),
                 slot("SlotDemo", cw, 48),
                 F("HintWrap", [T("Hint", "Tanpa akun. Berisi retur contoh yang bisa langsung kamu putuskan.", TEXT["sm"], W_REG, C["n600"], wrap=True)], layout="vertical", pad=[SP["2"], 0, 0, 0], w=cw, h=40, sh="fill", sv="hug"),
                 F("LegalWrap", [F("Legal", [T("LegalTeks", LEGAL, TEXT["xs"], W_REG, C["n600"], wrap=True)], layout="vertical", pad=[SP["4"], 0, 0, 0], w=cw, h=80, sh="fill", sv="hug", **side(top=1))],
                   layout="vertical", pad=[SP["8"], 0, 0, 0], w=cw, h=120, sh="fill", sv="hug")]
        col = F("Kolom", kids, layout="vertical", gap=0, w=cw, h=520, sh="fixed", sv="hug")
        spec = viewport(name, w, h, x, y, [F("Tengah", [col], layout="vertical", main="center", cross="center", pad=[SP["12"], SP["4"] if hp else SP["8"], SP["12"], SP["4"] if hp else SP["8"]], w=w, h=h, sh="fill", sv="fill")])
        res = b.create(spec); m = idmap(spec, res)
        s.inst("GoogleButton", one(m, "SlotGoogle"), None, sizingH="fill")
        s.inst("Button", one(m, "SlotDemo"), {"State": "Neutral", "Label": "Coba dengan toko contoh"}, sizingH="fill")
        if sesi:
            callout(s, one(m, "SlotCallout"), "Biru", "Sesi berakhir. Masuk lagi untuk melanjutkan.")
        for frag in ("Ketentuan layanan", "Kebijakan privasi"):
            a_ = LEGAL.index(frag)
            b.do("node.set", {"ids": [one(m, "LegalTeks")], "textDecoration": "underline", "start": a_, "end": a_ + len(frag)})
            b.do("node.set", {"ids": [one(m, "LegalTeks")], "fill": C["n800"], "start": a_, "end": a_ + len(frag)})
    def unggah(name, hp, x, y=0):
        w, h = (W_M, 844) if hp else (W_D, 800)
        cw = 358 if hp else COL_W
        kids = [heading("Unggah video packing", "Rekam waktu packing, lalu sambungkan ke nomor pesanan. Kalau nanti ada retur, video ini langsung jadi bukti.", cw, hp),
                F("Jarak", w=10, h=SP["6"], sh="fixed", sv="fixed"), F("SlotNomor", layout="vertical", w=cw, h=90, sh="fill", sv="hug"), F("Jarak2", w=10, h=SP["4"], sh="fixed", sv="fixed"),
                F("SlotVideo", layout="vertical", w=cw, h=170, sh="fill", sv="hug"), F("Jarak3", w=10, h=SP["6"], sh="fixed", sv="fixed"), F("SlotSimpan", layout="vertical", w=cw, h=48, sh="fill", sv="hug")]
        col = F("Kolom", kids, layout="vertical", gap=0, w=cw, h=520, sh="fixed", sv="hug")
        spec = viewport(name, w, h, x, y, [slot("SlotHeader", w, 65), F("Isi", [col], layout="vertical", cross="center", pad=[SP["12"], SP["4"] if hp else SP["8"], SP["12"], SP["4"] if hp else SP["8"]], w=w, h=700, sh="fill", sv="fill")])
        res = b.create(spec); m = idmap(spec, res)
        s.header(one(m, "SlotHeader"), alert=False, active="Unggah", count=5, layout="HP" if hp else "Desktop")
        s.inst("OrderField", one(m, "SlotNomor"), {"State": "Kosong"}, sizingH="fill")
        s.inst("UploadField", one(m, "SlotVideo"), {"State": "Kosong"}, sizingH="fill")
        s.inst("Button", one(m, "SlotSimpan"), {"State": "Primary", "Label": "Simpan video"}, sizingH="fill")
    masuk("Masuk desktop 1280", False, 0)
    masuk("Masuk mobile 390", True, W_D + GAP_FRAMES)
    masuk("Masuk sesi berakhir desktop 1280", False, W_D + W_M + 2 * GAP_FRAMES, sesi=True)
    unggah("Unggah desktop 1280", False, 0, 900)
    unggah("Unggah mobile 390", True, W_D + GAP_FRAMES, 900)
    s.finish()


# ---------------------------------------------------------------- p11: halaman satu tugas, bagian 2: Hubungkan toko dan Telegram
def p11():
    s = Screen("p11", "P11 Satu tugas: hubungkan dan telegram", "p11-satu-tugas-hubungkan-telegram")
    b = s.b

    def page(name, hp, x, y, step, title, text, kind):
        w, h = (W_M, 900) if hp else (W_D, 900)
        cw = 358 if hp else COL_W
        kids = [F("Atas", [brand("BrandAtas"), T("Langkah", step, TEXT["sm"], W_REG, C["n600"])], layout="horizontal", main="spaceBetween", cross="center", pad=[0, 0, SP["8"], 0], w=cw, h=60, sh="fill", sv="hug"),
                heading(title, text, cw, hp), F("Jarak", w=10, h=SP["6"], sh="fixed", sv="fixed"), F("SlotKartu", layout="vertical", w=cw, h=360, sh="fill", sv="hug")]
        if kind == "telegram":
            kids += [F("SlotContoh", layout="vertical", pad=[SP["8"], 0, 0, 0], w=cw, h=170, sh="fill", sv="hug"),
                     F("Aksi", layout="horizontal", main="max", pad=[SP["6"], 0, 0, 0], w=cw, h=72, sh="fill", sv="hug")]
        col = F("Kolom", kids, layout="vertical", gap=0, w=cw, h=700, sh="fixed", sv="hug")
        spec = viewport(name, w, h, x, y, [F("Isi", [col], layout="vertical", cross="center", pad=[SP["12"], SP["4"] if hp else SP["8"], SP["12"], SP["4"] if hp else SP["8"]], w=w, h=h, sh="fill", sv="fill")])
        res = b.create(spec); m = idmap(spec, res)
        if kind == "hubungkan":
            mk = s.inst("MarketplaceCard", one(m, "SlotKartu"), {"State": "Belum terhubung", "Status": "Belum terhubung"}, sizingH="fill")
            if hp:   # HP: kartu dilepas dari komponen (arah susunan tidak bisa diganti di instance): logo, teks, lalu tombol selebar kartu, sama dengan web (.mk .hd membungkus)
                b.do("component.detach", {"ids": [mk]})
                kp = b.find(mk, type="frame", name="Kepala")[0]
                b.do("node.set", {"ids": [kp], "layout": "vertical", "gap": SP["3"], "crossAlign": "min"})
                for nm in ("Info", "SlotTombol"):
                    b.do("node.set", {"ids": b.find(mk, name=nm), "sizingH": "fill"})
                for i_ in b.find(mk, type="INSTANCE", name="Button"):
                    b.do("node.set", {"ids": [i_], "sizingH": "fill"})
        else:
            s.inst("TelegramCode", one(m, "SlotKartu"), {"State": "Menunggu"}, sizingH="fill")
            s.inst("TelegramPreview", one(m, "SlotContoh"), None, sizingH="fill")
            s.inst("Button", one(m, "Aksi"), {"State": "Neutral", "Label": "Lewati"})
    H_TXT = "ReturJaga membaca retur yang masuk ke tokomu dan menyiapkan jawabannya. Jawaban baru dikirim ke marketplace setelah kamu menyetujuinya."
    T_TXT = "ReturJaga mengirim pesan ke Telegram-mu saat ada retur baru dan saat batas waktu tinggal 2 jam. Keputusan tetap kamu ambil di aplikasi, bukan di Telegram."
    page("Hubungkan desktop 1280", False, 0, 0, "Langkah 2 dari 3", "Hubungkan tokomu", H_TXT, "hubungkan")
    page("Hubungkan mobile 390", True, W_D + GAP_FRAMES, 0, "Langkah 2 dari 3", "Hubungkan tokomu", H_TXT, "hubungkan")
    page("Telegram desktop 1280", False, 0, 960, "Langkah 3 dari 3", "Notifikasi Telegram", T_TXT, "telegram")
    page("Telegram mobile 390", True, W_D + GAP_FRAMES, 960, "Langkah 3 dari 3", "Notifikasi Telegram", T_TXT, "telegram")
    s.finish()


# ---------------------------------------------------------------- p12: blok kondisi di tengah area main (mendatar dan tegak)
def p12():
    s = Screen("p12", "P12 Blok kondisi", "p12-blok-kondisi")
    b = s.b
    STATES = [
        ("Gagal memuat", "Antrean retur", dict(state="Gagal", title="Server sedang bermasalah", text="Datamu tetap aman. Coba lagi dalam beberapa detik.", code="Kode: server_error (500)", buttons=[("Primary", "Coba lagi")])),
        ("Kosong", "Antrean retur", dict(state="Kosong", title="Belum ada retur", text="Retur baru akan muncul di sini begitu pembeli mengajukannya, dan kamu juga dapat notifikasi di Telegram.", code=None, buttons=[("Primary", "Unggah video packing")])),
        ("Koneksi putus", "Antrean retur", dict(state="KoneksiPutus", title="Koneksi terputus", text="ReturJaga tidak bisa menghubungi server. Periksa internetmu, lalu coba lagi.", code="Kode: network", buttons=[("Primary", "Coba lagi")])),
        ("501: belum tersedia", "Antrean retur", dict(state="BelumTersedia", title="Bagian ini belum tersedia.", text="Fitur ini belum diaktifkan di server, jadi belum ada yang bisa ditampilkan. Datamu tetap aman.", code="Kode: not_implemented (501)", buttons=[("Primary", "Ke antrean retur")])),
        ("404: halaman tidak ditemukan", None, dict(state="TidakDitemukan", title="Halaman tidak ditemukan", text="Alamat ini tidak ada di ReturJaga. Mungkin tautannya salah ketik atau halamannya sudah dipindah.", code="#/halaman-yang-tidak-ada", buttons=[("Primary", "Ke antrean retur"), ("Neutral", "Riwayat keputusan")])),
    ]
    y = 0
    for lab, h1, st in STATES:
        for hp, x in ((False, 0), (True, W_D + GAP_FRAMES)):
            w, h = (W_M, 700) if hp else (W_D, 640)
            top = [slot("SlotHeader", w, 65)]
            kids = []
            if h1:
                kids.append(T("H1", h1, TEXT["xl"] if hp else TEXT["2xl"], W_SEMI, C["n900"]))
            else:
                kids.append(F("Kembali", [icon("arrow-left", C["tol_blue"]), T("KembaliTeks", "Antrean retur", TEXT["sm"], W_SEMI, C["tol_blue"])], layout="horizontal", gap=SP["2"], cross="center"))
            kids.append(F("Tengah", [F("SlotBlok", layout="vertical", w=560, h=300, sh="fill", sv="hug", maxWidth=560)], layout="vertical", main="center", cross="center", w=w, h=300, sh="fill", sv="fill"))
            main = F("Main", kids, layout="vertical", gap=SP["4"], pad=[SP["6"], SP["4"] if hp else SP["8"], SP["12"], SP["4"] if hp else SP["8"]], w=w, h=h - 65, sh="fill", sv="fill")
            spec = viewport(f"{lab} {'mobile 390' if hp else 'desktop 1280'}", w, h, x, y, top + [main])
            res = b.create(spec); m = idmap(spec, res)
            s.header(one(m, "SlotHeader"), alert=False, active="Antrean", count=None if st["state"] == "Kosong" else 5, layout="HP" if hp else "Desktop")
            put_state(s, one(m, "SlotBlok"), st["state"], st["title"], st["text"], st["code"], st["buttons"])
        y += 700
    s.finish()


ALL = ["p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8", "p9", "p10", "p11", "p12"]

if __name__ == "__main__":
    for k in (sys.argv[1:] or ALL):
        globals()[k]()
