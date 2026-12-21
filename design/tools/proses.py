"""proses — komponen linimasa "Proses" di halaman kasus (v5), dipanggil dari gen_clockwork.py.
ProcessStage (kepala tahap, 7 status, badan = slot "Langkah"), ProcessStep (jenis x status, detail teknis tertutup/terbuka),
ProcessRound (judul putaran), ProcessFold (kepala bagian yang bisa dilipat di HP).
Semua nilai dari tokens.json lewat dsl.py. Data contoh sintetis, konteks Indonesia.
Jalankan sendiri untuk lembar uji cepat (butuh components-clockwork.figcraft):  python3 design/tools/proses.py"""
import os, subprocess, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from dsl import *
from comp import *
from kondisi import Env

# status tahap: (isi penanda, ikon, warna ikon, kata status, warna kata). Kuning = menunggu manusia; netral = dilewati, kedaluwarsa, belum dimulai.
STAGE_STATUS = {
    "Selesai":     (C["tint_green"], "check", C["tol_green"], "Selesai", C["tol_green"]),
    "Berjalan":    (C["tint_blue"], "loader-circle", C["tol_blue"], "Berjalan", C["tol_blue"]),
    "Menunggu":    (C["tint_yellow"], "user", C["tol_yellow"], "Menunggu kamu", C["tol_yellow"]),
    "Gagal":       (C["tint_red"], "circle-alert", C["tol_red"], "Gagal", C["tol_red"]),
    "Dilewati":    (C["n100"], "minus", C["n600"], "Dilewati", C["n600"]),
    "Kedaluwarsa": (C["n100"], "timer", C["n600"], "Kedaluwarsa", C["n600"]),
    "Belum":       (None, None, None, "Belum dimulai", C["n600"]),
}
# status langkah: (warna kata, kata bawaan). Ikon jenis ikut warna status hanya untuk Berjalan, Menunggu, Gagal.
STEP_STATUS = {
    "Selesai":  (C["tol_green"], "Selesai", C["n600"]),
    "Berjalan": (C["tol_blue"], "Berjalan", C["tol_blue"]),
    "Menunggu": (C["tol_yellow"], "Menunggu kamu", C["tol_yellow"]),
    "Gagal":    (C["tol_red"], "Gagal", C["tol_red"]),
    "Dilewati": (C["n600"], "Dilewati", C["n600"]),
    "Antre":    (C["n600"], "Antre", C["n600"]),
}
KIND_ICON = {"Baca": "eye", "Analisis": "search", "Tulis": "send", "Keputusan": "user", "Tunggu": "timer"}
INDENT = SP["4"] + 28 + SP["3"]          # kiri teks tahap: padding 16 + penanda 28 + jarak 12 = 56
INDENT_DETAIL = INDENT + 20 + SP["3"]    # kiri teks langkah: + ikon 20 + jarak 12 = 88
STAGE_W = 700


def panah(name, size, flip=False):
    return F(name, [icon("chevron-down", C["n600"], size=size)], layout="horizontal", main="center", cross="center", w=size, h=size, sh="fixed", sv="fixed")


def stage_spec(status):
    fill_m, ic, icol, kata, kcol = STAGE_STATUS[status]
    if ic:
        penanda = F("Penanda", [icon(ic, icol, size=16)], layout="horizontal", main="center", cross="center", fill=fill_m, radius=R["pill"], w=28, h=28, sh="fixed", sv="fixed")
    else:   # belum dimulai: lingkaran kosong
        penanda = F("Penanda", w=28, h=28, sh="fixed", sv="fixed", stroke=C["n400"], sw=1, radius=R["pill"])
    muted = status in ("Belum", "Dilewati")
    kepala = F("Kepala", [
        penanda,
        F("Teks", [T("Judul", "4. Keputusanmu", TEXT["md"], W_SEMI, C["n600"] if muted else C["n900"], wrap=True),
                   F("Ringkas", [T("Kata", kata, TEXT["sm"], W_SEMI, kcol), T("Sisa", "· 1 langkah", TEXT["sm"], W_REG, C["n600"], wrap=True),
                                 F("Tag", [T("TagTeks", "Keyakinan rendah", TEXT["xs"], W_SEMI, C["tol_yellow"])], layout="horizontal", main="center", cross="center",
                                   pad=[0, SP["2"], 0, SP["2"]], fill=C["tint_yellow"], radius=R["pill"], w=110, h=20, sh="hug", sv="fixed")],
                     layout="horizontal", gap=SP["1"], wrap=True, crossGap=SP["1"], cross="center", w=300, h=20, sh="fill", sv="hug")],
          layout="vertical", gap=SP["1"], w=300, h=48, sh="fill", sv="hug"),
        panah("Panah", 20)],
        layout="horizontal", gap=SP["3"], cross="min", pad=SP["4"], w=STAGE_W, h=64, sh="fill", sv="hug")
    body = F("Langkah", layout="vertical", w=STAGE_W, h=4, sh="fill", sv="hug")
    kw = dict(fill=C["tint_yellow"], stroke=C["yellow"], sw=1) if status == "Menunggu" else dict(fill="none", **side(top=1))
    return F("ProcessStage", [kepala, body], layout="vertical", w=STAGE_W, h=64, sh="fixed", sv="hug", kind="component", **kw)


def spacer(name, w):
    """Penyorong lebar tetap (indentasi 56 dan 88 px tidak ada di size.space, jadi bukan padding)."""
    return F(name, w=w, h=1, sh="fixed", sv="fixed")


def step_spec(kind, status, hp=False):
    kcol, kata, ikcol = STEP_STATUS[status]
    ikon = icon(KIND_ICON[kind], ikcol, label="Ikon jenis", size=20)
    label = T("Label", "Ambil detail retur", TEXT["sm"], W_REG, C["n900"] if status != "Antre" else C["n600"], wrap=True)
    w = 358 if hp else STAGE_W
    pad = [SP["3"], SP["4"], SP["3"], SP["4"]]
    indent = spacer("Indent", INDENT - SP["4"] - SP["3"])     # ikon mulai di x = 56 (sejajar teks judul tahap)
    if hp:   # HP: status dan waktu di bawah kalimat, supaya kalimatnya tidak menyempit
        baris = F("Baris", [indent, ikon, F("Teks", [label, F("Meta", [T("Status", kata, TEXT["xs"], W_SEMI, kcol), T("Waktu", "14.02.18", TEXT["xs"], W_REG, C["n600"], tnum=True)],
                                                      layout="horizontal", gap=SP["2"], cross="center", sh="hug", sv="hug")], layout="vertical", gap=SP["1"], w=200, h=44, sh="fill", sv="hug"),
                            panah("PanahLangkah", 16)],
                  layout="horizontal", gap=SP["3"], cross="min", pad=pad, w=w, h=44, sh="fill", sv="hug")
    else:
        baris = F("Baris", [indent, ikon, label,
                            F("Meta", [T("Status", kata, TEXT["xs"], W_SEMI, kcol), T("Waktu", "14.02.18", TEXT["xs"], W_REG, C["n600"], tnum=True)],
                              layout="vertical", gap=0, cross="max", w=96, h=32, sh="hug", sv="hug"),
                            panah("PanahLangkah", 16)],
                  layout="horizontal", gap=SP["3"], cross="min", pad=pad, w=w, h=44, sh="fill", sv="hug")
    dl = INDENT if hp else INDENT_DETAIL
    def row(name, lab, node):
        if hp:   # HP: label di atas nilai
            return F(name, [T(name + "Label", lab, TEXT["xs"], W_SEMI, C["n600"]), node], layout="vertical", gap=SP["1"], w=w - dl - SP["4"], h=40, sh="fill", sv="hug")
        return F(name, [T(name + "Label", lab, TEXT["xs"], W_SEMI, C["n600"], w=96), node], layout="horizontal", gap=SP["3"], cross="min", w=w - dl - SP["4"], h=20, sh="fill", sv="hug")
    kode = F("KodeIsi", [icon("lock", C["n600"], size=14), T("Kode", "4d26064a", TEXT["xs"], W_REG, C["n800"], mono=True)], layout="horizontal", gap=SP["1"], cross="center", sh="hug", sv="hug")
    isi = F("Isi", [
        row("BarisGerbang", "Gerbang", T("Gerbang", "G2 · Kirim paket bukti", TEXT["sm"], W_REG, C["n900"], wrap=True)),
        row("BarisTool", "Tool", T("Tool", "returns.get_return_detail", TEXT["sm"], W_REG, C["n900"], mono=True, wrap=True)),
        row("BarisParam", "Parameter", T("Param", "return_sn 2612110187", TEXT["sm"], W_REG, C["n900"], mono=True, wrap=True)),
        row("BarisHasil", "Hasil", T("Hasil", "Alasan: barang tidak lengkap. Diajukan 12 Des, 08.44.", TEXT["sm"], W_REG, C["n900"], wrap=True)),
        row("BarisKode", "Kode kunci", kode)],
        layout="vertical", gap=SP["2"], w=w - dl - SP["4"], h=100, sh="fill", sv="hug")
    detail = F("Detail", [spacer("IndentDetail", dl - SP["4"]), isi], layout="horizontal", gap=0, pad=[0, SP["4"], SP["3"], SP["4"]], w=w, h=100, sh="fill", sv="hug")
    return F("ProcessStep", [baris, detail], layout="vertical", w=w, h=44, sh="fixed", sv="hug", kind="component")


def build_process(env):
    b = env.b

    # ================= ProcessStage =================
    env.section("ProcessStage", "Status · Selesai · Berjalan · Menunggu (kuning, latar tint.yellow + garis kuning 1 px: bobot terkuat, hanya tahap Keputusanmu) · Gagal · Dilewati · Kedaluwarsa · Belum (lingkaran kosong) · kepala = penanda 28 + judul + kata status warna + ringkasan satu baris (+ tag kuning \"Keyakinan rendah\", boolean TampilTag) + panah · badan = slot \"Langkah\" (ProcessStep) · tertutup = badan kosong, panah ke bawah; terbuka = panah diputar 180°")
    names = list(STAGE_STATUS)
    st_set, _, st_maps = env.vset("ProcessStage", [(f"Status={s}", stage_spec(s)) for s in names],
        text_props={"Judul": ("4. Keputusanmu", "Judul"), "Kata": ("Menunggu kamu", "Kata"), "Sisa": ("· 1 langkah", "Sisa"), "Tag": ("Keyakinan rendah", "TagTeks")},
        bool_props={"TampilTag": (False, "Tag")}, gap=0, wrap_w=2 * STAGE_W + 160)
    b.do("component.makeSlot", {"id": one(st_maps[0], "Langkah"), "name": "Langkah"})
    for m in st_maps[1:]:   # properti slot milik set; varian lain mengikat layer "Langkah" ke properti yang sama
        b.do("component.bindProperty", {"layer": one(m, "Langkah"), "property": "Langkah", "field": "slot"})
    env.advance(st_set)

    # ================= ProcessStep =================
    env.section("ProcessStep", "Layout · Desktop (status dan waktu di kanan) · HP (di bawah kalimat; detail teknis: label di atas nilai) × Jenis · Baca (mata) · Analisis (kaca pembesar) · Tulis (kirim) · Keputusan (orang) · Tunggu (jam) × Status · Selesai · Berjalan · Menunggu · Gagal · Dilewati · Antre · kalimat seller + waktu + status; Detail (boolean) membuka detail teknis: Gerbang (hanya keputusan), Tool (mono), Parameter, Hasil, Kode kunci (mono 12, hanya aksi tulis) · keyakinan rendah = varian Menunggu (kuning) dengan kata \"Keyakinan rendah\" · nama tool hanya muncul di sini")
    variants = [(f"Jenis={k}, Status={s}, Layout={lay}", step_spec(k, s, lay == "HP")) for lay in ("Desktop", "HP") for k in KIND_ICON for s in STEP_STATUS]
    sp_set, _, sp_maps = env.vset("ProcessStep", variants,
        text_props={"Label": ("Ambil detail retur", "Label"), "KataStatus": ("Selesai", "Status"), "Waktu": ("14.02.18", "Waktu"), "Tool": ("returns.get_return_detail", "Tool"),
                    "Param": ("return_sn 2612110187", "Param"), "Hasil": ("Alasan: barang tidak lengkap. Diajukan 12 Des, 08.44.", "Hasil"), "Kode": ("4d26064a", "Kode"),
                    "Gerbang": ("G2 · Kirim paket bukti", "Gerbang")},
        bool_props={"Detail": (False, "Detail")}, gap=0, wrap_w=2 * STAGE_W + 160)
    env.advance(sp_set)

    # ================= ProcessRound =================
    env.section("ProcessRound", "1 komponen · judul putaran di antara tahap (putaran kedua dan seterusnya): neutral.100, garis atas dan bawah 1 px · riwayat putaran pertama tidak ditimpa")
    pr_spec = F("ProcessRound", [T("Judul", "Putaran 2 · pembeli minta Rp25.600", TEXT["sm"], W_SEMI, C["n800"], wrap=True)],
                layout="horizontal", pad=[SP["2"], SP["4"], SP["2"], SP["4"]], fill=C["n100"], w=STAGE_W, h=36, sh="fixed", sv="hug", kind="component", **side(top=1, bottom=1))
    pr_id, prm = env.comp(pr_spec)
    env.add_text_props(pr_id, prm, {"Judul": ("Putaran 2 · pembeli minta Rp25.600", "Judul")})
    env.advance(pr_id)

    # ================= ProcessFold =================
    env.section("ProcessFold", "Open · Tidak · Ya · kepala bagian Proses di HP (358): judul 20/600 + ringkasan \"3 dari 6 tahap selesai\" + panah · tertutup = daftar tahap disembunyikan; terbuka = tahap aktif tetap terbuka · di desktop tidak dipakai (daftar selalu tampil)")
    def fold(open_):
        return F("ProcessFold", [
            F("Teks", [T("Judul", "Proses", TEXT["lg"], W_SEMI, C["n900"]), T("Ringkas", "3 dari 6 tahap selesai, sekarang di Keputusanmu", TEXT["sm"], W_REG, C["n600"], wrap=True)],
              layout="vertical", gap=0, w=300, h=48, sh="fill", sv="hug"),
            icon("chevron-up" if open_ else "chevron-down", C["n600"])],
            layout="horizontal", gap=SP["3"], cross="center", pad=[SP["2"], 0, SP["2"], 0], w=358, h=48, sh="fixed", sv="hug", kind="component")
    pf_set, _, _ = env.vset("ProcessFold", [("Open=Tidak", fold(False)), ("Open=Ya", fold(True))],
        text_props={"Ringkas": ("3 dari 6 tahap selesai, sekarang di Keputusanmu", "Ringkas")}, gap=16)
    env.advance(pf_set)
    return {"ProcessStage": st_set, "ProcessStep": sp_set, "ProcessRound": pr_id, "ProcessFold": pf_set}


if __name__ == "__main__":
    from fcb import Builder
    BASE = os.path.join(DESIGN, "components-clockwork.figcraft")
    out = os.path.join(DESIGN, "_scratch", "proses-test")
    os.makedirs(os.path.dirname(out), exist_ok=True)
    b = Builder(BASE, os.path.join(DESIGN, ".build", "pt"))
    base = b.components()
    env = Env(b, 0, base["Button"], base["StatusBadge"])
    b.do("page.add", {"name": "Uji Proses"})
    b.do("page.setBackground", {"color": C["n50"]})
    env.x0, env.y = 0, 64
    build_process(env)
    b.do("select.none", {})
    n = b.finish(out + ".json", out + ".figcraft")
    b.cleanup()
    print(f"proses-test: {n} langkah")
    subprocess.run(["figcraft-cli", "render", out + ".figcraft", "-o", out + ".png", "--page", "Uji Proses", "--scale", "1"], check=True)
