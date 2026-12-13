"""panel — ApprovalPanel v5 (panel persetujuan G1, G2, G3 dalam bahasa seller), dipanggil dari gen_returjaga.py.
v5 (menggantikan v4): isi utama = judul berupa pertanyaan + daftar "Yang akan dikirim" (satu baris per aksi, kalimat biasa, tanpa nama method,
return_sn, nama berkas, atau kode hash). Baris kunci cukup "Berlaku mm:ss" + tautan kecil "Lihat detail" (membuka tahap Kirim ke marketplace di Proses).
Kode isi (hash) pindah ke detail teknis di Proses. Pesan keadaan (kedaluwarsa, berubah, gagal kirim, nominal salah) tetap sama.
Semua nilai dari tokens.json lewat dsl.py."""
from dsl import *

NAME = "ApprovalPanel v5"
AKSI_G2 = ["Ajukan banding: barang dikirim sesuai pesanan.", "Lampirkan bukti: berkas bukti (PDF) dan 2 potongan video packing."]
AKSI_NOMINAL = ["Tawarkan refund sebagian Rp19.200 ke pembeli."]
SETELAH_G2 = "Marketplace akan meninjau banding ini. Dananya ditahan sampai ada keputusan."
TITLE_G2 = "Ajukan banding untuk retur Botol minum 1 L + tutup, lengkap dengan buktinya?"
AP_STATES = ["Siap", "Menyiapkan", "Mengirim", "NominalSalah", "BelumTerkirim", "Kedaluwarsa", "KasusBerubah", "G3", "HPTertutup", "HPTerbuka", "HPG3"]


def kunci():
    """Baris kunci: gembok + "Berlaku 29:59" + tautan kecil "Lihat detail"."""
    return F("Kunci", [F("Berlaku", [icon("lock", C["n600"], size=14), T("KunciA", "Berlaku", TEXT["xs"], W_REG, C["n600"]),
                                      T("KunciTtl", "29:59", TEXT["xs"], W_SEMI, C["n800"], tnum=True)],
                         layout="horizontal", gap=SP["1"], cross="center", sh="hug", sv="hug"),
                       T("LihatDetail", "Lihat detail", TEXT["xs"], W_SEMI, C["tol_blue"], textDecoration="underline")],
             layout="horizontal", gap=SP["3"], cross="center", pad=[SP["1"], 0, 0, 0], sh="hug", sv="hug")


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


def judul(ic, col, text):
    return F("Judul", [icon(ic, col), T("Pertanyaan", text, TEXT["md"], W_SEMI, C["n900"], wrap=True)], layout="horizontal", gap=SP["2"], cross="center", sh="fill", sv="hug")


def blok_aksi(label, lines):
    """Daftar kalimat seller: titik 6 px + satu kalimat per aksi. Baris kedua bernama Aksi2 supaya bisa disembunyikan (G1 dan G3 hanya satu aksi)."""
    rows = []
    for i, t_ in enumerate(lines, 1):
        rows.append(F(f"Aksi{i}", [F("TitikWrap", [F("Titik", w=6, h=6, sh="fixed", sv="fixed", fill=C["n600"], radius=R["pill"])], layout="vertical", main="center", cross="center", w=6, h=21, sh="fixed", sv="fixed"),
                                   T(f"AksiTeks{i}", t_, TEXT["sm"], W_REG, C["n900"], wrap=True)],
                      layout="horizontal", gap=SP["2"], cross="min", sh="fill", sv="hug"))
    return F("Blok", [T("JalankanLabel", label, TEXT["xs"], W_REG, C["n600"]), F("DaftarAksi", rows, layout="vertical", gap=SP["1"], sh="fill", sv="hug")],
             layout="vertical", gap=SP["1"], sh="fill", sv="hug")


def skel_lines(widths=(1.0, 0.6)):
    return [F(f"Skel{i}", w=int(300 * f), h=14, sh="fixed", sv="fixed", fill=C["n100"], radius=R["sm"]) for i, f in enumerate(widths)]


GATE = dict(layout="horizontal", gap=SP["8"], crossGap=SP["3"], wrap=True, cross="center", pad=[SP["4"], SP["6"], SP["4"], SP["6"]], radius=R["md"], w=1376, h=150, sh="fixed", sv="hug", kind="component")


def tombol():
    return F("Tombol", [], layout="horizontal", gap=SP["2"], crossGap=SP["2"], wrap=True, cross="center", w=200, h=48, sh="hug", sv="hug")


def kiri(kids):
    return F("Kiri", kids, layout="vertical", gap=SP["2"], w=520, h=140, sh="fill", sv="hug", minWidth=280)


def tengah(kids):
    return F("Tengah", kids, layout="vertical", gap=SP["1"], w=480, h=100, sh="fill", sv="hug", minWidth=240, maxWidth=440)


def nominal_hp():
    return F("Nominal", [T("NominalLabel", "Nominal tawaran", TEXT["sm"], W_REG, C["n900"]),
                         F("NominalInput", [T("NominalIsi", "Rp 19.200", TEXT["md"], W_REG, C["n900"], tnum=True)], layout="horizontal", cross="center", pad=[0, SP["3"], 0, SP["3"]],
                           fill=C["n0"], stroke=C["n200"], radius=R["md"], w=120, h=40, sh="fixed", sv="fixed"),
                         T("NominalPersen", "30% dari nilai barang", TEXT["sm"], W_REG, C["n600"])], layout="horizontal", gap=SP["2"], cross="center", wrap=True, crossGap=SP["1"], pad=[SP["1"], 0, 0, 0], sh="fill", sv="hug")


def ap_state(state):
    yel = dict(fill=C["tint_yellow"], stroke=C["yellow"])
    if state == "Menyiapkan":
        return F(NAME, [
            kiri([judul("triangle-alert", C["tol_yellow"], "Menyiapkan yang akan dikirim…"),
                  F("Blok", [T("JalankanLabel", "Yang akan dikirim", TEXT["xs"], W_REG, C["n600"])] + skel_lines(), layout="vertical", gap=SP["2"], sh="fill", sv="hug")]),
            tengah([T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"])] + skel_lines((1.0,))), tombol()], **GATE, **yel)
    if state in ("Siap", "Mengirim", "G3"):
        return F(NAME, [
            kiri([judul("triangle-alert", C["tol_yellow"], TITLE_G2), blok_aksi("Yang akan dikirim", AKSI_G2), kunci()]),
            tengah([T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"]), T("Setelah", SETELAH_G2, TEXT["sm"], W_REG, C["n900"], wrap=True), nominal(), irr()]), tombol()], **GATE, **yel)
    if state == "NominalSalah":
        return F(NAME, [
            kiri([judul("triangle-alert", C["tol_yellow"], "Tawarkan refund Rp19.200 ke pembeli?"), blok_aksi("Yang akan dikirim", AKSI_NOMINAL), kunci()]),
            tengah([T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"]),
                    T("Setelah", "Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.", TEXT["sm"], W_REG, C["n900"], wrap=True),
                    nominal(True), T("NominalPesan", "Nominal harus antara Rp1 dan Rp63.999.", TEXT["sm"], W_SEMI, C["tol_red"], wrap=True)]), tombol()], **GATE, **yel)
    if state == "BelumTerkirim":
        return F(NAME, [
            kiri([judul("circle-alert", C["tol_red"], "Belum terkirim. Marketplace tidak menjawab."),
                  T("Pesan", "Marketplace tidak menjawab dalam 10 detik. Tidak ada yang berubah di marketplace, dan percobaan ini tercatat di riwayat keputusan.", TEXT["sm"], W_REG, C["n800"], wrap=True)]),
            tengah([blok_aksi("Yang akan dikirim ulang", AKSI_G2)]), tombol()], **GATE, fill=C["tint_red"], stroke=C["red"])
    if state == "Kedaluwarsa":
        return F(NAME, [
            kiri([judul("timer", C["n600"], "Persetujuan kedaluwarsa"),
                  T("Pesan", "Persetujuan hanya berlaku 30 menit setelah disiapkan, supaya yang dikirim selalu sesuai data terbaru. Tidak ada yang dikirim ke marketplace.", TEXT["sm"], W_REG, C["n800"], wrap=True)]),
            tombol()], **GATE, fill=C["n0"], stroke=C["n400"])
    if state == "KasusBerubah":
        return F(NAME, [
            kiri([judul("info", C["n600"], "Kasusnya berubah sejak saran ini dibuat"),
                  T("Pesan", "Ada data baru di kasus ini, jadi persetujuan tadi dibatalkan dan tidak ada yang dikirim. Muat ulang untuk melihat saran dengan data terbaru.", TEXT["sm"], W_REG, C["n800"], wrap=True)]),
            tombol()], **GATE, fill=C["n0"], stroke=C["n400"])
    # HP: 358 px, ringkas (judul, "Tidak bisa ditarik kembali", nominal, tombol, tautan "Lihat yang akan dikirim")
    hp = dict(layout="vertical", gap=SP["2"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], radius=R["md"], w=358, h=200, sh="fixed", sv="hug", kind="component", **yel)
    lihat = lambda t_, ic: F("Lihat", [T("LihatTeks", t_, TEXT["sm"], W_SEMI, C["tol_blue"]), icon(ic, C["tol_blue"], size=16)], layout="horizontal", gap=SP["1"], cross="center", sh="hug", sv="hug")
    btns = F("Tombol", [], layout="horizontal", gap=SP["2"], cross="center", w=326, h=48, sh="fill", sv="hug")
    if state == "HPG3":   # tiga tombol (Setujui, Ajukan banding, Batal): membungkus ke baris kedua
        btns = F("Tombol", [], layout="horizontal", gap=SP["2"], crossGap=SP["2"], wrap=True, cross="center", w=326, h=48, sh="fill", sv="hug")
        return F(NAME, [judul("triangle-alert", C["tol_yellow"], "Pembeli minta Rp25.600. Setujui?"), lihat("Lihat yang akan dikirim", "chevron-down"), irr(), btns], **hp)
    if state == "HPTertutup":
        return F(NAME, [judul("triangle-alert", C["tol_yellow"], TITLE_G2), lihat("Lihat yang akan dikirim", "chevron-down"), nominal_hp(), irr(), btns], **hp)
    return F(NAME, [judul("triangle-alert", C["tol_yellow"], TITLE_G2), lihat("Sembunyikan", "chevron-up"), blok_aksi("Yang akan dikirim", AKSI_G2), kunci(),
                    F("Setelah", [T("SetelahLabel", "Setelah ini", TEXT["xs"], W_REG, C["n600"]), T("Setelah", SETELAH_G2, TEXT["sm"], W_REG, C["n900"], wrap=True)],
                      layout="vertical", gap=SP["1"], sh="fill", sv="hug"), nominal_hp(), irr(), btns], **hp)


TEXT_PROPS = {"Pertanyaan": (TITLE_G2, "Pertanyaan"), "Aksi1": (AKSI_G2[0], "AksiTeks1"), "Aksi2": (AKSI_G2[1], "AksiTeks2"),
              "JalankanLabel": ("Yang akan dikirim", "JalankanLabel"), "Setelah": (SETELAH_G2, "Setelah"), "Pesan": ("Marketplace tidak menjawab dalam 10 detik.", "Pesan"),
              "NominalIsi": ("Rp 19.200", "NominalIsi"), "NominalPersen": ("30% dari nilai barang", ["NominalPersen", "NominalPesan"]), "KunciTtl": ("29:59", "KunciTtl")}
BOOL_PROPS = {"TampilNominal": (False, "Nominal"), "TampilTidakBisaDitarik": (True, "TidakBisaDitarik"), "TampilKunci": (True, "Kunci"), "TampilAksi2": (True, "Aksi2")}
# tombol per varian (instance Button bersarang: urutan = Approve/Primary, [Neutral], Reject)
BTNS = {"Siap": [("Approve", "Ajukan banding"), ("Reject", "Batal")], "Menyiapkan": [("Approve", "Menyiapkan…"), ("Reject", "Batal")],
        "Mengirim": [("Approve", "Mengirim…"), ("Reject", "Batal")], "NominalSalah": [("Approve", "Kirim tawaran Rp90.000"), ("Reject", "Batal")],
        "BelumTerkirim": [("Primary", "Coba lagi"), ("Reject", "Batal")], "Kedaluwarsa": [("Primary", "Siapkan ulang"), ("Reject", "Batal")],
        "KasusBerubah": [("Primary", "Muat ulang kasus")], "G3": [("Approve", "Setujui Rp25.600"), ("Neutral", "Ajukan banding"), ("Reject", "Batal")],
        "HPTertutup": [("Approve", "Ajukan banding"), ("Reject", "Batal")], "HPTerbuka": [("Approve", "Ajukan banding"), ("Reject", "Batal")],
        "HPG3": [("Approve", "Setujui Rp25.600"), ("Neutral", "Ajukan banding"), ("Reject", "Batal")]}


def build_panel(env, nested, y_title="ApprovalPanel v5"):
    """Set varian + tombol. Mengembalikan (id_set, peta per varian)."""
    b = env.b
    ap_id, _ids, ap_maps = env.vset(NAME, [(f"State={s}", ap_state(s)) for s in AP_STATES], direction="vertical", gap=16, wrap_w=1600,
                                    text_props=TEXT_PROPS, bool_props=BOOL_PROPS)
    for s_, m in zip(AP_STATES, ap_maps):
        for k, (st_, lb) in enumerate(BTNS[s_]):
            i = nested(one(m, "Tombol"), env.BTN, {"State": st_, "Label": lb})
            if s_.startswith("HP"):
                b.do("node.set", {"ids": [i], "sizingH": "fill" if s_ != "HPG3" else "hug"})
            elif (s_ in ("Menyiapkan",) and k == 0) or (s_ == "NominalSalah" and k == 0):
                b.do("node.set", {"ids": [i], "opacity": 0.55})
            elif s_ == "Mengirim":
                b.do("node.set", {"ids": [i], "opacity": 0.75 if k == 0 else 0.55})
    return ap_id, ap_maps
