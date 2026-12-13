#!/usr/bin/env python3
"""Layar kondisi ReturJaga (prompt v4 §4) di design/screens/ (--in components-returjaga.figcraft).
Batch A (panel persetujuan dan kasus): s9 s10 s11 s12 s13 s14 s5b s15 s16 s17 s18 s19 m4.
Teks dan data diambil dari prototipe v4 (design/references/prototipe, tangkapan di references/shots/v4/).
Layar dengan panel persetujuan memakai bingkai viewport 1440×900 (panel menempel di bawah, isi di belakangnya terpotong, seperti s3-viewport);
layar tanpa panel memakai halaman penuh. Semua komponen adalah INSTANCE.
Jalankan:  python3 design/tools/gen_kondisi.py s9 s10 ...   (tanpa argumen: semua)"""
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from gen_screens import *

# ---------------------------------------------------------------- data bersama
PAYLOAD_G2 = ("returns.dispute\n  return_sn 2612110187\n  alasan barang dikirim sesuai pesanan\nreturns.upload_proof\n  return_sn 2612110187\n"
              "  berkas paket-bukti-2612110187.pdf, 2 potongan video packing")
F_R01 = [("Seller", "Di video packing detik 0:14 tutupnya ikut dikemas", "Dari video packing 0:14, jelas, menguatkan posisimu"),
         ("Buyer", "Foto pembeli cuma memperlihatkan botol, tanpa video unboxing", "Dari foto pembeli, cukup jelas, menguatkan posisi pembeli"),
         ("Netral", "Retur diajukan sehari setelah barang diterima", "Dari data retur, jelas, tidak memihak")]
F_R04 = [("Netral", "Kain, motif, dan jahitannya sama dengan foto katalog", "Dari foto pembeli dan katalog, jelas, tidak memihak"),
         ("Seller", "Foto pembeli diambil di bawah lampu kuning", "Dari foto pembeli, cukup jelas, menguatkan posisimu"),
         ("Buyer", "Deskripsi produk tidak menyebut warna bisa beda di cahaya tertentu", "Dari deskripsi produk, cukup jelas, menguatkan posisi pembeli")]
V_R04 = {"Label": "Saran ReturJaga", "Judul": "Tawarkan refund sebagian",
         "Isi": "Kemungkinan cuma beda karena lampu. Tapi bukti kamu juga belum cukup kuat untuk banding, jadi refund sebagian paling cepat selesai.",
         "Fakta1Nilai": "Kurang jelas", "Fakta1Label": "bukti kedua pihak", "Fakta2Nilai": "Rp19.200", "Fakta2Label": "rugi", "Fakta3Nilai": "1–2 hari", "Fakta3Label": "lama proses"}
O_R04 = [("Default", "Terima retur", "Rp64.000", "Tanpa bukti, hari ini", "Barang dikirim balik ke kamu, dana penuh kembali ke pembeli."),
         ("Suggested", "Tawarkan refund 30%", "Rp19.200", "Sedang, 1–2 hari kerja", "Pembeli tetap pegang barangnya dan dapat sebagian dana."),
         ("Default", "Ajukan banding", "Rp0", "Lemah, 5–7 hari kerja", "Rp64.000 kalau banding ditolak. Soal warna susah dibuktikan.")]
EV_R04 = dict(kiri="Foto", kanan="Video", kanan_icon="foto",
              props={"LabelKiri": "Foto dari pembeli", "MetaKiri": "foto 1 dari 2", "KeteranganKiri": "Foto sarung bantal di bawah lampu kuning",
                     "CaptionKiri": "Kata pembeli: warnanya cokelat, bukan hijau sage", "PendukungKiri": "Difoto di bawah lampu kuning",
                     "LabelKanan": "Foto katalog kamu", "MetaKanan": "cahaya siang", "KeteranganKanan": "Foto katalog sarung bantal sage",
                     "CaptionKanan": "Warna sage di foto katalog", "PendukungKanan": "Kain dan motif sama dengan foto pembeli",
                     "Catatan": "Barangnya sama. Warnanya kelihatan beda karena foto pembeli diambil di bawah lampu kuning."},
              pill="Beda karena lampu", ragu=True, ring=(False, False), strip=False)
META_R04 = ("R-04", "Sarung bantal katun, sage", "Rp64.000", "261209SB7T3K8W", "s***a")
TITLE_R04 = "Pembeli bilang warnanya beda dari foto"
STEPS = [("Ambil detail retur", "returns.get_return_detail", "0,3 s"), ("Ambil detail pesanan", "orders.get_order_detail", "0,2 s"),
         ("Cari video packing", "evidence.find_packing_media", "0,1 s"), ("Ambil potongan video", "evidence.extract_frames", "0,9 s"),
         ("Bandingkan bukti", "vision.compare_evidence", "2,1 s"), ("Cek kebijakan retur", "policy.check", "0,1 s"), ("Hitung tiga pilihan", "options.calculate", "0,5 s")]
KUNING_LOW = "Keyakinan rendah. Buktinya belum cukup untuk memberi saran yang tegas. Lihat sendiri potongan videonya sebelum memutuskan."
EV_R01 = dict(kiri="Foto", kanan="Video", props={}, pill="Tidak cocok", ragu=False, ring=(False, True), strip=True)   # bawaan komponen = R-01


def D_R01(**kw):
    d = dict(title="Pembeli bilang tutup botolnya tidak ada", meta=("R-01", "Botol minum 1 L + tutup", "Rp89.000", "261209HC4P7R1D", "n***a"),
             clock=("Dekat", "5 j 19 m", "sisa waktu respons"), badge=("Pending", "Perlu keputusanmu"), alert=True, count=5, ev=EV_R01, summary=("7 langkah selesai", "dalam 4,2 detik"),
             verdict=None, options=[("Default", "Terima retur", "Rp89.000", "Tanpa bukti, hari ini", "Kasus langsung selesai, tapi kamu tanggung seluruh nilai barang."),
                                    ("Default", "Tawarkan refund 30%", "Rp26.700", "Sedang, 1–2 hari kerja", "Kalau pembeli menolak, kamu masih bisa ajukan banding."),
                                    ("Suggested", "Ajukan banding", "Rp0", "Kuat, 5–7 hari kerja", "Rp89.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.")],
             findings=F_R01, history=[("12 Des, 08.44", "Pembeli mengajukan retur.", "")], right=["putus", "pilihan", "temuan", "riwayat"])
    d.update(kw)
    return d


# ---------------------------------------------------------------- kerangka halaman kasus
def sec_title(t):
    return T("SecJudul " + t, t, TEXT["lg"], W_SEMI, C["n900"])


def right_frames(d):
    out = []
    for blk in d["right"]:
        if blk == "putus":
            kids = ([F("SlotCalloutAtas", layout="vertical", w=522, h=60, sh="fill", sv="hug")] if d.get("callout_top") else []) + [F("SlotSaran", layout="vertical", w=522, h=220, sh="fill", sv="hug")] \
                   + ([F("SlotCalloutBawah", layout="vertical", w=522, h=60, sh="fill", sv="hug")] if d.get("callout_bawah") else [])
            out.append(F("Putusan", kids, layout="vertical", gap=SP["3"], w=522, h=220, sh="fill", sv="hug"))
        elif blk == "hasil":
            out.append(F("SlotHasil", layout="vertical", w=522, h=220, sh="fill", sv="hug"))
        elif blk == "pilihan":
            colh = F("KolomJudul", [T("KolPilihan", "Pilihan", TEXT["xs"], W_REG, C["n600"], wrap=True), T("KolRugi", "Rugi", TEXT["xs"], W_REG, C["n600"], w=130, align="right"),
                                    T("KolBukti", "Bukti, lama proses", TEXT["xs"], W_REG, C["n600"], w=124)], layout="horizontal", gap=SP["4"], pad=[0, SP["4"], SP["1"], SP["4"]], w=522, h=20, sh="fill", sv="hug")
            out.append(F("SecPilihan", [sec_title("Pilihan"), F("Tabel", [colh, F("Opsi", layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True, w=522, h=300, sh="fill", sv="hug")],
                                                             layout="vertical", w=522, h=330, sh="fill", sv="hug")], layout="vertical", gap=SP["3"], w=522, h=380, sh="fill", sv="hug"))
        elif blk == "proses":
            out.append(F("SecProses", [sec_title("Proses"), F("Langkah", layout="vertical", w=522, h=400, sh="fill", sv="hug")], layout="vertical", gap=SP["3"], w=522, h=440, sh="fill", sv="hug"))
        elif blk == "temuan":
            out.append(F("SecTemuan", [sec_title("Yang ditemukan"), F("Temuan", layout="vertical", w=522, h=210, sh="fill", sv="hug")], layout="vertical", gap=SP["3"], w=522, h=260, sh="fill", sv="hug"))
        elif blk == "riwayat":
            out.append(F("SecRiwayat", [sec_title("Riwayat kasus"), F("SlotRiwayat", layout="vertical", w=522, h=100, sh="fill", sv="hug")], layout="vertical", gap=SP["3"], w=522, h=150, sh="fill", sv="hug"))
    return out


def case_spec(d, fixed_width=True):
    idr, barang, nilai, psn, pembeli = d["meta"]
    back = F("Kembali", [icon("arrow-left", C["tol_blue"]), T("KembaliTeks", "Antrean retur", TEXT["sm"], W_SEMI, C["tol_blue"])], layout="horizontal", gap=SP["2"], cross="center")
    meta = F("Meta", [meta_item("Kasus", idr, mono=True), meta_item("Barang", barang), meta_item("Nilai", nilai), meta_item("Pesanan", psn, mono=True, bold=False), meta_item("Pembeli", pembeli)],
             layout="horizontal", gap=SP["6"], crossGap=SP["1"], wrap=True, w=800, h=20, sh="fill", sv="hug")
    head = F("Kepala", [F("Judul", [T("JudulKasus", d["title"], TEXT["2xl"], W_SEMI, C["n900"], wrap=True), meta], layout="vertical", gap=SP["2"], w=800, h=80, sh="fill", sv="hug"),
                        F("Jam", layout="horizontal", gap=SP["4"], cross="center", sh="hug", sv="hug")],
                layout="horizontal", gap=SP["6"], main="spaceBetween", cross="max", pad=[0, 0, SP["2"], 0], w=1312, h=90, sh="fill", sv="hug")
    kiri = F("Kiri", [F("SlotBukti", layout="vertical", w=758, h=520, sh="fill", sv="hug")] + ([F("SlotProses", layout="vertical", w=758, h=56, sh="fill", sv="hug")] if d.get("summary") else []),
             layout="vertical", gap=SP["6"], w=758, h=600, sh="fixed", sv="hug")
    kanan = F("Kanan", right_frames(d), layout="vertical", gap=SP["8"], w=522, h=900, sh="fill", sv="hug")
    isi = F("Isi", [back, head, F("Grid", [kiri, kanan], layout="horizontal", gap=SP["8"], cross="min", w=1312, h=900, sh="fill", sv="hug")],
            layout="vertical", gap=SP["4"], pad=[SP["6"], SP["8"], SP["12"], SP["8"]], w=1376, h=900, sh="fill", sv="hug", maxWidth=PAGE_MAX)
    return F("Konten", [slot("SlotHeader"), isi], layout="vertical", cross="center", w=1440, h=900, sh="fixed" if fixed_width else "fill", sv="hug", **({"x": 0, "y": 0} if fixed_width else {}))


# ---------------------------------------------------------------- pengisi instance
def rich_bold(s, text_id, n):
    """Teks dasar reguler, n karakter pertama tebal (judul di awal kalimat)."""
    s.b.do("node.set", {"ids": [text_id], "fontWeight": W_REG, "start": 0, "end": 400})
    s.b.do("node.set", {"ids": [text_id], "fontWeight": W_SEMI, "start": 0, "end": n})


def callout(s, parent, tone, text):
    i = s.inst("Callout", parent, {"Tone": tone, "Teks": text}, sizingH="fill")
    rich_bold(s, s.text_in(i, "Teks"), text.index(". ") + 1)
    return i


def fill_evidence(s, slot_id, ev, hp=False):
    b = s.b
    i = s.inst("EvidencePair", slot_id, {"Kiri": ev["kiri"], "Kanan": ev["kanan"], "Layout": "HP" if hp else "Desktop"}, **({"sizingH": "fill"} if hp else {}))
    props = dict(ev.get("props", {}))
    props["Hasil"] = ev["pill"]
    props["TampilPilTegas"] = not ev["ragu"]
    props["TampilPilRagu"] = ev["ragu"]
    props["RujukKiri"], props["RujukKanan"] = ev["ring"]
    props["StripDetik"] = bool(ev["strip"])
    s.set_props([i], props)
    if ev.get("kanan_icon") == "foto":
        s.hide(i, "KananIkonVideo"); b.do("node.set", {"ids": s.named(i, "KananIkonFoto"), "visible": True})
    if ev.get("kiri_icon") == "video":
        s.hide(i, "KiriIkonFoto"); b.do("node.set", {"ids": s.named(i, "KiriIkonVideo"), "visible": True})
    if ev.get("tanpa_contoh_kanan"):
        s.hide(i, "KananContoh")
    if ev.get("tanpa_meta_kiri"):
        s.hide(i, "KiriMeta")
    if ev["strip"] == "polos":   # strip tanpa detik yang dirujuk (R-06)
        for t in ("0:14", "0:21"):
            b.do("node.set", {"ids": s.named(i, f"Frame {t}"), "fill": C["n200"], "stroke": "none", "height": 32})
            b.do("node.set", {"ids": s.named(i, f"Waktu {t}"), "fill": C["n600"], "fontWeight": W_REG})
    if ev.get("tanpa_catatan"):
        s.hide(i, "Catatan")
    if ev["kanan"] == "Kosong":
        s.set_props(s.nested(i)["EvidenceEmpty"], {"Pesanan": ev["pesanan"]})
    return i


def fill_case(s, m, d):
    b = s.b
    s.header(one(m, "SlotHeader"), alert=d.get("alert", True), count=d.get("count"))
    lv, sisa, ket = d["clock"]
    cd = s.inst("Countdown", one(m, "Jam"), {"Level": lv, "Sisa": sisa, "Keterangan": ket})
    b.do("node.set", {"ids": [s.text_in(cd, "Sisa")], "fontSize": TEXT["2xl"]})
    s.inst("StatusBadge", one(m, "Jam"), {"Status": d["badge"][0], "Label": d["badge"][1]})
    fill_evidence(s, one(m, "SlotBukti"), d["ev"])
    if d.get("summary"):
        s.inst("ProcessSummary", one(m, "SlotProses"), {"State": "Collapsed", "Jumlah": d["summary"][0], "Durasi": d["summary"][1]}, sizingH="fill")
    if "SlotCalloutAtas" in m:
        callout(s, one(m, "SlotCalloutAtas"), *d["callout_top"])
    if "SlotSaran" in m:
        s.inst("VerdictBar", one(m, "SlotSaran"), d.get("verdict") or {}, sizingH="fill")
    if "SlotCalloutBawah" in m:
        callout(s, one(m, "SlotCalloutBawah"), *d["callout_bawah"])
    if "SlotHasil" in m:
        kind, props = d["hasil"]
        i = s.inst("CheckFailedPanel" if kind == "cek" else "ResultPanel", one(m, "SlotHasil"), props, sizingH="fill")
    if "Opsi" in m:
        for k, (st, nama, rugi, bukti, ket) in enumerate(d["options"]):
            i = s.inst("OptionRow", one(m, "Opsi"), {"State": st, "Nama": nama, "Rugi": rugi, "Bukti": bukti, "Keterangan": ket}, sizingH="fill")
            if k == 0:
                b.do("node.set", {"ids": [i], "strokeTopWeight": 0})
    if "Langkah" in m:
        for n, (nama, tool, dur) in enumerate(STEPS, 1):
            st = "Done" if n < 5 else "Failed" if n == 5 else "Queued"
            s.inst("TimelineRow", one(m, "Langkah"), {"State": st, "Nomor": str(n), "Nama": nama, "Tool": tool, "Durasi": {"Failed": "gagal", "Queued": "antre"}.get(st, dur)}, sizingH="fill")
    if "Temuan" in m:
        for sup, klaim, sumber in d["findings"]:
            s.inst("FindingItem", one(m, "Temuan"), {"Supports": sup, "Pernyataan": klaim, "Sumber": sumber}, sizingH="fill")
    if "SlotRiwayat" in m:
        h = s.inst("CaseHistory", one(m, "SlotRiwayat"), None, sizingH="fill")
        for k, (waktu, teks, tool) in enumerate(d["history"]):
            r = b.do("instance.slotInsert", {"id": h, "slot": "Baris", "component": s.c["CaseHistoryRow"]})["id"]
            s.set_props([r], {"Waktu": waktu, "Teks": teks, **({"Tool": tool} if tool else {"TampilTool": False})})
            b.do("node.set", {"ids": [r], "sizingH": "fill", **({"strokeTopWeight": 0} if k == 0 else {})})


def fill_dock(s, m, dock):
    """dock = ("panel", {props panel}, {label tombol per urutan}) | ("done", {props})"""
    kind, props = dock[0], dock[1]
    if kind == "done":
        s.inst("DoneBar", one(m, "SlotGerbang"), props, sizingH="fill")
        return
    i = s.inst("ApprovalPanel v4", one(m, "SlotGerbang"), props, sizingH="fill")
    labels = dock[2] if len(dock) > 2 else {}
    if labels:
        btns = s.nested(i)["Button"]
        for k, lb in labels.items():
            s.set_props([btns[k]], {"Label": lb})


def viewport_screen(key, page, fname, d, dock):
    s = Screen(key, page, fname)
    dk = dock_spec(True, y=700)
    spec = F(page, [case_spec(d, True), dk], fill=C["n50"], clip=True, w=1440, h=900, sh="fixed", sv="fixed", x=0, y=0)
    res = s.b.create(spec); m = idmap(spec, res)
    fill_case(s, m, d)
    fill_dock(s, m, dock)
    h = s.b.do("node.get", {"id": one(m, "Dock"), "fields": ["height"]})["height"]
    s.b.do("node.set", {"ids": [one(m, "Dock")], "y": 900 - h})
    s.finish()


def page_screen(key, page, fname, d):
    s = Screen(key, page, fname)
    spec = F(page, [case_spec(d, False)], layout="vertical", fill=C["n50"], w=1440, h=900, sh="fixed", sv="hug", x=0, y=0)
    res = s.b.create(spec); m = idmap(spec, res)
    fill_case(s, m, d)
    s.finish()


# Teks bawaan tiap State panel. Properti teks komponen punya SATU nilai bawaan untuk semua varian, jadi tiap layar menyebutkan teksnya sendiri.
PANEL_TEXT = {
    "Menyiapkan": {"Pertanyaan": "Menyiapkan yang akan dikirim…"},
    "BelumTerkirim": {"Pertanyaan": "Belum terkirim. Marketplace tidak menjawab.", "JalankanLabel": "Yang akan dikirim ulang",
                      "Pesan": "Marketplace tidak menjawab dalam 10 detik. Tidak ada yang berubah di marketplace, dan percobaan ini tercatat di riwayat keputusan."},
    "Kedaluwarsa": {"Pertanyaan": "Persetujuan kedaluwarsa",
                    "Pesan": "Persetujuan hanya berlaku 30 menit setelah disiapkan, supaya yang dikirim selalu sesuai data terbaru. Tidak ada yang dikirim ke marketplace."},
    "KasusBerubah": {"Pertanyaan": "Kasusnya berubah sejak saran ini dibuat",
                     "Pesan": "Ada data baru di kasus ini, jadi persetujuan tadi dibatalkan dan tidak ada yang dikirim. Muat ulang untuk melihat saran dengan data terbaru."},
    "NominalSalah": {"Pertanyaan": "Tawarkan refund Rp19.200 ke pembeli?", "Jalankan": "returns.offer\n  return_sn 2612110204\n  nominal Rp19.200",
                     "Setelah": "Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.", "NominalIsi": "Rp 90000",
                     "NominalPersen": "Nominal harus antara Rp1 dan Rp63.999."},
}


def panel(state, props=None, labels=None):
    return ("panel", {"State": state, **PANEL_TEXT.get(state, {}), **(props or {})}, labels or {})


# ---------------------------------------------------------------- Batch A
def s9():
    viewport_screen("s9", "S9 R-01 belum terkirim", "s9-r01-belum-terkirim", D_R01(), panel("BelumTerkirim"))


def s10():
    d = D_R01(count=4, clock=("Normal", "—", "menunggu keputusan marketplace"), badge=("Running", "Banding diproses"), summary=("9 langkah selesai", "dalam 5 detik"),
              verdict={"Label": "Status", "Judul": "Banding sedang ditinjau", "TampilFakta3": False,
                       "Isi": "Bukti sudah terkirim. Keputusan biasanya keluar dalam 5–7 hari kerja, dan kamu dapat notifikasi begitu ada kabar.",
                       "Fakta1Nilai": "3 file", "Fakta1Label": "bukti terkirim", "Fakta2Nilai": "18 Des", "Fakta2Label": "perkiraan keputusan keluar"},
              right=["putus", "temuan", "riwayat"],
              history=[("12 Des, 13.44", "Kamu mengajukan banding.", "returns.dispute"), ("12 Des, 13.44", "Bukti diunggah.", "returns.upload_proof"), ("12 Des, 08.44", "Pembeli mengajukan retur.", "")])
    viewport_screen("s10", "S10 R-01 berhasil", "s10-r01-berhasil", d, ("done", {"State": "Berhasil", "Judul": "Berhasil.", "Pesan": "Banding terkirim bersama buktinya."}))


def s11():
    viewport_screen("s11", "S11 R-01 kedaluwarsa", "s11-r01-kedaluwarsa", D_R01(), panel("Kedaluwarsa"))


def s12():
    viewport_screen("s12", "S12 R-01 kasus berubah", "s12-r01-kasus-berubah", D_R01(), panel("KasusBerubah"))


def s13():
    d = dict(title=TITLE_R04, meta=META_R04, clock=("Dekat", "9 j 04 m", "sisa waktu respons"), badge=("Pending", "Perlu keputusanmu"), alert=True, count=5, ev=EV_R04,
             summary=("7 langkah selesai", "dalam 4,2 detik"), verdict=V_R04, options=O_R04, findings=F_R04,
             history=[("12 Des, 09.44", "Pembeli mengajukan retur.", "")], right=["putus", "pilihan", "temuan", "riwayat"])
    viewport_screen("s13", "S13 R-04 nominal salah", "s13-r04-nominal-salah", d, panel("NominalSalah", {"KunciKode": "61f330c8,", "KunciTtl": "29:58", "TampilNominal": True}))


def s14():
    d = dict(title=TITLE_R04, meta=META_R04, clock=("Normal", "—", "menunggu balasan pembeli"), badge=("Pending", "Menunggu balasan pembeli"), alert=True, count=4, ev=EV_R04,
             summary=("8 langkah selesai", "dalam 4,6 detik"), verdict=V_R04, callout_bawah=("Biru kirim", "Tawaran Rp19.200 sudah dikirim. Pembeli bisa menerima, menolak, atau meminta nominal lain. Kamu dapat notifikasi begitu ada balasan."),
             findings=F_R04, history=[("12 Des, 13.43", "Kamu menawarkan refund Rp19.200.", "returns.offer"), ("12 Des, 09.43", "Pembeli mengajukan retur.", "")],
             right=["putus", "temuan", "riwayat"])
    viewport_screen("s14", "S14 R-04 menunggu balasan pembeli", "s14-r04-menunggu-pembeli", d,
                    ("done", {"State": "MenungguPembeli", "Judul": "Menunggu balasan pembeli.", "Pesan": "Tawaran Rp19.200 sudah dikirim pada 12 Des, 13.43."}))


def s5b():
    d = dict(title=TITLE_R04, meta=META_R04, clock=("Normal", "1 h 23 j", "sisa waktu respons"), badge=("Pending", "Perlu keputusanmu"), alert=True, count=5, ev=EV_R04,
             summary=("8 langkah selesai", "dalam 4,6 detik"),
             verdict={"Label": "Pembeli membalas", "Judul": "Pembeli minta Rp25.600", "TampilFakta3": False,
                      "Isi": "Kamu menawarkan Rp19.200 pada 12 Des, 13.43. Selisihnya Rp6.400, jauh lebih kecil daripada nilai barang kalau banding ditolak.",
                      "Fakta1Nilai": "Rp19.200", "Fakta1Label": "tawaranmu", "Fakta2Nilai": "Rp25.600", "Fakta2Label": "permintaan pembeli"},
             options=[("Suggested", "Setujui Rp25.600", "Rp25.600", "Hari ini", "Kasus selesai, barang tidak dikirim balik."),
                      ("Default", "Ajukan banding", "Rp0", "5–7 hari kerja", "Rp64.000 kalau banding ditolak. Dananya ditahan sampai ada keputusan.")],
             findings=F_R04, history=[("12 Des, 13.45", "Pembeli meminta Rp25.600.", ""), ("12 Des, 13.43", "Kamu menawarkan refund Rp19.200.", "returns.offer"), ("12 Des, 09.43", "Pembeli mengajukan retur.", "")],
             right=["putus", "pilihan", "temuan", "riwayat"])
    viewport_screen("s5b", "S5b R-04 G3 pembeli minta Rp25.600", "s5b-r04-g3", d,
                    panel("G3", {"Pertanyaan": "Pembeli minta Rp25.600. Setujui?", "Jalankan": "returns.accept_offer\n  return_sn 2612110204",
                                 "Setelah": "Rp25.600 dikirim ke pembeli, barang tidak dikirim balik, kasus ditutup.", "KunciKode": "a79e67a,", "KunciTtl": "29:58"}))


def s15():
    ev = dict(kiri="Foto", kanan="Video", pill="Belum jelas", ragu=True, ring=(True, False), strip="polos",
              props={"LabelKiri": "Foto dari pembeli", "MetaKiri": "foto 2 dari 2", "KeteranganKiri": "Foto mangkuk dengan retak halus",
                     "CaptionKiri": "Kata pembeli: ada retak di pinggir mangkuk", "PendukungKiri": "Tidak ada video unboxing",
                     "LabelKanan": "Video packing kamu", "MetaKanan": "0:18 / 0:20", "KeteranganKanan": "Frame video: kardus ditutup rapat",
                     "CaptionKanan": "Detik 0:18: kardus ditutup rapat", "PendukungKanan": "Mangkuk sudah terbungkus, pinggirnya tidak terlihat",
                     "Catatan": "Di video packing pinggir mangkuk tertutup bungkus, jadi retak sebelum dikirim tidak bisa dipastikan ada atau tidak."})
    d = dict(title="Pembeli bilang mangkuknya retak", meta=("R-06", "Mangkuk keramik 18 cm", "Rp72.000", "261210MK5R2V7J", "a***i"), clock=("Dekat", "11 j 39 m", "sisa waktu respons"),
             badge=("Pending", "Perlu keputusanmu"), alert=True, count=5, ev=ev, summary=("7 langkah selesai", "dalam 4,2 detik"), callout_top=("Kuning", KUNING_LOW),
             verdict={"Label": "Saran ReturJaga", "Judul": "Belum jelas, tawarkan refund sebagian",
                      "Isi": "Retaknya halus dan tidak terlihat di video packing, tapi pembeli juga tidak merekam unboxing. Bisa cacat produksi, bisa benturan. Lihat sendiri potongan videonya sebelum memutuskan.",
                      "Fakta1Nilai": "Lemah", "Fakta1Label": "bukti kedua pihak", "Fakta2Nilai": "Rp21.600", "Fakta2Label": "rugi", "Fakta3Nilai": "1–2 hari", "Fakta3Label": "lama proses"},
             options=[("Default", "Terima retur", "Rp72.000", "Tanpa bukti, hari ini", "Kasus langsung selesai, dana penuh kembali ke pembeli."),
                      ("Suggested", "Tawarkan refund 30%", "Rp21.600", "Lemah, 1–2 hari kerja", "Paling aman kalau penyebab retaknya tidak bisa dipastikan."),
                      ("Default", "Ajukan banding", "Rp0", "Lemah, 5–7 hari kerja", "Rp72.000 kalau banding ditolak. Video packing tidak memperlihatkan pinggir mangkuk.")],
             findings=[("Buyer", "Foto pembeli memperlihatkan retak halus di pinggir mangkuk", "Dari foto pembeli 2, cukup jelas, menguatkan posisi pembeli"),
                       ("Seller", "Kardus di foto pembeli tidak penyok", "Dari foto pembeli 1, cukup jelas, menguatkan posisimu"),
                       ("Netral", "Pinggir mangkuk tertutup bungkus di video packing", "Dari video packing 0:12, kurang jelas, tidak memihak")],
             history=[("12 Des, 11.44", "Pembeli mengajukan retur.", "")], right=["putus", "pilihan", "temuan", "riwayat"])
    viewport_screen("s15", "S15 R-06 keyakinan rendah", "s15-r06-keyakinan-rendah", d,
                    panel("Siap", {"Pertanyaan": "Tawarkan refund Rp21.600 ke pembeli?", "Jalankan": "returns.offer\n  return_sn 2612110219\n  nominal Rp21.600",
                                   "Setelah": "Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.", "TampilNominal": True, "NominalIsi": "Rp 21.600",
                                   "NominalPersen": "30% dari nilai barang", "TampilTidakBisaDitarik": False, "KunciKode": "ae2b0c26,", "KunciTtl": "29:58"}, {0: "Kirim tawaran Rp21.600"}))


def s16():
    ev = dict(kiri="Foto", kanan="Kosong", pill="Tidak bisa dibandingkan", ragu=True, ring=(False, False), strip=False, pesanan="261210GL8Q1N4S",
              props={"LabelKiri": "Foto dari pembeli", "MetaKiri": "foto 1 dari 1", "KeteranganKiri": "Foto 5 gelas di dalam kardus",
                     "CaptionKiri": "Kata pembeli: isinya 5, bukan 6", "PendukungKiri": "Tidak ada video unboxing",
                     "CaptionKanan": "Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan.",
                     "Catatan": "Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan."})
    d = dict(title="Pembeli bilang gelasnya cuma 5", meta=("R-07", "Set gelas kaca isi 6", "Rp96.000", "261210GL8Q1N4S", "d***o"), clock=("Normal", "1 hari", "sisa waktu respons"),
             badge=("Pending", "Perlu keputusanmu"), alert=True, count=5, ev=ev, summary=("7 langkah selesai", "dalam 4,2 detik"),
             verdict={"Label": "Saran ReturJaga", "Judul": "Refund harga 1 gelas",
                      "Isi": "Tidak ada video packing untuk pesanan ini, jadi kamu tidak punya bukti isi paket. Banding kecil peluangnya. Refund seharga satu gelas paling murah.",
                      "Fakta1Nilai": "Tidak ada", "Fakta1Label": "bukti kamu", "Fakta2Nilai": "Rp16.000", "Fakta2Label": "rugi", "Fakta3Nilai": "1–2 hari", "Fakta3Label": "lama proses"},
             options=[("Default", "Terima retur", "Rp96.000", "Tanpa bukti, hari ini", "Seluruh set dikirim balik, dana penuh kembali ke pembeli."),
                      ("Suggested", "Refund harga 1 gelas", "Rp16.000", "Tanpa bukti, 1–2 hari kerja", "Pembeli tetap pegang 5 gelas dan dapat ganti satu gelas."),
                      ("Default", "Ajukan banding", "Rp0", "Tanpa bukti, 5–7 hari kerja", "Rp96.000 kalau banding ditolak, dan tanpa video packing kemungkinan besar ditolak.")],
             findings=[("Buyer", "Foto pembeli memperlihatkan 5 gelas di dalam kardus", "Dari foto pembeli, cukup jelas, menguatkan posisi pembeli"),
                       ("Netral", "Tidak ada video packing yang tersambung ke nomor pesanan ini", "Dari data packing, jelas, tidak memihak")],
             history=[("12 Des, 12.44", "Pembeli mengajukan retur.", "")], right=["putus", "pilihan", "temuan", "riwayat"])
    viewport_screen("s16", "S16 R-07 tidak ada video packing", "s16-r07-tanpa-video", d,
                    panel("Siap", {"Pertanyaan": "Tawarkan refund Rp16.000 ke pembeli?", "Jalankan": "returns.offer\n  return_sn 2612110226\n  nominal Rp16.000",
                                   "Setelah": "Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.", "TampilNominal": True, "NominalIsi": "Rp 16.000",
                                   "NominalPersen": "17% dari nilai barang", "TampilTidakBisaDitarik": False, "KunciKode": "5496b4fa,", "KunciTtl": "29:58"}, {0: "Kirim tawaran Rp16.000"}))


def s17():
    ev = dict(kiri="Foto", kanan="Video", pill="Sedang dicek", ragu=False, ring=(False, False), strip=False, tanpa_contoh_kanan=True, tanpa_catatan=True,
              props={"LabelKiri": "Foto dari pembeli", "MetaKiri": "foto 1 dari 1", "KeteranganKiri": "Foto sandal rumah", "CaptionKiri": "Kata pembeli: ukurannya kekecilan", "PendukungKiri": "Belum dicocokkan",
                     "LabelKanan": "Video packing kamu", "MetaKanan": "0:27", "KeteranganKanan": "Video 0:27", "CaptionKanan": "Sedang diputar ulang", "PendukungKanan": "Video 0:27"})
    d = dict(title="Pembeli bilang ukurannya kekecilan", meta=("R-02", "Sandal rumah, ukuran 40", "Rp55.000", "261210SD4N6P1M", "m***t"), clock=("Normal", "1 h 3 j", "sisa waktu respons"),
             badge=("Failed", "Pemeriksaan gagal"), alert=True, count=5, ev=ev, summary=None, right=["hasil", "proses"],
             hasil=("cek", {"Judul": "Gagal di langkah 5: Bandingkan bukti",
                            "Isi": "Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong. Belum ada saran, dan tidak ada yang dikirim ke marketplace."}))
    page_screen("s17", "S17 R-02 pemeriksaan gagal", "s17-r02-pemeriksaan-gagal", d)


def s18():
    ev = dict(kiri="Kosong", kanan="Video", pill="Tidak cocok", ragu=False, ring=(False, True), strip=False, tanpa_catatan=True, kanan_icon="foto", tanpa_meta_kiri=True,
              props={"LabelKiri": "Dari pembeli", "CaptionKiri": "Kata pembeli: paket tidak sampai", "PendukungKiri": "Pembeli tidak melampirkan foto",
                     "LabelKanan": "Bukti serah terima kurir", "MetaKanan": "7 Des, 14.20", "KeteranganKanan": "Foto serah terima kurir",
                     "CaptionKanan": "Paket diletakkan di depan pintu", "PendukungKanan": "Foto dari aplikasi kurir"})
    d = dict(title="Pembeli bilang paketnya tidak sampai", meta=("R-05", "Rak bumbu 2 susun", "Rp112.000", "261205RB2C8H5T", "h***o"), clock=("Normal", "—", "kasus selesai"),
             badge=("Approved", "Selesai"), alert=True, count=5, ev=ev, summary=("9 langkah selesai", "dalam 5 detik"), right=["hasil", "temuan", "riwayat"],
             hasil=("hasil", {"Tone": "Ditolak", "Judul": "Banding ditolak",
                              "Isi": "Marketplace memutuskan pada 12 Des, 13.44. Dana Rp112.000 dikembalikan ke pembeli. Bukti yang kamu kirim tetap tersimpan di riwayat."}),
             findings=[("Seller", "Foto serah terima memperlihatkan paket di depan pintu alamat pembeli", "Dari aplikasi kurir, jelas, menguatkan posisimu")],
             history=[("12 Des, 13.44", "Marketplace menolak banding. Dana dikembalikan ke pembeli.", ""), ("9 Des, 12.44", "Kamu mengajukan banding.", "returns.dispute"),
                      ("9 Des, 12.44", "Bukti diunggah.", "returns.upload_proof"), ("7 Des, 12.04", "Kurir mencatat paket terkirim dengan foto serah terima.", "")])
    page_screen("s18", "S18 R-05 banding ditolak", "s18-r05-banding-ditolak", d)


def s19():
    ev = dict(kiri="Foto", kanan="Kosong", pill="Cocok: cacat produksi", ragu=False, ring=(True, False), strip=False, tanpa_catatan=True, kiri_icon="video", pesanan="261204KK3P9L2E",
              props={"LabelKiri": "Video unboxing pembeli", "MetaKiri": "0:08 / 0:19", "KeteranganKiri": "Frame video unboxing: jahitan ujung sobek",
                     "CaptionKiri": "Kata pembeli: jahitan ujungnya sobek", "PendukungKiri": "Sobek di jahitan, bukan bekas pakai",
                     "CaptionKanan": "Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan."})
    d = dict(title="Pembeli bilang kaus kakinya sobek", meta=("R-08", "Kaus kaki katun isi 3", "Rp45.000", "261204KK3P9L2E", "p***a"), clock=("Normal", "—", "kasus selesai"),
             badge=("Approved", "Selesai"), alert=True, count=5, ev=ev, summary=("8 langkah selesai", "dalam 4,6 detik"), right=["hasil", "temuan", "riwayat"],
             hasil=("hasil", {"Tone": "Netral", "Judul": "Retur diterima", "Isi": "Rp45.000 dikembalikan penuh ke pembeli pada 10 Des, 13.24."}),
             findings=[("Buyer", "Jahitan ujung sobek terlihat sejak paket dibuka", "Dari video pembeli 0:08, jelas, menguatkan posisi pembeli")],
             history=[("10 Des, 13.24", "Kamu menerima retur. Dana penuh dikembalikan ke pembeli.", "returns.confirm"), ("10 Des, 10.04", "Pembeli mengajukan retur.", "")])
    page_screen("s19", "S19 R-08 selesai", "s19-r08-selesai", d)


# ---------------------------------------------------------------- M4: R-01 di HP (panel ringkas tertutup dan terbuka)
def m4():
    s = Screen("m4", "M4 R-01 di HP", "m4-r01-hp")
    b = s.b
    d = D_R01()
    def frame(name, x, state):
        idr, barang, nilai, psn, pembeli = d["meta"]
        back = F("Kembali", [icon("arrow-left", C["tol_blue"]), T("KembaliTeks", "Antrean retur", TEXT["sm"], W_SEMI, C["tol_blue"])], layout="horizontal", gap=SP["2"], cross="center")
        meta = F("Meta", [meta_item("Kasus", idr, mono=True), meta_item("Barang", barang), meta_item("Nilai", nilai), meta_item("Pesanan", psn, mono=True, bold=False), meta_item("Pembeli", pembeli)],
                 layout="horizontal", gap=SP["4"], crossGap=SP["1"], wrap=True, w=358, h=80, sh="fill", sv="hug")
        isi = F("Isi", [back, F("Judul", [T("JudulKasus", d["title"], TEXT["xl"], W_SEMI, C["n900"], wrap=True), meta], layout="vertical", gap=SP["2"], w=358, h=140, sh="fill", sv="hug"),
                        F("Jam", layout="horizontal", gap=SP["3"], cross="center", sh="hug", sv="hug", pad=[SP["2"], 0, SP["2"], 0]),
                        F("SlotBukti", layout="vertical", w=358, h=700, sh="fill", sv="hug")],
                layout="vertical", gap=SP["4"], pad=[SP["4"], SP["4"], SP["12"], SP["4"]], w=390, h=800, sh="fill", sv="hug")
        dock = F("Dock", [F("SlotGerbang", layout="vertical", w=358, h=200, sh="fill", sv="hug")], layout="vertical", pad=[SP["3"], SP["4"], SP["3"], SP["4"]], fill=C["n50"], w=390, h=240,
                 sh="fixed", sv="hug", **side(top=1), x=0, y=600)
        spec = F(name, [F("Konten", [slot("SlotHeader", 390, 65), isi], layout="vertical", w=390, h=844, sh="fixed", sv="hug", x=0, y=0), dock],
                 fill=C["n50"], clip=True, w=390, h=844, sh="fixed", sv="fixed", x=x, y=0)
        res = b.create(spec); m = idmap(spec, res)
        s.header(one(m, "SlotHeader"), alert=False, active="Antrean", count=5, layout="HP")
        lv, sisa, ket = d["clock"]
        cd = s.inst("Countdown", one(m, "Jam"), {"Level": lv, "Sisa": sisa, "Keterangan": ket})
        b.do("node.set", {"ids": [s.text_in(cd, "Sisa")], "fontSize": TEXT["xl"]})
        s.inst("StatusBadge", one(m, "Jam"), {"Status": "Pending", "Label": "Perlu keputusanmu"})
        fill_evidence(s, one(m, "SlotBukti"), d["ev"], hp=True)
        s.inst("ApprovalPanel v4", one(m, "SlotGerbang"), {"State": state}, sizingH="fill")
        h = b.do("node.get", {"id": one(m, "Dock"), "fields": ["height"]})["height"]
        b.do("node.set", {"ids": [one(m, "Dock")], "y": 844 - h})
    frame("M4a R-01 HP panel tertutup", 0, "HPTertutup")
    frame("M4b R-01 HP panel terbuka", 470, "HPTerbuka")
    s.finish()


BATCH_A = ["s9", "s10", "s11", "s12", "s13", "s14", "s5b", "s15", "s16", "s17", "s18", "s19", "m4"]

if __name__ == "__main__":
    for k in (sys.argv[1:] or BATCH_A):
        globals()[k]()
