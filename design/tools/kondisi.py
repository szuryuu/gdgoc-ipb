"""kondisi — komponen kondisi layar ReturJaga v4 (prompt v4 §3), dipanggil dari gen_returjaga.py.
StateBlock, Callout, Toast, Modal, NetBanner, Skeleton, DoneBar, ResultPanel, CheckFailedPanel, EvidenceEmpty, EvidencePlaceholder,
HistoryRow + HistoryTable, FilterChip, UploadField, OrderField, UploadProgress, UploadResult, TelegramCode, TelegramPreview, CaseHistory.
(CaseHistory + CaseHistoryRow ditambah di luar daftar prompt: prototipe memuat daftar "Riwayat kasus" di semua kasus.)
Semua nilai dari tokens.json lewat dsl.py. Data contoh sintetis, konteks Indonesia.
Env membungkus Builder + posisi lembar komponen; set varian "toleran": properti hanya diikat ke layer yang ada di varian itu."""
from dsl import *
from comp import *

IMG_W, IMG_H = 291, 218


class Env:
    def __init__(self, b, y, BTN, BADGE):
        self.b, self.y, self.BTN, self.BADGE = b, y, BTN, BADGE
        self.ids = {}
        self.x0 = 0          # kolom lembar: 0 = kolom komponen lama, 1700 = kolom komponen kondisi v4

    # ---------- lembar ----------
    def section(self, label, caption):
        self.b.create(T("SectionTitle", label, TEXT["sm"], W_SEMI, C["n800"], x=self.x0 + 64, y=self.y))
        self.b.create(T("SectionCaption", caption, TEXT["xs"], W_REG, C["n600"], x=self.x0 + 240, y=self.y + 2))
        self.y += 32

    def advance(self, node_id, gap=40):
        self.y += size_of(self.b, node_id)[1] + gap

    # ---------- bantu ----------
    def nested(self, parent, comp, props=None):
        i = self.b.do("instance.create", {"component": comp, "parent": parent})["id"]
        if props:
            self.b.do("instance.setProperties", {"ids": [i], "properties": props})
        return i

    def text_in(self, inst, name):
        for i in self.b.find(inst, type="text", name=name):
            if self.b.do("node.get", {"id": i, "fields": ["name"]})["name"] == name:
                return i
        raise KeyError(name)

    def btn(self, parent, state, label, small=False, fill=False, opacity=None):
        i = self.nested(parent, self.BTN, {"State": state, "Label": label})
        node = {}
        if small:
            node["height"] = 40
            self.b.do("node.set", {"ids": [self.text_in(i, "Label")], "fontSize": TEXT["sm"]})
        if fill:
            node["sizingH"] = "fill"
        if opacity is not None:
            node["opacity"] = opacity
        if node:
            self.b.do("node.set", {"ids": [i], **node})
        return i

    def comp(self, spec, name=None):
        """Satu komponen tunggal di lembar (x=64, y sekarang). Mengembalikan (id, peta layer)."""
        cid, m = make_component(self.b, spec, self.x0 + 64, self.y)
        self.ids[name or spec["name"]] = cid
        return cid, m

    def vset(self, set_name, variants, text_props=None, bool_props=None, direction="vertical", gap=24, wrap_w=None):
        """variants: [(nama_varian_lengkap, spec)]. text_props: {prop: (default, layer | [layer,...])}; bool_props sama.
        Toleran: layer yang tidak ada di sebuah varian dilewati."""
        b = self.b
        ids, maps, cx = [], [], self.x0 + 64
        for name, spec in variants:
            s = dict(spec, name=name, x=cx, y=self.y)
            res = b.create(s)
            ids.append(res["id"]); maps.append(idmap(s, res)); cx += 400
        set_id = b.do("component.combineVariants", {"ids": ids})["id"]
        b.do("object.rename", {"ids": [set_id], "name": set_name})
        b.do("node.set", {"ids": [set_id], "fill": "none", "stroke": "none", "layout": direction, "gap": gap, "padding": SP["6"],
                          "cornerRadius": 0, "sizingH": "hug", "sizingV": "hug", "crossAlign": "min"})
        if wrap_w:      # tata letak kisi: varian mengalir ke kanan lalu turun (lembar tidak terlalu tinggi)
            b.do("node.set", {"ids": [set_id], "layout": "horizontal", "wrap": True, "crossGap": gap, "sizingH": "fixed", "width": wrap_w})
        for kind, props in (("text", text_props or {}), ("boolean", bool_props or {})):
            for pname, (default, layers) in props.items():
                layers = [layers] if isinstance(layers, str) else layers
                b.do("component.addProperty", {"id": set_id, "name": pname, "type": kind, "default": default})
                bound = 0
                for m in maps:
                    for ly in layers:
                        if ly in m and len(m[ly]) == 1:
                            b.do("component.bindProperty", {"layer": m[ly][0], "property": pname, "field": "characters" if kind == "text" else "visible"})
                            bound += 1
                assert bound, f"properti {pname}: tidak ada layer {layers} di varian mana pun"
                if kind == "boolean":   # default menentukan keterlihatan layer terikat di komponen utama
                    for m in maps:
                        for ly in layers:
                            if ly in m and len(m[ly]) == 1:
                                b.do("node.set", {"ids": [m[ly][0]], "visible": bool(default)})
        self.ids[set_name] = set_id
        return set_id, ids, maps

    def add_text_props(self, cid, m, props):
        for pname, (default, layer) in props.items():
            self.b.do("component.addProperty", {"id": cid, "name": pname, "type": "text", "layer": one(m, layer), "default": default})


def blk(name, w, h, sh="fixed", sv="fixed"):
    """Blok skeleton: neutral.100 tanpa teks."""
    return F(name, fill=C["n100"], radius=R["md"], w=w, h=h, sh=sh, sv=sv)


def rich(env, inst_text_id, spans):
    """Gaya sebagian karakter teks. spans: [(mulai, akhir, {prop})]"""
    for a, z, props in spans:
        env.b.do("node.set", {"ids": [inst_text_id], **props, "start": a, "end": z})


# =====================================================================================================
def build_small(env):
    """EvidenceEmpty, EvidencePlaceholder dibangun di gen_returjaga (dipakai EvidencePair); di sini sisanya. Dipanggil setelah EvidencePair."""
    b = env.b

    # ================= StateBlock =================
    env.section("StateBlock", "State · Kosong · Gagal · KoneksiPutus · TidakDitemukan · BelumTersedia (501: netral, \"Bagian ini belum tersedia.\", tanpa \"Coba lagi\") · v5: di halaman, blok selalu di tengah area main (mendatar dan tegak), teks dan tombol di tengah · kartu neutral.0 · lebar 560 · ikon bulat 48 · judul 24/600 · satu tombol utama biru (+ kedua opsional) · baris kode mono 12 opsional")
    def state_block(ic, tint, col):
        return F("StateBlock", [
            F("Ikon", [icon(ic, col, size=24)], layout="horizontal", main="center", cross="center", fill=tint, radius=R["pill"], w=48, h=48, sh="fixed", sv="fixed"),
            T("Judul", "Belum ada retur", TEXT["xl"], W_SEMI, C["n900"], wrap=True, align="center"),
            T("Teks", "Retur baru akan muncul di sini begitu pembeli mengajukannya.", TEXT["md"], W_REG, C["n800"], wrap=True, align="center", maxWidth=490),
            F("Aksi", layout="horizontal", gap=SP["2"], crossGap=SP["2"], main="center", cross="center", wrap=True, pad=[SP["4"], 0, 0, 0], w=400, h=64, sh="fill", sv="hug"),
            F("KodeWrap", [T("Kode", "Kode: server_error (500)", TEXT["xs"], W_REG, C["n600"], mono=True, align="center")], layout="vertical", cross="center",
              pad=[SP["2"], 0, 0, 0], w=400, h=24, sh="fill", sv="hug")],
            layout="vertical", gap=SP["2"], cross="center", pad=[SP["12"], SP["6"], SP["12"], SP["6"]], fill=C["n0"], stroke=C["n200"], radius=R["md"],
            w=560, h=300, sh="fixed", sv="hug", kind="component")
    sb_set, _, sb_maps = env.vset("StateBlock", [
        ("State=Kosong", state_block("inbox", C["n100"], C["n800"])),
        ("State=Gagal", state_block("server", C["tint_red"], C["tol_red"])),
        ("State=KoneksiPutus", state_block("wifi-off", C["tint_red"], C["tol_red"])),
        ("State=TidakDitemukan", state_block("search", C["n100"], C["n800"])),
        ("State=BelumTersedia", state_block("info", C["n100"], C["n800"]))],
        text_props={"Judul": ("Belum ada retur", "Judul"), "Teks": ("Retur baru akan muncul di sini begitu pembeli mengajukannya.", "Teks"), "Kode": ("Kode: server_error (500)", "Kode")},
        bool_props={"TampilKode": (False, "KodeWrap")})
    for m in sb_maps:
        k = env.nested(one(m, "Aksi"), env.BTN, {"State": "Primary", "Label": "Coba lagi"})
        k2 = env.nested(one(m, "Aksi"), env.BTN, {"State": "Neutral", "Label": "Riwayat keputusan"})
        b.do("node.set", {"ids": [k2], "visible": False})
    env.advance(sb_set)

    # ================= Callout =================
    env.section("Callout", "Tone · Kuning (keyakinan rendah) · Kuning timer (kode kedaluwarsa) · Merah (gagal, ditolak) · Biru (sesi berakhir) · Hijau (semua retur sudah dijawab) · Biru kirim (tawaran terkirim) · ikon 20 + teks 14 · judul tebal di awal kalimat")
    def callout(icon_name, col, tint, text):
        return F("Callout", [icon(icon_name, col), T("Teks", text, TEXT["sm"], W_REG, C["n900"], wrap=True)],
                 layout="horizontal", gap=SP["3"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], cross="min", fill=tint, radius=R["md"], w=560, h=48, sh="fixed", sv="hug", kind="component")
    co = [("Tone=Kuning", "triangle-alert", C["tol_yellow"], C["tint_yellow"], "Keyakinan rendah. Buktinya belum cukup untuk memberi saran yang tegas. Lihat sendiri potongan videonya sebelum memutuskan."),
          ("Tone=Kuning timer", "timer", C["tol_yellow"], C["tint_yellow"], "Kodenya kedaluwarsa. Kode hanya berlaku 15 menit supaya tidak bisa dipakai orang lain. Buat kode baru untuk mencoba lagi."),
          ("Tone=Merah", "circle-alert", C["tol_red"], C["tint_red"], "Masuk dibatalkan. Halaman Google ditutup sebelum selesai. Coba lagi, atau pakai toko contoh."),
          ("Tone=Biru", "info", C["tol_blue"], C["tint_blue"], "Sesi berakhir. Masuk lagi untuk melanjutkan."),
          ("Tone=Hijau", "check", C["tol_green"], C["tint_green"], "Semua retur sudah kamu jawab. Retur baru akan muncul di sini dan dikirim ke Telegram-mu."),
          ("Tone=Biru kirim", "send", C["tol_blue"], C["tint_blue"], "Tawaran Rp19.200 sudah dikirim. Pembeli bisa menerima, menolak, atau meminta nominal lain. Kamu dapat notifikasi begitu ada balasan.")]
    co_set, _, co_maps = env.vset("Callout", [(n, callout(i, c, t, x)) for n, i, c, t, x in co], text_props={"Teks": ("Keyakinan rendah. Buktinya belum cukup untuk memberi saran yang tegas.", "Teks")})
    for m, (*_a, x) in zip(co_maps, co):
        bold(b, one(m, "Teks"), 0, x.index(". ") + 1)
    env.advance(co_set)

    # ================= Toast =================
    env.section("Toast", "Tone · Berhasil · Gagal · Info × Layout · Desktop (380) · HP (358, selebar layar) · neutral.900 (pengecualian, lihat DESIGN.md) · teks neutral.0 14 px · ikon berwarna sesuai arti · tanpa bayangan")
    def toast(ic, col, text, w):
        return F("Toast", [icon(ic, col), T("Teks", text, TEXT["sm"], W_REG, C["n0"], wrap=True)], layout="horizontal", gap=SP["3"], cross="center",
                 pad=[SP["3"], SP["4"], SP["3"], SP["4"]], fill=C["n900"], radius=R["md"], w=w, h=44, sh="fixed", sv="hug", kind="component")
    tv = []
    for lay, w in (("Desktop", 380), ("HP", 358)):
        tv += [(f"Tone=Berhasil, Layout={lay}", toast("check", C["green"], "Pemeriksaan selesai. Saran sudah siap.", w)),
               (f"Tone=Gagal, Layout={lay}", toast("circle-alert", C["red"], "Pembaruan langsung terputus. Muat ulang halaman untuk melihat hasilnya.", w)),
               (f"Tone=Info, Layout={lay}", toast("info", C["blue"], "Dibatalkan. Tidak ada yang dikirim ke marketplace.", w))]
    toast_set, _, _ = env.vset("Toast", tv, text_props={"Teks": ("Pemeriksaan selesai. Saran sudah siap.", "Teks")}, gap=16)
    env.advance(toast_set)

    # ================= Modal =================
    env.section("Modal", "Tone · Biasa (Keluar, Sesi berakhir) · Bahaya (Putus koneksi: judul dan tombol merah) · lebar 440 · radius 8 · garis 1 px (belum ada aturan bayangan) · scrim neutral.900 45% dipasang di layar")
    def modal(tone):
        danger = tone == "Bahaya"
        return F("Modal", [
            T("Judul", "Putus koneksi Rumah Rapi?" if danger else "Keluar dari ReturJaga?", TEXT["lg"], W_SEMI, C["tol_red"] if danger else C["n900"], wrap=True),
            T("Isi", "ReturJaga berhenti membaca retur baru dan tidak bisa mengirim jawaban apa pun. Retur yang sedang diproses tetap berjalan di marketplace, tapi batas waktunya tidak lagi dipantau."
              if danger else "Retur yang sedang diproses tetap berjalan di marketplace. Notifikasi Telegram tetap dikirim selama tokomu terhubung.", TEXT["sm"], W_REG, C["n800"], wrap=True),
            F("Aksi", layout="horizontal", gap=SP["2"], main="max", cross="center", pad=[SP["4"], 0, 0, 0], w=392, h=64, sh="fill", sv="hug")],
            layout="vertical", gap=SP["2"], pad=SP["6"], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=440, h=220, sh="fixed", sv="hug", kind="component")
    modal_set, _, mm = env.vset("Modal", [("Tone=Biasa", modal("Biasa")), ("Tone=Bahaya", modal("Bahaya"))],
        text_props={"Judul": ("Keluar dari ReturJaga?", "Judul"), "Isi": ("Retur yang sedang diproses tetap berjalan di marketplace.", "Isi")}, gap=24)
    for tone, m in zip(("Biasa", "Bahaya"), mm):
        env.btn(one(m, "Aksi"), "Neutral", "Batal")
        env.btn(one(m, "Aksi"), "Danger" if tone == "Bahaya" else "Primary", "Putus koneksi" if tone == "Bahaya" else "Keluar")
    env.advance(modal_set)

    # ================= NetBanner =================
    env.section("NetBanner", "1 komponen · bilah neutral.900 menempel di atas header (pengecualian, lihat DESIGN.md) · teks neutral.0 14 px + tombol kecil garis neutral.600")
    nb_spec = F("NetBanner", [
        T("Teks", "Koneksi terputus. Perubahan belum bisa dikirim ke marketplace.", TEXT["sm"], W_REG, C["n0"]),
        F("CobaLagi", [T("CobaLagiTeks", "Coba lagi", TEXT["sm"], W_SEMI, C["n0"])], layout="horizontal", main="center", cross="center", pad=[0, SP["4"], 0, SP["4"]],
          stroke=C["n600"], radius=R["pill"], w=96, h=32, sh="hug", sv="fixed")],
        layout="horizontal", gap=SP["4"], main="center", cross="center", wrap=True, crossGap=SP["2"], pad=[SP["2"], SP["4"], SP["2"], SP["4"]], fill=C["n900"],
        w=1440, h=48, sh="fixed", sv="hug", kind="component")
    nb_id, nbm = env.comp(nb_spec)
    env.add_text_props(nb_id, nbm, {"Teks": ("Koneksi terputus. Perubahan belum bisa dikirim ke marketplace.", "Teks")})
    env.advance(nb_id)

    # ================= Skeleton =================
    env.section("Skeleton", "Layout · Antrean (judul, hero, baris) · Kasus (meja bukti, putusan) · blok neutral.100 tanpa teks")
    sk_antrean = F("Skeleton", [
        blk("Judul", 280, 36), blk("Baris", 480, 16), F("Jarak", w=10, h=8, sh="fixed", sv="fixed"),
        blk("GrupA", 180, 24), blk("Hero", 1200, 182, sh="fill"), F("Jarak2", w=10, h=8, sh="fixed", sv="fixed"),
        blk("GrupB", 180, 24), blk("Daftar", 1200, 240, sh="fill")],
        layout="vertical", gap=SP["3"], w=1200, h=700, sh="fixed", sv="hug", kind="component")
    sk_kasus = F("Skeleton", [
        blk("Kembali", 120, 16), blk("Judul", 720, 36), blk("Baris", 900, 16), F("Jarak", w=10, h=8, sh="fixed", sv="fixed"),
        F("Grid", [blk("Meja", 758, 420), F("Kanan", [blk("Putusan", 522, 200, sh="fill"), blk("Daftar", 522, 240, sh="fill")], layout="vertical", gap=SP["8"], w=522, h=472, sh="fill", sv="hug")],
          layout="horizontal", gap=SP["8"], cross="min", w=1312, h=472, sh="fill", sv="hug")],
        layout="vertical", gap=SP["3"], w=1312, h=620, sh="fixed", sv="hug", kind="component")
    sk_set, _, _ = env.vset("Skeleton", [("Layout=Antrean", sk_antrean), ("Layout=Kasus", sk_kasus)], gap=24)
    env.advance(sk_set)

    # ================= DoneBar =================
    env.section("DoneBar", "State · Berhasil (hijau tint, \"Lihat riwayat\" + \"Kembali ke antrean\") · MenungguPembeli (biru tint) · menempel di bawah layar kasus")
    def donebar(kind):
        ok = kind == "Berhasil"
        kids = [F("Teks", [T("Judul", "Berhasil." if ok else "Menunggu balasan pembeli.", TEXT["md"], W_SEMI, C["tol_green"] if ok else C["tol_blue"]),
                           T("Pesan", "Banding terkirim bersama buktinya." if ok else "Tawaran Rp19.200 sudah dikirim pada 12 Des, 13.43.", TEXT["md"], W_REG, C["n900"])],
                  layout="horizontal", gap=SP["1"], wrap=True, crossGap=0, cross="center", w=700, h=24, sh="fill", sv="hug")]
        if ok:
            kids.append(F("Aksi", layout="horizontal", gap=SP["2"], cross="center", sh="hug", sv="hug"))
        return F("DoneBar", kids, layout="horizontal", gap=SP["3"], main="spaceBetween", cross="center", pad=[SP["3"], SP["6"], SP["3"], SP["6"]],
                 fill=C["tint_green"] if ok else C["tint_blue"], radius=R["md"], w=1376, h=72, sh="fixed", sv="hug", kind="component")
    db_set, _, dbm = env.vset("DoneBar", [("State=Berhasil", donebar("Berhasil")), ("State=MenungguPembeli", donebar("MenungguPembeli"))],
        text_props={"Judul": ("Berhasil.", "Judul"), "Pesan": ("Banding terkirim bersama buktinya.", "Pesan")}, gap=16)
    env.btn(one(dbm[0], "Aksi"), "Neutral", "Lihat riwayat")
    env.btn(one(dbm[0], "Aksi"), "Neutral", "Kembali ke antrean")
    env.advance(db_set)

    # ================= ResultPanel =================
    env.section("ResultPanel", "Tone · Netral (retur diterima, refund sebagian disetujui) · Dikabulkan (hijau tint) · Ditolak (merah tint) · \"Hasil\", judul 24/600, kalimat, tombol \"Lihat riwayat keputusan\"")
    def result(tone):
        tint, tcol = {"Netral": (None, C["n900"]), "Dikabulkan": (C["tint_green"], C["tol_green"]), "Ditolak": (C["tint_red"], C["tol_red"])}[tone]
        kw = dict(fill=tint) if tint else dict(fill=C["n0"], stroke=C["n200"])
        return F("ResultPanel", [
            T("Label", "Hasil", TEXT["sm"], W_REG, C["n600"]),
            T("Judul", {"Netral": "Retur diterima", "Dikabulkan": "Banding dikabulkan", "Ditolak": "Banding ditolak"}[tone], TEXT["xl"], W_SEMI, tcol, wrap=True),
            T("Isi", "Rp45.000 dikembalikan penuh ke pembeli pada 10 Des, 13.24.", TEXT["sm"], W_REG, C["n800"], wrap=True),
            F("Aksi", layout="horizontal", gap=SP["2"], pad=[SP["4"], 0, 0, 0], w=300, h=64, sh="fill", sv="hug")],
            layout="vertical", gap=SP["2"], pad=SP["6"], radius=R["md"], w=522, h=200, sh="fixed", sv="hug", kind="component", **kw)
    rp_set, _, rpm = env.vset("ResultPanel", [(f"Tone={t}", result(t)) for t in ("Netral", "Dikabulkan", "Ditolak")],
        text_props={"Judul": ("Retur diterima", "Judul"), "Isi": ("Rp45.000 dikembalikan penuh ke pembeli pada 10 Des, 13.24.", "Isi")}, gap=16)
    for m in rpm:
        env.btn(one(m, "Aksi"), "Neutral", "Lihat riwayat keputusan")
    env.advance(rp_set)

    # ================= CheckFailedPanel =================
    env.section("CheckFailedPanel", "1 komponen · merah tint · \"Pemeriksaan berhenti\" · \"Gagal di langkah 5: Bandingkan bukti\" · penjelasan + dampaknya · \"Periksa ulang\" (biru) + \"Unggah ulang video packing\" · langkah yang gagal di daftar proses merah (TimelineRow, varian gagal)")
    cf_spec = F("CheckFailedPanel", [
        T("Label", "Pemeriksaan berhenti", TEXT["sm"], W_REG, C["n600"]),
        T("Judul", "Gagal di langkah 5: Bandingkan bukti", TEXT["xl"], W_SEMI, C["tol_red"], wrap=True),
        T("Isi", "Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong. Belum ada saran, dan tidak ada yang dikirim ke marketplace.", TEXT["sm"], W_REG, C["n800"], wrap=True),
        F("Aksi", layout="horizontal", gap=SP["2"], wrap=True, crossGap=SP["2"], pad=[SP["2"], 0, 0, 0], w=400, h=56, sh="fill", sv="hug")],
        layout="vertical", gap=SP["2"], pad=SP["6"], fill=C["tint_red"], radius=R["md"], w=522, h=240, sh="fixed", sv="hug", kind="component")
    cf_id, cfm = env.comp(cf_spec)
    env.add_text_props(cf_id, cfm, {"Judul": ("Gagal di langkah 5: Bandingkan bukti", "Judul"),
                                    "Isi": ("Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong. Belum ada saran, dan tidak ada yang dikirim ke marketplace.", "Isi")})
    env.btn(one(cfm, "Aksi"), "Primary", "Periksa ulang")
    env.btn(one(cfm, "Aksi"), "Neutral", "Unggah ulang video packing")
    env.advance(cf_id)


# =====================================================================================================
def build_lists(env):
    """HistoryRow/HistoryTable, FilterChip, CaseHistory."""
    b = env.b
    BADGE = env.BADGE

    # ================= HistoryRow + HistoryTable =================
    env.section("HistoryRow", "Layout · Desktop (baris tabel 1200) · HP (kartu, label di kiri 104 px) · Waktu · Kasus (ID mono + barang) · Aksi (satu kalimat seller, tanpa nama method) · Nominal · Disetujui oleh · Hasil (StatusBadge) · Kode isi (mono) · Lihat proses (tautan biru, membuka tahap Kirim ke marketplace)")
    cw = dict(waktu=112, kasus=150, nominal=88, oleh=120, hasil=104, kode=80, proses=96)
    def hrow(layout):
        if layout == "Desktop":
            cols = [T("Waktu", "10 Des, 13.25", TEXT["sm"], W_REG, C["n900"], w=cw["waktu"]),
                    F("ColKasus", [T("Id", "R-08", TEXT["sm"], W_SEMI, C["tol_blue"], mono=True), T("Barang", "Kaus kaki katun isi 3", TEXT["sm"], W_REG, C["n600"], wrap=True)],
                      layout="vertical", w=cw["kasus"], h=44, sh="fixed", sv="hug"),
                    F("ColAksi", [T("Aksi", "Terima retur, dana Rp45.000 kembali ke pembeli", TEXT["sm"], W_REG, C["n900"], wrap=True)],
                      layout="vertical", w=300, h=44, sh="fill", sv="hug"),
                    T("Nominal", "Rp45.000", TEXT["sm"], W_REG, C["n900"], tnum=True, w=cw["nominal"], align="right"),
                    T("Oleh", "Dewi Wulandari", TEXT["sm"], W_REG, C["n900"], w=cw["oleh"]),
                    F("SlotBadge", layout="vertical", w=cw["hasil"], h=24, sh="fixed", sv="hug"),
                    T("Kode", "b71e04d2", TEXT["sm"], W_REG, C["n600"], mono=True, w=cw["kode"]),
                    T("Lihat", "Lihat proses", TEXT["sm"], W_SEMI, C["tol_blue"], w=cw["proses"])]
            return F("HistoryRow", cols, layout="horizontal", gap=SP["4"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], cross="min", w=1200, h=68, sh="fixed", sv="hug",
                     kind="component", **side(top=1))
        def line(label, node, name):
            return F(name, [T(name + "Label", label, TEXT["xs"], W_SEMI, C["n600"], w=104), node], layout="horizontal", gap=SP["2"], cross="min", w=326, h=20, sh="fill", sv="hug")
        rows = [line("Waktu", T("Waktu", "10 Des, 13.25", TEXT["sm"], W_REG, C["n900"]), "BarisWaktu"),
                line("Kasus", F("ColKasus", [T("Id", "R-08", TEXT["sm"], W_SEMI, C["tol_blue"], mono=True), T("Barang", "Kaus kaki katun isi 3", TEXT["sm"], W_REG, C["n600"], wrap=True)],
                                layout="vertical", w=200, h=44, sh="fill", sv="hug"), "BarisKasus"),
                line("Aksi", F("ColAksi", [T("Aksi", "Terima retur, dana Rp45.000 kembali ke pembeli", TEXT["sm"], W_REG, C["n900"], wrap=True)],
                               layout="vertical", w=200, h=44, sh="fill", sv="hug"), "BarisAksi"),
                line("Nominal", T("Nominal", "Rp45.000", TEXT["sm"], W_REG, C["n900"], tnum=True), "BarisNominal"),
                line("Disetujui oleh", T("Oleh", "Dewi Wulandari", TEXT["sm"], W_REG, C["n900"]), "BarisOleh"),
                line("Hasil", F("SlotBadge", layout="vertical", w=120, h=24, sh="hug", sv="hug"), "BarisHasil"),
                line("Kode isi", T("Kode", "b71e04d2", TEXT["sm"], W_REG, C["n600"], mono=True), "BarisKode"),
                line("Proses", T("Lihat", "Lihat proses", TEXT["sm"], W_SEMI, C["tol_blue"]), "BarisProses")]
        return F("HistoryRow", rows, layout="vertical", gap=SP["1"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], fill=C["n0"], stroke=C["n200"], radius=R["md"],
                 w=358, h=240, sh="fixed", sv="hug", kind="component")
    hr_set, _, hrm = env.vset("HistoryRow", [("Layout=Desktop", hrow("Desktop")), ("Layout=HP", hrow("HP"))],
        text_props={"Waktu": ("10 Des, 13.25", "Waktu"), "Id": ("R-08", "Id"), "Barang": ("Kaus kaki katun isi 3", "Barang"), "Aksi": ("Terima retur", "Aksi"),
                    "Lihat": ("Lihat proses", "Lihat"), "Nominal": ("Rp45.000", "Nominal"), "Oleh": ("Dewi Wulandari", "Oleh"), "Kode": ("b71e04d2", "Kode")}, gap=16)
    for m in hrm:
        env.nested(one(m, "SlotBadge"), BADGE, {"Status": "Approved", "Label": "Terkirim"})
    env.advance(hr_set)

    env.section("HistoryTable", "Layout · Desktop (tabel 1200: Waktu, Kasus, Aksi, Nominal, Disetujui oleh, Hasil, Kode isi) · HP (kartu bertumpuk) · isi = 4 baris contoh (HistoryRow)")
    DATA = [("10 Des, 13.25", "R-08", "Kaus kaki katun isi 3", "Terima retur, dana Rp45.000 kembali ke pembeli", "Rp45.000", "Approved", "Terkirim", "b71e04d2"),
            ("10 Des, 12.25", "R-08", "Kaus kaki katun isi 3", "Terima retur, dana Rp45.000 kembali ke pembeli", "Rp45.000", "Neutral", "Kedaluwarsa", "0c55a9e1"),
            ("9 Des, 12.45", "R-05", "Rak bumbu 2 susun", "Ajukan banding, lengkap dengan buktinya", "—", "Approved", "Terkirim", "5d2f8a10"),
            ("9 Des, 12.30", "R-05", "Rak bumbu 2 susun", "Ajukan banding, lengkap dengan buktinya", "—", "Failed", "Gagal", "9a4c3b77")]
    head = F("Kepala", [T("KolWaktu", "Waktu", TEXT["xs"], W_SEMI, C["n600"], w=cw["waktu"]), T("KolKasus", "Kasus", TEXT["xs"], W_SEMI, C["n600"], w=cw["kasus"]),
                        T("KolAksi", "Aksi", TEXT["xs"], W_SEMI, C["n600"], wrap=True),
                        T("KolNominal", "Nominal", TEXT["xs"], W_SEMI, C["n600"], w=cw["nominal"], align="right"), T("KolOleh", "Disetujui oleh", TEXT["xs"], W_SEMI, C["n600"], w=cw["oleh"]),
                        T("KolHasil", "Hasil", TEXT["xs"], W_SEMI, C["n600"], w=cw["hasil"]), T("KolKode", "Kode isi", TEXT["xs"], W_SEMI, C["n600"], w=cw["kode"]),
                        T("KolProses", "Proses", TEXT["xs"], W_SEMI, C["n600"], w=cw["proses"])],
             layout="horizontal", gap=SP["4"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], w=1200, h=40, sh="fill", sv="hug")
    ht_desktop = F("HistoryTable", [head, F("Baris", layout="vertical", w=1200, h=280, sh="fill", sv="hug")], layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True,
                   w=1200, h=320, sh="fixed", sv="hug", kind="component")
    ht_hp = F("HistoryTable", [F("Baris", layout="vertical", gap=SP["2"], w=358, h=280, sh="fill", sv="hug")], layout="vertical", w=358, h=280, sh="fixed", sv="hug", kind="component")
    ht_set, _, htm = env.vset("HistoryTable", [("Layout=Desktop", ht_desktop), ("Layout=HP", ht_hp)], gap=24)
    for lay, m in zip(("Desktop", "HP"), htm):
        for k, (w_, id_, brg, aksi, nom, bst, blab, kode) in enumerate(DATA):
            r = env.nested(one(m, "Baris"), hr_set, {"Layout": lay, "Waktu": w_, "Id": id_, "Barang": brg, "Aksi": aksi, "Nominal": nom, "Kode": kode})
            b.do("node.set", {"ids": [r], "sizingH": "fill", **({"strokeTopWeight": 0} if (k == 0 and lay == "Desktop") else {})})
            bd = [i for i in b.find(r, type="INSTANCE")]
            b.do("instance.setProperties", {"ids": bd, "properties": {"Status": bst, "Label": blab}})
    env.advance(ht_set)

    # ================= FilterChip =================
    env.section("FilterChip", "State · Biasa · Aktif (neutral.900, pengecualian) · tinggi 36 · pill · label + jumlah")
    def chip(active):
        return F("FilterChip", [T("Label", "Semua", TEXT["sm"], W_SEMI, C["n0"] if active else C["n800"]), T("Jumlah", "4", TEXT["sm"], W_REG, C["n200"] if active else C["n600"])],
                 layout="horizontal", gap=SP["1"], main="center", cross="center", pad=[0, SP["4"], 0, SP["4"]], fill=C["n900"] if active else C["n0"],
                 stroke=C["n900"] if active else C["n200"], radius=R["pill"], w=96, h=36, sh="hug", sv="fixed", kind="component")
    ch_set, _, _ = env.vset("FilterChip", [("State=Biasa", chip(False)), ("State=Aktif", chip(True))], text_props={"Label": ("Semua", "Label"), "Jumlah": ("4", "Jumlah")}, direction="horizontal", gap=16)
    env.advance(ch_set)

    # ================= CaseHistory =================
    env.section("CaseHistory", "CaseHistoryRow (Waktu 120 px + kalimat; v5: tanpa nama tool) · CaseHistory = kartu neutral.0 dengan slot \"Baris\" · \"Riwayat kasus\" di bawah \"Yang ditemukan\" · KOMPONEN TAMBAHAN: tidak ada di daftar prompt v4, tapi prototipe memuatnya")
    row_spec = F("CaseHistoryRow", [
        T("Waktu", "12 Des, 13.43", TEXT["sm"], W_REG, C["n600"], w=120),
        F("Isi", [T("Teks", "Kamu menawarkan refund Rp19.200.", TEXT["sm"], W_REG, C["n900"], wrap=True)],
          layout="vertical", gap=0, w=300, h=22, sh="fill", sv="hug")],
        layout="horizontal", gap=SP["3"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], cross="min", w=522, h=46, sh="fixed", sv="hug", kind="component", **side(top=1))
    row_id, rowm = env.comp(row_spec)
    env.add_text_props(row_id, rowm, {"Waktu": ("12 Des, 13.43", "Waktu"), "Teks": ("Kamu menawarkan refund Rp19.200.", "Teks")})
    cont = F("CaseHistory", [F("Baris", layout="vertical", w=522, h=46, sh="fill", sv="hug")], layout="vertical", fill=C["n0"], stroke=C["n200"], radius=R["md"], clip=True,
             w=522, h=46, sh="fixed", sv="hug", kind="component")
    cont_id, contm = make_component(b, cont, env.x0 + 64 + 600, env.y)
    env.ids["CaseHistory"] = cont_id
    b.do("component.makeSlot", {"id": one(contm, "Baris"), "name": "Baris"})
    # contoh di lembar: satu instance dengan dua baris
    ex = b.do("instance.create", {"component": cont_id, "x": env.x0 + 64 + 600, "y": env.y + 80})["id"]
    for t_, tx in (("12 Des, 13.43", "Kamu menawarkan refund Rp19.200."), ("12 Des, 09.43", "Pembeli mengajukan retur.")):
        r = b.do("instance.slotInsert", {"id": ex, "slot": "Baris", "component": row_id})["id"]
        b.do("instance.setProperties", {"ids": [r], "properties": {"Waktu": t_, "Teks": tx}})
    env.advance(row_id, gap=160)


# =====================================================================================================
def build_upload_tg(env):
    """UploadField, OrderField, UploadProgress, UploadResult, TelegramCode, TelegramPreview."""
    b = env.b

    # ================= UploadField =================
    env.section("UploadField", "State · Kosong (garis putus-putus) · FileDipilih (garis biru solid, nama berkas) · Salah (merah tint + pesan) · SeretFile (biru tint) · label \"Video packing\" di atas · lebar 480")
    def zone(state):
        stroke, fill, dash = {"Kosong": (C["n400"], C["n0"], True), "FileDipilih": (C["blue"], C["n0"], False), "Salah": (C["red"], C["tint_red"], True), "SeretFile": (C["blue"], C["tint_blue"], True)}[state]
        z = F("Zona", [icon("video", C["n600"], size=24), T("Judul", "packing-contoh.mp4" if state == "FileDipilih" else "Pilih atau rekam video", TEXT["md"], W_SEMI, C["n900"], align="center", wrap=True),
                       T("Ket", "MP4 atau MOV, maksimal 100 MB", TEXT["sm"], W_REG, C["n600"], align="center", wrap=True)],
              layout="vertical", gap=SP["2"], main="center", cross="center", pad=[SP["6"], SP["4"], SP["6"], SP["4"]], fill=fill, stroke=stroke, radius=R["md"],
              w=480, h=134, sh="fill", sv="hug", **({"dashes": [4, 4]} if dash else {}))
        kids = [T("Label", "Video packing", TEXT["xs"], W_SEMI, C["n800"]), z]
        if state == "Salah":
            kids.append(T("Pesan", "Pilih video packing dulu.", TEXT["xs"], W_SEMI, C["tol_red"], wrap=True))
        return F("UploadField", kids, layout="vertical", gap=SP["2"], w=480, h=170, sh="fixed", sv="hug", kind="component")
    uf_set, _, _ = env.vset("UploadField", [(f"State={s}", zone(s)) for s in ("Kosong", "FileDipilih", "Salah", "SeretFile")],
        text_props={"Judul": ("Pilih atau rekam video", "Judul"), "Pesan": ("Pilih video packing dulu.", "Pesan")}, gap=24)
    env.advance(uf_set)

    # ================= OrderField =================
    env.section("OrderField", "State · Kosong (contoh nomor, abu) · Terisi · Salah (garis merah + pesan merah di bawah) · label \"Nomor pesanan\" · nomor pesanan mono 14 px")
    def order(state):
        txt = {"Kosong": "contoh: 261211KQ8M3T2B", "Terisi": "261211KQ8M3T2B", "Salah": "26121KQ8"}[state]
        inp = F("Input", [T("Isi", txt, TEXT["sm"], W_REG, C["n400"] if state == "Kosong" else C["n900"], mono=True)], layout="horizontal", cross="center", pad=[0, SP["3"], 0, SP["3"]],
                fill=C["n0"], stroke=C["red"] if state == "Salah" else C["n200"], radius=R["md"], w=480, h=48, sh="fill", sv="fixed")
        kids = [T("Label", "Nomor pesanan", TEXT["xs"], W_SEMI, C["n800"]), inp]
        if state == "Salah":
            kids.append(T("Pesan", "Nomor pesanan berisi 10–20 huruf besar dan angka, tanpa spasi.", TEXT["xs"], W_SEMI, C["tol_red"], wrap=True))
        return F("OrderField", kids, layout="vertical", gap=SP["2"], w=480, h=90, sh="fixed", sv="hug", kind="component")
    of_set, _, _ = env.vset("OrderField", [(f"State={s}", order(s)) for s in ("Kosong", "Terisi", "Salah")],
        text_props={"Isi": ("261211KQ8M3T2B", "Isi"), "Pesan": ("Nomor pesanan berisi 10–20 huruf besar dan angka, tanpa spasi.", "Pesan")}, gap=24)
    env.advance(of_set)

    # ================= UploadProgress =================
    env.section("UploadProgress", "1 komponen · bilah biru 8 px + \"36% terunggah\" · tombol \"Mengunggah…\" biru redup (opacity 75%) · lebar 480")
    up_spec = F("UploadProgress", [
        F("Baris", [F("Bar", [F("Isi", w=132, h=8, sh="fixed", sv="fixed", fill=C["blue"], radius=R["pill"])], layout="horizontal", fill=C["n100"], radius=R["pill"], w=300, h=8, sh="fill", sv="fixed", clip=True),
                    T("Persen", "36% terunggah", TEXT["sm"], W_REG, C["n800"])], layout="horizontal", gap=SP["3"], cross="center", w=480, h=24, sh="fill", sv="hug"),
        F("SlotTombol", layout="vertical", w=480, h=48, sh="fill", sv="hug")],
        layout="vertical", gap=SP["4"], w=480, h=88, sh="fixed", sv="hug", kind="component")
    up_id, upm = env.comp(up_spec)
    env.add_text_props(up_id, upm, {"Persen": ("36% terunggah", "Persen")})
    env.btn(one(upm, "SlotTombol"), "Primary", "Mengunggah…", fill=True, opacity=0.75)
    env.advance(up_id)

    # ================= UploadResult =================
    env.section("UploadResult", "Tone · Tersambung (hijau tint) · BelumDitemukan (biru tint) · BelumTersimpan (merah tint) · ikon + teks 14 · judul tebal, nomor pesanan mono (gaya dipasang per layar)")
    def res(ic, col, tint, text):
        return F("UploadResult", [icon(ic, col), T("Teks", text, TEXT["sm"], W_REG, C["n900"], wrap=True)], layout="horizontal", gap=SP["3"], pad=[SP["3"], SP["4"], SP["3"], SP["4"]], cross="min",
                 fill=tint, radius=R["md"], w=480, h=48, sh="fixed", sv="hug", kind="component")
    ur = [("Tone=Tersambung", "check", C["tol_green"], C["tint_green"], "Tersimpan. Video tersambung ke pesanan 261211KQ8M3T2B. Kalau nanti ada retur, video ini langsung dipakai sebagai bukti."),
          ("Tone=BelumDitemukan", "info", C["tol_blue"], C["tint_blue"], "Tersimpan, tapi pesanannya belum ditemukan. Nomor 999999ABCDEFGH belum ada di data tokomu. Video akan disambungkan otomatis begitu pesanannya muncul. Kalau nomornya salah ketik, unggah ulang dengan nomor yang benar."),
          ("Tone=BelumTersimpan", "circle-alert", C["tol_red"], C["tint_red"], "Video belum tersimpan. ReturJaga tidak bisa menghubungi server. Periksa internetmu, lalu coba lagi. Tidak ada yang berubah di marketplace.")]
    ur_set, _, urm = env.vset("UploadResult", [(n, res(i, c, t, x)) for n, i, c, t, x in ur], text_props={"Teks": ("Tersimpan.", "Teks")}, gap=16)
    for m, (n_, _i, _c, _t, x) in zip(urm, ur):
        end = x.index(".") + 1 if not x.startswith("Tersimpan, tapi") else len("Tersimpan, tapi pesanannya belum ditemukan.")
        bold(b, one(m, "Teks"), 0, end)
    env.advance(ur_set)

    # ================= TelegramCode =================
    env.section("TelegramCode", "State · Menunggu (dua langkah, kode mono 32 spasi lebar, \"Buka Telegram\", ikon putar + hitung mundur) · Kedaluwarsa (Callout kuning + \"Buat kode baru\") · Terhubung (centang hijau + \"Lihat antrean\") · kartu 656")
    def tg(state):
        if state == "Menunggu":
            kids = [F("Langkah", [T("Langkah1", "1. Buka bot @ReturJagaBot di Telegram.", TEXT["sm"], W_REG, C["n800"], wrap=True),
                                  T("Langkah2", "2. Kirim kode ini, atau tekan tombol di bawah supaya terkirim otomatis.", TEXT["sm"], W_REG, C["n800"], wrap=True)],
                      layout="vertical", gap=SP["1"], w=608, h=44, sh="fill", sv="hug"),
                    F("KodeWrap", [F("Kotak", [T("Kode", "K7Q2M9", TEXT["2xl"], W_REG, C["n900"], mono=True, letterSpacing="20%")], layout="horizontal", cross="center", pad=[SP["3"], SP["4"], SP["3"], SP["4"]],
                                     fill=C["n100"], radius=R["md"], sh="hug", sv="hug")], layout="vertical", pad=[SP["2"], 0, SP["2"], 0], w=608, h=80, sh="fill", sv="hug"),
                    F("SlotBuka", layout="vertical", w=200, h=48, sh="hug", sv="hug"),
                    F("Tunggu", [icon("loader-circle", C["n600"], size=16), T("TungguTeks", "Menunggu pesan dari Telegram. Kode berlaku", TEXT["sm"], W_REG, C["n600"]),
                                 T("Ttl", "14:58", TEXT["sm"], W_SEMI, C["n800"], tnum=True)], layout="horizontal", gap=SP["2"], crossGap=SP["1"], wrap=True, cross="center", pad=[SP["2"], 0, 0, 0], w=608, h=28, sh="fill", sv="hug")]
        elif state == "Kedaluwarsa":
            kids = [F("SlotCallout", layout="vertical", w=608, h=60, sh="fill", sv="hug"), F("SlotBaru", layout="vertical", w=200, h=48, sh="hug", sv="hug")]
        else:
            kids = [F("Ok", [F("Lingkaran", [icon("check", C["tol_green"])], layout="horizontal", main="center", cross="center", fill=C["tint_green"], radius=R["pill"], w=40, h=40, sh="fixed", sv="fixed"),
                             F("Teks", [T("Judul", "Telegram terhubung", TEXT["md"], W_SEMI, C["n900"]),
                                        T("Isi", "Notifikasi retur baru dan batas waktu akan dikirim ke Telegram-mu.", TEXT["sm"], W_REG, C["n600"], wrap=True)], layout="vertical", gap=0, w=300, h=44, sh="fill", sv="hug"),
                             F("SlotLihat", layout="vertical", w=200, h=48, sh="hug", sv="hug")], layout="horizontal", gap=SP["4"], cross="center", w=608, h=48, sh="fill", sv="hug")]
        return F("TelegramCode", kids, layout="vertical", gap=SP["4"], pad=SP["6"], fill=C["n0"], stroke=C["n200"], radius=R["md"], w=656, h=300, sh="fixed", sv="hug", kind="component")
    tg_set, _, tgm = env.vset("TelegramCode", [(f"State={s}", tg(s)) for s in ("Menunggu", "Kedaluwarsa", "Terhubung")],
        text_props={"Kode": ("K7Q2M9", "Kode"), "Ttl": ("14:58", "Ttl"), "Judul": ("Telegram terhubung", "Judul"), "Isi": ("Notifikasi retur baru dan batas waktu akan dikirim ke Telegram-mu.", "Isi")}, gap=24)
    env.btn(one(tgm[0], "SlotBuka"), "Primary", "Buka Telegram")
    co = env.nested(one(tgm[1], "SlotCallout"), env.ids["Callout"], {"Tone": "Kuning timer", "Teks": "Kodenya kedaluwarsa. Kode hanya berlaku 15 menit supaya tidak bisa dipakai orang lain. Buat kode baru untuk mencoba lagi."})
    b.do("node.set", {"ids": [co], "sizingH": "fill"})
    bold(b, env.text_in(co, "Teks"), 0, len("Kodenya kedaluwarsa."))
    env.btn(one(tgm[1], "SlotBaru"), "Primary", "Buat kode baru")
    env.btn(one(tgm[2], "SlotLihat"), "Primary", "Lihat antrean")
    env.advance(tg_set)

    # ================= TelegramPreview =================
    env.section("TelegramPreview", "1 komponen · label \"Contoh pesan\" + gelembung putih (neutral.0, garis neutral.200) · sudut kiri bawah 4, lainnya 8")
    MSG = "Retur baru: Lampu meja LED\nPembeli bilang kap lampunya retak. Saran: terima retur.\nSisa 1 jam 35 menit untuk menjawab."
    tp_spec = F("TelegramPreview", [
        T("Label", "Contoh pesan", TEXT["xs"], W_SEMI, C["n600"]),
        F("Gelembung", [T("Pesan", MSG, TEXT["sm"], W_REG, C["n900"], wrap=True, lineHeight="150%"),
                        T("Tautan", "Buka kasus R-03", TEXT["sm"], W_REG, C["tol_blue"], wrap=True, lineHeight="150%", textDecoration="underline")],
          layout="vertical", pad=[SP["3"], SP["4"], SP["3"], SP["4"]],
          fill=C["n0"], stroke=C["n200"], cornerRadius=[R["md"], R["md"], R["md"], R["sm"]], w=360, h=120, sh="fixed", sv="hug")],
        layout="vertical", gap=SP["2"], w=360, h=150, sh="fixed", sv="hug", kind="component")
    tp_id, tpm = env.comp(tp_spec)
    b.do("node.set", {"ids": [one(tpm, "Pesan")], "fontWeight": W_SEMI, "start": 0, "end": MSG.index("\n")})
    env.advance(tp_id)
