"""proses_data — isi contoh linimasa Proses (v5) untuk layar desain. Sintetis, konteks Indonesia; cocok dengan web/js/fixtures.js.
Bentuk: daftar putaran -> daftar tahap -> daftar langkah. Nama tool dan parameter hanya muncul di detail teknis langkah (tertutup bawaan).
Tahap: 1 Ambil data retur · 2 Periksa bukti · 3 Hitung pilihan · 4 Keputusanmu · 5 Kirim ke marketplace · 6 Tunggu hasil."""

KATA = {"Selesai": "Selesai", "Berjalan": "Berjalan", "Menunggu": "Menunggu kamu", "Gagal": "Gagal", "Dilewati": "Dilewati", "Antre": "Antre"}
TAHAP = {1: "Ambil data retur", 2: "Periksa bukti", 3: "Hitung pilihan", 4: "Keputusanmu", 5: "Kirim ke marketplace", 6: "Tunggu hasil"}

# data kasus yang dipakai: sn, order, item, harga, alasan, kode alasan, bukti pembeli, video packing (detik), temuan
CASES = {
    "R-01": dict(sn="2612110187", order="261209HC4P7R1D", item="Botol minum 1 L + tutup", harga="Rp89.000", alasan="Barang tidak lengkap", kode="MISSING_ITEM", kirim="8 Des", ajukan="12 Des, 08.44",
                 foto="Foto memperlihatkan botol tanpa tutup.", video="detik 0:12–0:16", frames="5 potongan gambar diambil.", temuan="Tidak cocok: tutup terlihat masuk kardus di detik 0:14.", yakin="high",
                 r30="Rp26.700", pilihan="terima, refund 30%, banding", saran="Ajukan banding", kerugian="Banding Rp0 kalau menang"),
    "R-03": dict(sn="2612110172", order="261208LM2X9Q4C", item="Lampu meja LED", harga="Rp149.000", alasan="Barang rusak", kode="ITEM_DAMAGED", kirim="8 Des", ajukan="12 Des, 11.44",
                 foto="Video unboxing 0:11 memperlihatkan kap lampu retak.", video="detik 0:07–0:11", frames="5 potongan gambar diambil.", temuan="Cocok: lampu utuh waktu dipacking, retak waktu dibuka.", yakin="high",
                 r30="Rp44.700", pilihan="terima, refund 30%, banding", saran="Terima retur", kerugian="Terima Rp149.000"),
    "R-04": dict(sn="2612110204", order="261209SB7T3K8W", item="Sarung bantal katun, sage", harga="Rp64.000", alasan="Warna tidak sesuai", kode="DIFFERENT_COLOR", kirim="9 Des", ajukan="12 Des, 09.44",
                 foto="2 foto memperlihatkan sarung bantal di bawah lampu kuning.", video="foto katalog", frames="Foto katalog dibuka.", temuan="Barang sama, warna beda karena lampu.", yakin="medium",
                 r30="Rp19.200", pilihan="terima, refund 30%, banding", saran="Tawarkan refund sebagian", kerugian="Refund 30% Rp19.200"),
    "R-02": dict(sn="2612110195", order="261210SD4N6P1M", item="Sandal rumah, ukuran 40", harga="Rp55.000", alasan="Salah ukuran", kode="WRONG_SIZE", kirim="10 Des", ajukan="12 Des, 13.24",
                 foto="Foto memperlihatkan sandal rumah.", video="detik 0:04–0:08", frames="5 potongan gambar diambil.", temuan="", yakin="high", r30="Rp16.500", pilihan="terima, refund 30%, banding", saran="Terima retur", kerugian=""),
    "R-05": dict(sn="2612090133", order="261205RB2C8H5T", item="Rak bumbu 2 susun", harga="Rp112.000", alasan="Barang tidak diterima", kode="NONRECEIPT", kirim="5 Des", ajukan="8 Des, 09.04",
                 foto="Pembeli tidak melampirkan foto.", video="foto serah terima kurir", frames="Foto serah terima dibuka.", temuan="Tidak cocok: kurir mencatat paket diletakkan di depan pintu.", yakin="high",
                 r30="Rp33.600", pilihan="terima, refund 30%, banding", saran="Ajukan banding", kerugian="Banding Rp0 kalau menang"),
    "R-06": dict(sn="2612110219", order="261210MK5R2V7J", item="Mangkuk keramik 18 cm", harga="Rp72.000", alasan="Barang rusak", kode="ITEM_DAMAGED", kirim="10 Des", ajukan="12 Des, 11.44",
                 foto="2 foto memperlihatkan retak halus di pinggir mangkuk.", video="detik 0:12–0:18", frames="4 potongan gambar diambil.", temuan="Belum jelas: pinggir mangkuk tertutup bungkus di video packing.", yakin="low",
                 r30="Rp21.600", pilihan="terima, refund 30%, banding", saran="Tawarkan refund sebagian", kerugian="Refund 30% Rp21.600"),
    "R-07": dict(sn="2612110226", order="261210GL8Q1N4S", item="Set gelas kaca isi 6", harga="Rp96.000", alasan="Barang tidak lengkap", kode="MISSING_ITEM", kirim="10 Des", ajukan="12 Des, 12.44",
                 foto="Foto memperlihatkan 5 gelas di dalam kardus.", video="detik 0:00–0:00", frames="", temuan="Tidak bisa dibandingkan: tidak ada video packing.", yakin="medium",
                 r30="Rp28.800", pilihan="terima, refund 1 gelas, banding", saran="Refund harga 1 gelas", kerugian="Refund 1 gelas Rp16.000"),
    "R-08": dict(sn="2612080121", order="261204KK3P9L2E", item="Kaus kaki katun isi 3", harga="Rp45.000", alasan="Barang rusak", kode="ITEM_DAMAGED", kirim="4 Des", ajukan="10 Des, 10.04",
                 foto="Video unboxing 0:08 memperlihatkan jahitan ujung sobek.", video="video unboxing pembeli", frames="Video pembeli dibuka.", temuan="Cocok: sobek di jahitan pabrik, terlihat sejak paket dibuka.", yakin="high",
                 r30="Rp13.500", pilihan="terima, refund 30%, banding", saran="Terima retur", kerugian="Terima Rp45.000"),
}


def S(kind, status, label, waktu="", tool=None, param=None, hasil=None, kode=None, kata=None, detail=False, gate=None):
    return dict(kind=kind, status=status, label=label, waktu=waktu, tool=tool, param=param, hasil=hasil, kode=kode, kata=kata or KATA[status], detail=detail, gate=gate)


def T_(no, status, sisa, steps, open_=None, kata=None, judul=None, tag=None):
    return dict(no=no, judul=judul or TAHAP[no], status=status, sisa=sisa, steps=steps, open=(status in ("Berjalan", "Menunggu") if open_ is None else open_), kata=kata, tag=tag)


def tahap1(c, wkt="12.04"):
    return T_(1, "Selesai", f"· 3 langkah · selesai {wkt[:5]}", [
        S("Baca", "Selesai", "Ambil detail retur", f"{wkt}.02", "returns.get_return_detail", f"return_sn {c['sn']}", f"Alasan: {c['alasan']}. Diajukan {c['ajukan']}."),
        S("Baca", "Selesai", "Ambil data pesanan", f"{wkt}.03", "orders.get_order_detail", f"order_sn {c['order']}", f"{c['item']}, {c['harga']}, dikirim {c['kirim']}."),
        S("Baca", "Selesai", "Ambil daftar bukti pembeli", f"{wkt}.04", "returns.get_return_detail", f"return_sn {c['sn']}, bagian bukti", c["foto"])])


def tahap2(c, mode="ok", wkt="12.04"):
    foto = S("Baca", "Selesai", "Buka foto pembeli", f"{wkt}.05", "evidence.open_media", f"order_sn {c['order']}, sumber pembeli", c["foto"])
    if mode == "run":
        return T_(2, "Berjalan", "· langkah 2 berjalan", [foto, S("Baca", "Berjalan", f"Buka video packing, {c['video']}", f"{wkt}.07", "evidence.extract_frames", f"order_sn {c['order']}, {c['video']}", None)])
    if mode == "gagal":
        return T_(2, "Gagal", "· gagal di Buka video packing", [foto, S("Baca", "Gagal", f"Buka video packing, {c['video']}", f"{wkt}.07", "evidence.extract_frames", f"order_sn {c['order']}, {c['video']}",
                                                                           "Video tidak bisa dibaca. Berkasnya mungkin rusak atau terpotong."),
                                                       S("Analisis", "Antre", "Catat temuan dan tingkat keyakinan", "", "vision.compare_evidence", None, None, kata="Belum dimulai")], open_=True)
    if mode == "tanpa_video":
        return T_(2, "Selesai", f"· 3 langkah · selesai {wkt[:5]} · tidak ada video packing", [foto,
                 S("Baca", "Dilewati", "Cari video packing", f"{wkt}.06", "evidence.find_packing_media", f"order_sn {c['order']}", "Tidak ada video packing untuk pesanan ini."),
                 S("Analisis", "Selesai", "Catat temuan dan tingkat keyakinan", f"{wkt}.09", "vision.compare_evidence", "bukti pembeli saja", f"{c['temuan']} Keyakinan sedang.")])
    last_status = "Selesai"
    yakin = {"high": "Keyakinan tinggi.", "medium": "Keyakinan sedang.", "low": "Keyakinan rendah."}[c["yakin"]]
    low = c["yakin"] == "low"
    sisa = f"· 3 langkah · selesai {wkt[:5]}"
    temuan = S("Analisis", "Menunggu" if low else "Selesai", "Catat temuan dan tingkat keyakinan", f"{wkt}.10", "vision.compare_evidence", "bukti pembeli, potongan video packing", f"{c['temuan']} {yakin}",
               kata="Keyakinan rendah" if low else None)
    return T_(2, "Selesai", sisa, [foto, S("Baca", "Selesai", f"Buka video packing, {c['video']}", f"{wkt}.07", "evidence.extract_frames", f"order_sn {c['order']}, {c['video']}", c["frames"]), temuan],
              open_=False, tag="Keyakinan rendah" if low else None)


def tahap3(c, state="done", wkt="12.04"):
    if state == "pending":
        return T_(3, "Belum", "", [], open_=False, kata="Belum dimulai")
    return T_(3, "Selesai", f"· 3 langkah · selesai {wkt[:5]}", [
        S("Analisis", "Selesai", "Cocokkan aturan retur", f"{wkt}.11", "policy.check", f"alasan {c['kode']}, nilai {c['harga']}", "Masih dalam batas waktu jawab."),
        S("Analisis", "Selesai", "Hitung rugi tiap pilihan", f"{wkt}.12", "options.calculate", f"nilai {c['harga']}, refund 30%", f"{c['kerugian']}. Refund 30% {c['r30']}."),
        S("Analisis", "Selesai", "Tentukan saran", f"{wkt}.12", "options.recommend", f"pilihan {c['pilihan']}", f"Saran: {c['saran']}.")])


def tahap4(c, state, gate="G1", pilihan="Terima retur", wkt="12.31"):
    nama = {"G1": "Keputusan respons", "G2": "Kirim paket bukti", "G3": "Tanggapi tawaran balik"}[gate]
    par = f"gerbang {gate}, pilihan {pilihan}"
    if state == "waiting":
        return T_(4, "Menunggu", f"· gerbang {gate}, {nama.lower()}", [S("Keputusan", "Menunggu", f"Menunggu persetujuanmu: {pilihan}", "", None, par, "Tidak ada yang dikirim sebelum kamu setuju.", gate=f"{gate} · {nama}")])
    if state == "done":
        return T_(4, "Selesai", f"· 1 langkah · selesai {wkt[:5]}", [S("Keputusan", "Selesai", f"Kamu menyetujui: {pilihan}", f"{wkt}.40", None, par, "Disetujui oleh Dewi Wulandari.", gate=f"{gate} · {nama}")], open_=False)
    if state == "expired":
        return T_(4, "Kedaluwarsa", f"· persetujuan lewat 30 menit", [S("Keputusan", "Dilewati", f"Persetujuan kedaluwarsa: {pilihan}", f"{wkt}.10", None, par, "Tidak ada yang dikirim ke marketplace.", kata="Kedaluwarsa", gate=f"{gate} · {nama}")], open_=True)
    if state == "changed":
        return T_(4, "Kedaluwarsa", "· ada data baru di kasus ini", [S("Keputusan", "Dilewati", f"Persetujuan dibatalkan: kasus berubah", f"{wkt}.10", None, par, "Ada data baru, persetujuan dibatalkan. Tidak ada yang dikirim.", kata="Kasus berubah", gate=f"{gate} · {nama}")], open_=True, kata="Kasus berubah")
    return T_(4, "Belum", "", [], open_=False, kata="Belum dimulai")


def kode(h):
    return h


def tahap5(c, state, aksi, wkt="12.31"):
    """aksi: 'confirm' | 'offer' | 'dispute' | 'accept_offer'; state: pending | done | gagal"""
    calls = {
        "confirm": [("returns.confirm", f"return_sn {c['sn']}", "Terima retur", f"Retur diterima. Dana {c['harga']} kembali ke pembeli.")],
        "offer": [("returns.offer", f"return_sn {c['sn']}, amount {c['r30'][2:].replace('.', '')}", f"Kirim tawaran refund {c['r30']}", f"Tawaran {c['r30']} terkirim ke pembeli.")],
        "dispute": [("returns.dispute", f"return_sn {c['sn']}, reason barang dikirim sesuai pesanan", "Ajukan banding", "Banding diajukan."),
                    ("returns.upload_proof", f"return_sn {c['sn']}, files paket-bukti-{c['sn']}.pdf, 2 potongan video packing", "Kirim berkas bukti", "3 berkas bukti terkirim.")],
        "accept_offer": [("returns.accept_offer", f"return_sn {c['sn']}, amount 25600", "Terima tawaran balik Rp25.600", "Tawaran balik Rp25.600 diterima.")],
    }[aksi]
    hashes = {"confirm": "49d26fe4", "offer": "61f330c8", "dispute": "4d26064a", "accept_offer": "a79e67ac"}
    h = hashes[aksi]
    if state == "pending":
        steps = [S("Tulis", "Antre", lab, "", tool, par, None, kode=h, kata="Menunggu persetujuanmu") for tool, par, lab, _ in calls]
        return T_(5, "Belum", f"· {len(calls)} langkah menunggu persetujuanmu", steps, open_=False, kata="Belum dimulai")
    if state == "done":
        steps = [S("Tulis", "Selesai", lab, f"{wkt}.41", tool, par, res, kode=h) for tool, par, lab, res in calls]
        return T_(5, "Selesai", f"· {len(calls)} langkah · selesai {wkt[:5]}", steps, open_=False)
    steps = []
    for k, (tool, par, lab, res) in enumerate(calls):
        steps.append(S("Tulis", "Gagal" if k == 0 else "Antre", lab, f"{wkt}.41" if k == 0 else "", tool, par, "Marketplace tidak menjawab dalam 10 detik. Tidak ada yang berubah di marketplace." if k == 0 else None, kode=h,
                       kata=None if k == 0 else "Belum dimulai"))
    return T_(5, "Gagal", "· belum terkirim, bisa dicoba lagi", steps, open_=True)


def tahap6(c, state, kind, wkt="12.32"):
    if state == "pending":
        return T_(6, "Belum", "", [], open_=False, kata="Belum dimulai")
    if state == "running":
        lab = {"offer": "Menunggu balasan pembeli", "dispute": "Menunggu keputusan banding", "confirm": "Menunggu marketplace menutup retur"}[kind]
        res = {"offer": "Pembeli bisa menerima, menolak, atau minta nominal lain.", "dispute": "Perkiraan keputusan keluar 18 Des (5–7 hari kerja).", "confirm": "Biasanya selesai hari ini."}[kind]
        return T_(6, "Berjalan", "· menunggu", [S("Tunggu", "Berjalan", lab, f"{wkt}.00", None, None, res, kata="Menunggu")])
    if state == "counter":
        return T_(6, "Selesai", f"· 1 langkah · selesai {wkt[:5]}", [S("Tunggu", "Selesai", "Pembeli minta Rp25.600", f"{wkt}.00", None, None, "Tawaranmu Rp19.200 dijawab dengan permintaan Rp25.600.")], open_=False)
    if state == "ditolak":
        return T_(6, "Gagal", f"· marketplace memutuskan {wkt[:5]}", [S("Tunggu", "Gagal", "Marketplace menolak banding", f"{wkt}.00", None, None, f"Dana {c['harga']} dikembalikan ke pembeli.", kata="Ditolak")], open_=False, kata="Ditolak")
    return T_(6, "Selesai", f"· 1 langkah · selesai {wkt[:5]}", [S("Tunggu", "Selesai", {"confirm": "Retur selesai di marketplace"}.get(kind, "Selesai"), f"{wkt}.00", None, None,
                                                       f"Dana {c['harga']} dikembalikan penuh ke pembeli." if kind == "confirm" else "Kasus selesai.")], open_=False)


# ---------- skenario ----------
def waiting(case, aksi="dispute", gate="G2", pilihan="Ajukan banding", **kw):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c), tahap2(c, kw.get("t2", "ok")), tahap3(c), tahap4(c, "waiting", gate, pilihan), tahap5(c, "pending", aksi), tahap6(c, "pending", aksi)])]


def running(case="R-02"):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "13.24"), tahap2(c, "run", "13.24"), tahap3(c, "pending"), tahap4(c, "pending"), tahap5(c, "pending", "confirm") | dict(steps=[], sisa="", status="Belum", kata="Belum dimulai"),
                                    tahap6(c, "pending", "confirm")])]


def check_failed(case="R-02"):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "13.24"), tahap2(c, "gagal", "13.24"), tahap3(c, "pending"), tahap4(c, "pending"), dict(tahap5(c, "pending", "confirm"), steps=[], sisa="", status="Belum", kata="Belum dimulai"),
                                    tahap6(c, "pending", "confirm")])]


def done_accept(case="R-08"):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "10.04"), tahap2(c, "ok", "10.04"), tahap3(c, "done", "10.04"), tahap4(c, "done", "G1", "Terima retur", "13.24"), tahap5(c, "done", "confirm", "13.24"), tahap6(c, "done", "confirm", "13.24")])]


def round2(case="R-04"):
    c = CASES[case]
    r1 = dict(judul=None, tahap=[tahap1(c, "09.44"), tahap2(c, "ok", "09.44"), tahap3(c, "done", "09.44"), tahap4(c, "done", "G1", "Tawarkan refund sebagian Rp19.200", "13.43"),
                                 tahap5(c, "done", "offer", "13.43"), tahap6(c, "counter", "offer", "13.45")])
    r2 = dict(judul="Putaran 2 · pembeli minta Rp25.600", tahap=[tahap4(c, "waiting", "G3", "Terima tawaran balik Rp25.600"), tahap5(c, "pending", "accept_offer"), tahap6(c, "pending", "accept_offer")])
    return [r1, r2]


def offer_waiting(case="R-04"):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "09.44"), tahap2(c, "ok", "09.44"), tahap3(c, "done", "09.44"), tahap4(c, "done", "G1", "Tawarkan refund sebagian Rp19.200", "13.43"),
                                    tahap5(c, "done", "offer", "13.43"), tahap6(c, "running", "offer", "13.43")])]


def sent_waiting(case="R-01"):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "08.44"), tahap2(c, "ok", "08.44"), tahap3(c, "done", "08.44"), tahap4(c, "done", "G2", "Ajukan banding", "13.44"),
                                    tahap5(c, "done", "dispute", "13.44"), tahap6(c, "running", "dispute", "13.44")])]


def appeal(case="R-05", ditolak=False):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "09.04"), tahap2(c, "ok", "09.04"), tahap3(c, "done", "09.04"), tahap4(c, "done", "G2", "Ajukan banding", "09.31"),
                                    tahap5(c, "done", "dispute", "09.31"), tahap6(c, "ditolak" if ditolak else "running", "dispute", "13.44")])]


def send_failed(case="R-01"):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "08.44"), tahap2(c, "ok", "08.44"), tahap3(c, "done", "08.44"), tahap4(c, "done", "G2", "Ajukan banding", "13.43"),
                                    tahap5(c, "gagal", "dispute", "13.43"), tahap6(c, "pending", "dispute")])]


def expired(case="R-01", changed=False):
    c = CASES[case]
    return [dict(judul=None, tahap=[tahap1(c, "08.44"), tahap2(c, "ok", "08.44"), tahap3(c, "done", "08.44"), tahap4(c, "changed" if changed else "expired", "G2", "Ajukan banding", "13.43"),
                                    tahap5(c, "pending", "dispute"), tahap6(c, "pending", "dispute")])]
