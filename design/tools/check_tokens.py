#!/usr/bin/env python3
"""Audit token langsung dari dokumen .figcraft (bukan dari generator).
Memeriksa: warna (fill/stroke) ∈ tokens.json, font & ukuran & bobot, radius, gap/padding ∈ size.space,
tebal garis ∈ {1, size.border.strong}, mono hanya 14 px dan hanya untuk tool/endpoint/nomor pesanan/return_sn/ID kasus,
teks satu-baris tidak pindah baris, teks tidak keluar dari frame induknya.
Juga: jumlah blok neutral.900 per layar, dan kata terlarang (prompt v2 §2, v3 §2) pada semua teks di skrip .json di sebelah tiap .figcraft.
Prompt v3 §5: kode kasus "R-0x" hanya di baris info, tidak ada logo digambar, merah di header hanya UrgentAlert, varian AppHeader per layar,
"Toko contoh" tidak kuning, InstallCard di bawah semua kelompok antrean.
Pakai:  python3 design/tools/check_tokens.py design/components.figcraft design/screens/*.figcraft"""
import json, os, re, subprocess, sys, zipfile, collections
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from dsl import C, UI, MONO, TEXT, SP, BORDER_STRONG

COLORS = {v.upper() for v in C.values()}
FAMILIES = {UI, MONO}
SIZES = set(TEXT.values())
STYLES = {"Regular", "Semi Bold", "SemiBold"}
RADII = {0, 4, 8, 999}
SPACES = set(SP.values()) | {0}
WEIGHTS = {1, BORDER_STRONG}
# mono hanya untuk: nama tool/endpoint, nomor pesanan, return_sn, ID kasus (R-01), nama berkas bukti
MONO_OK = re.compile(r"^[a-z_]+\.[a-z_]+|return_sn|^R-\d+$|^\d{6}[A-Z0-9]+$|\.pdf"
                     r"|^[0-9A-Z]{3,20}\.?$|^contoh: [0-9A-Z]+$"        # nomor pesanan (juga yang salah ketik) dan contohnya
                     r"|^[0-9a-f]{8},?$|^Kode: |^#/"                      # v4: kode isi (hash), baris kode galat, alamat halaman tidak ditemukan
                     r"|^[A-Z0-9]{6}$"                                   # v4: kode Telegram
                     r"|^[a-z_]+ \S")                                    # v5: parameter teknis di detail langkah ("return_sn 2612110187, amount 19200")
MONO_SMALL = re.compile(r"^[0-9a-f]{8},?$|^Kode: ")      # mono 12 px: hanya kode kecil
MONO_BIG = re.compile(r"^[A-Z0-9]{6}$")                  # mono 32 px: hanya kode Telegram
# kata terlarang di teks seller (prompt v2 §2). Teks mono tool/endpoint dikecualikan untuk dispute/agen.
BANNED = [r"sengketa", r"dispute", r"rekomendasi", r"\bklaim", r"kerugian", r"tenggat", r"\bjangan\b", r"\bagen\b", r"\bAI\b", r"\bLLM\b",
          r"bertentangan", r"inkonsisten", r"\bkonsisten", r"dianalisis", r"\bpending\b", r"yang akan dijalankan", r"akibatnya",
          r"tidak bisa dibatalkan", r"sumber frame", r"mendukung seller", r"mendukung pembeli", r"tinjau dan putuskan", r"frame 0:\d+",
          r"\bpasti\b", r"dijamin", r"100%", r"tetap di tanganmu", r"kamu yang memutuskan", r"berbohong", r"nakal", r"potensi",
          # v3 §2 + §5
          r"\blogin\b", r"\blogout\b", r"sign in", r"\bPWA\b", r"authorize", r"integrasi", r"tinggal 1 j", r"hampir habis", r"demo mode",
          r"\bconnect\b", r"\bscope\b", r"\bpermissions?\b", r"add to home", r"\binstall\b", r"izin akses",
          # v4 §2 dan §5 (kecuali baris kode mono kecil "Kode: ...")
          r"\berror\b", r"\bfailed\b", r"\bexpired\b", r"\btoken\b", r"\bpayload\b", r"\baudit\b", r"\b404\b", r"\boffline\b", r"\bretry\b",
          r"tenggat"]
V4_WORDS = [r"\berror\b", r"\bfailed\b", r"\bexpired\b", r"\btoken\b", r"\bpayload\b", r"\baudit\b", r"\b404\b", r"\boffline\b", r"\bretry\b", r"tenggat"]
SCREEN_ONLY = [r"\bsimulasi\b", r"\bDocs\b"]    # alat uji prototipe tidak boleh ada di LAYAR (komponen SimulationBanner v1 tetap ada di katalog, tidak dipakai)
# kode kasus hanya boleh di baris info (nama layer) atau nama berkas bukti dalam payload mono
CODE_OK = {"Id", "MetaNilai Kasus", "Jalankan"}
CODE_TEXT_OK = {"Kasus R-99 tidak ditemukan", "Buka kasus R-03"}   # v4: S34 dan tautan di contoh pesan Telegram


def hexc(c):
    return "#%02X%02X%02X" % tuple(round(c[k] * 255) for k in "rgb")


def audit(path):
    doc = json.loads(zipfile.ZipFile(path).read("document.json"))
    bad = collections.defaultdict(list)
    seen = collections.defaultdict(set)
    nodes = {int(k): v for k, v in doc["nodes"].items()}
    # aturan mono berlaku untuk halaman ReturJaga (halaman terakhir), bukan katalog dasar (LogEntry dkk.); katalog dasar diaudit penuh sendiri
    scope = None
    if os.path.basename(path) != "components.figcraft":
        scope, stack = set(), [doc["pages"][-1]]
        while stack:
            i = stack.pop(); scope.add(i); stack += nodes[i].get("children", [])
    for i, n in nodes.items():
        t = n.get("type")
        if t in (None, "page", "instance") or "mirror" in n:
            continue
        name = n.get("name", i)
        for key in ("fills", "strokes"):
            for p in n.get(key) or []:
                if p.get("type") == "solid" and p.get("visible", True):
                    h = hexc(p["color"]); seen["warna"].add(h)
                    if h not in COLORS:
                        bad["warna di luar token"].append((name, h))
        if t == "text":
            st = n["style"]; seen["font"].add(st["font_family"]); seen["ukuran"].add(st["font_size"]); seen["bobot"].add(st["font_style"])
            if st["font_family"] not in FAMILIES: bad["font"].append((name, st["font_family"]))
            if st["font_size"] not in SIZES: bad["ukuran teks"].append((name, st["font_size"]))
            if st["font_style"] not in STYLES: bad["bobot"].append((name, st["font_style"]))
            if st["font_family"] == MONO and scope is not None and i in scope:   # katalog dasar (scope None): LogEntry dkk. tidak kena aturan mono ReturJaga
                ch = n.get("characters", "")
                if st["font_size"] == TEXT["xs"]:
                    if not MONO_SMALL.search(ch): bad["mono 12 px di luar kode kecil"].append((name, ch[:30]))
                elif st["font_size"] == TEXT["2xl"]:
                    if not MONO_BIG.search(ch): bad["mono 32 px di luar kode Telegram"].append((name, ch[:30]))
                elif st["font_size"] != TEXT["sm"]: bad["mono bukan 12/14/32 px"].append((name, st["font_size"]))
                if not MONO_OK.search(n.get("characters", "")): bad["mono di luar tool/ID/nomor pesanan"].append((name, n.get("characters", "")[:30]))
        cr = (n.get("corners") or {}).get("radii")
        if cr:
            for r in cr:
                seen["radius"].add(r)
                if r not in RADII: bad["radius"].append((name, r))
        lay = n.get("layout")
        if lay and lay.get("mode") in ("horizontal", "vertical", "grid"):
            gaps = [lay["gap"]] + ([lay["cross_gap"]] if lay.get("wrap") else [])
            for g in gaps + list(lay["padding"]):
                seen["gap/padding"].add(g)
                if g not in SPACES: bad["spasi (gap/padding)"].append((name, g))
        for s in n.get("strokes") or []:
            pass
        sw = n.get("stroke") or {}
        if isinstance(sw, dict) and sw.get("weight"):
            seen["tebal garis"].add(sw["weight"])
            if sw["weight"] not in WEIGHTS: bad["tebal garis"].append((name, sw["weight"]))
        # teks satu baris tidak boleh pindah baris
        if t == "text":
            cl = n.get("child_layout") or {}
            auto = n["style"].get("line_height", {}).get("unit") == "auto"
            if cl.get("sizing_h") == "hug" and n["height"] > n["style"]["font_size"] * 1.7 and "\n" not in n.get("characters", ""):
                bad["teks hug pindah baris"].append((name, n["height"]))
            # teks keluar dari induk
            par = nodes.get(n.get("parent"))
            if par and par.get("type") in ("frame", "component") and not (par.get("clip") is False) and "transform" in n:
                x, y = n["transform"][4], n["transform"][5]
                if par.get("layout", {}).get("mode") in (None, "none") and (x + n["width"] > par["width"] + 1 or y + n["height"] > par["height"] + 1):
                    bad["teks keluar induk"].append((name, round(x + n["width"] - par["width"], 1)))
    return seen, bad


DARK_OK = {"Toast", "NetBanner", "Scrim", "FilterChip"}   # pengecualian neutral.900 v4 (DESIGN.md): toast, bilah koneksi, scrim modal, chip aktif


def dark_blocks(path):
    """Blok neutral.900 (frame/komponen/instance ≥100×40) di halaman terakhir (halaman layar)."""
    doc = json.loads(zipfile.ZipFile(path).read("document.json"))
    nodes = {int(k): v for k, v in doc["nodes"].items()}
    N900 = C["n900"].upper()
    def dark(n):
        n = nodes.get(n["source"]) if "mirror" in n and "source" in n else n
        return bool(n) and n.get("type") in ("frame", "component") and any(
            p.get("type") == "solid" and p.get("visible", True) and hexc(p["color"]) == N900 for p in n.get("fills") or []) and n["width"] >= 100 and n["height"] >= 40
    found, stack = [], list(nodes[doc["pages"][-1]].get("children", []))
    while stack:
        n = nodes[stack.pop()]
        if dark(n):
            nm = (nodes.get(n["source"]) if "mirror" in n else n).get("name")
            if nm not in DARK_OK: found.append(nm)
        stack += n.get("children", [])
    return found


def nframes(path):
    """Jumlah bingkai tingkat atas di halaman layar (desktop dan mobile berdampingan = 2)."""
    doc, nodes = _doc(path)
    return sum(1 for c in nodes[doc["pages"][-1]].get("children", []) if nodes[c].get("type") == "frame")


def white_frames(path):
    """Nama frame biasa (bukan instance/komponen) berlatar putih di halaman terakhir: untuk diperiksa sengaja/tidak."""
    doc = json.loads(zipfile.ZipFile(path).read("document.json"))
    nodes = {int(k): v for k, v in doc["nodes"].items()}
    out, stack = collections.Counter(), list(nodes[doc["pages"][-1]].get("children", []))
    while stack:
        n = nodes[stack.pop()]
        if n.get("type") == "frame" and any(p.get("type") == "solid" and p.get("visible", True) and hexc(p["color"]) == "#FFFFFF" for p in n.get("fills") or []):
            out[n.get("name")] += 1
        if "mirror" not in n: stack += n.get("children", [])
    return out


VARIANT_KEYS = ("Status", "State", "Level", "Supports", "Alert", "Store", "Active")

def texts(o, out=None, name=None):
    """Semua teks yang diketik di skrip: (teks, nama layer / nama properti). Nilai properti varian bukan teks."""
    out = [] if out is None else out
    if isinstance(o, dict):
        nm = o["name"] if isinstance(o.get("name"), str) else name
        for k, v in o.items():
            if k in ("text", "characters", "default") and isinstance(v, str): out.append((v, nm))
            elif k == "properties" and isinstance(v, dict):
                out += [(x, kk) for kk, x in v.items() if isinstance(x, str) and kk not in VARIANT_KEYS]
            else: texts(v, out, nm)
    elif isinstance(o, list):
        for v in o: texts(v, out, name)
    return out


def copy_check(script):
    hits, codes = [], []
    pats = BANNED + (SCREEN_ONLY if "/screens/" in os.path.abspath(script) else [])
    if os.path.basename(script) == "components.json":       # katalog dasar generik (LogEntry: "error", "token"): daftar kata seller v4 tidak berlaku
        pats = [x for x in pats if x not in V4_WORDS]
    for text, nm in texts(json.load(open(script))):
        if re.match(r"^Kode: ", text):      # baris kode galat mono kecil: boleh memuat server_error, network
            continue
        for pat in pats:
            if re.search(pat, text, re.I):
                if "returns." in text and pat in (r"dispute", r"sengketa"):   # nama endpoint dalam payload mono
                    continue
                hits.append((pat, text[:60]))
        if re.search(r"\bR-\d\d", text) and nm not in CODE_OK and text not in CODE_TEXT_OK:
            codes.append((nm, text[:60]))
    return hits, codes


def _doc(path):
    doc = json.loads(zipfile.ZipFile(path).read("document.json"))
    return doc, {int(k): v for k, v in doc["nodes"].items()}


def _walk(nodes, root, expand_mirror=False):
    stack = [root]
    while stack:
        n = nodes[stack.pop()]
        yield n
        if "mirror" not in n or expand_mirror:
            stack += n.get("children", [])


def header_variants(path):
    """Varian AppHeader yang dipakai layar (instance tingkat atas di halaman layar)."""
    doc, nodes = _doc(path)
    return [nodes[n["source"]]["name"] for n in _walk(nodes, doc["pages"][-1]) if n.get("mirror") and n.get("name") == "AppHeader"]


def paints(n):
    return {hexc(p["color"]) for key in ("fills", "strokes") for p in n.get(key) or [] if p.get("type") == "solid" and p.get("visible", True)}


def catalog_checks(path):
    """Cek pada katalog komponen: merah di header, label Toko contoh, logo digambar."""
    doc, nodes = _doc(path)
    page = doc["pages"][-1]
    reds = {C["red"].upper(), C["tol_red"].upper(), C["tint_red"].upper()}
    yel = {C["yellow"].upper(), C["tol_yellow"].upper(), C["tint_yellow"].upper()}
    out = {"merah di header (di luar UrgentAlert)": [], "Toko contoh kuning": [], "logo digambar": []}
    sets = [n for n in _walk(nodes, page) if n.get("type") == "componentSet" and n.get("name") == "AppHeader"]
    for st in sets:
        for n in _walk(nodes, st["id"]):          # mirror (UrgentAlert) tidak diperluas -> hanya isi header sendiri
            if paints(n) & reds: out["merah di header (di luar UrgentAlert)"].append(n.get("name"))
    for n in _walk(nodes, page):
        if n.get("name") == "TokoContoh":
            for d in _walk(nodes, n["id"]):
                if paints(d) & yel: out["Toko contoh kuning"].append(d.get("name"))
        # logo pihak ketiga: tidak boleh ada vektor/gambar di kotak logo Shopee. Satu pengecualian (DESIGN.md #20): logo "G" Google resmi
        # (vektor bernama "Logo Google G resmi") di tombol Masuk dengan Google, tepat satu di dalam GoogleButton.
        if n.get("name") == "Logo":
            for d in _walk(nodes, n["id"]):
                if d["id"] != n["id"] and d.get("type") in ("vector", "image"): out["logo digambar"].append(n.get("name"))
        if re.search(r"google|shopee", n.get("name") or "", re.I) and n.get("type") in ("vector", "image") and n.get("name") != "Logo Google G resmi":
            out["logo digambar"].append(n.get("name"))
    return {k: v for k, v in out.items() if v}


def install_order(path):
    """InstallCard harus anak terakhir kolom 'Antrean' (setelah semua kelompok)."""
    doc, nodes = _doc(path)
    for n in _walk(nodes, doc["pages"][-1]):
        if n.get("name") == "Antrean" and n.get("type") == "frame":
            return [nodes[c].get("name") for c in n["children"]]
    return None


def brand_marks(path):
    doc, nodes = _doc(path)
    return sum(1 for n in _walk(nodes, doc["pages"][-1]) if n.get("name") == "Tanda" and n.get("type") == "frame" and N900 in paints(n))


def panel_checks(path):
    """Prompt v4 §5: panel persetujuan berstatus Siap/Mengirim/G3/Nominal salah punya baris kunci; panel HP tetap memuat "Tidak bisa ditarik kembali".
    Mengembalikan (daftar varian yang dipakai, pelanggaran)."""
    doc, nodes = _doc(path)
    used, bad = [], []
    for n in _walk(nodes, doc["pages"][-1]):
        if n.get("mirror") and n.get("name") == "ApprovalPanel v5":
            src = nodes[n["source"]]
            names = {nodes[d["id"]].get("name") for d in _walk(nodes, src["id"])}
            texts_ = {nodes[d["id"]].get("characters") for d in _walk(nodes, src["id"]) if nodes[d["id"]].get("type") == "text"}
            st = src["name"]
            used.append(st)
            if st.replace("State=", "") in ("Siap", "Mengirim", "G3", "NominalSalah", "HPTerbuka") and "Kunci" not in names:
                bad.append(("tanpa baris kunci", st))
            if "HP" in st and "Tidak bisa ditarik kembali" not in texts_:
                bad.append(("HP tanpa peringatan", st))
    return used, bad



def panel_checks(path):
    """Prompt v4 §5: panel persetujuan berstatus Siap/Mengirim/G3/Nominal salah punya baris kunci; panel HP tetap memuat "Tidak bisa ditarik kembali".
    Mengembalikan (daftar varian yang dipakai, pelanggaran)."""
    doc, nodes = _doc(path)
    used, bad = [], []
    for n in _walk(nodes, doc["pages"][-1]):
        if n.get("mirror") and n.get("name") == "ApprovalPanel v5":
            src = nodes[n["source"]]
            names = {nodes[d["id"]].get("name") for d in _walk(nodes, src["id"])}
            texts_ = {nodes[d["id"]].get("characters") for d in _walk(nodes, src["id"]) if nodes[d["id"]].get("type") == "text"}
            st = src["name"]
            used.append(st)
            if st.replace("State=", "") in ("Siap", "Mengirim", "G3", "NominalSalah", "HPTerbuka") and "Kunci" not in names:
                bad.append(("tanpa baris kunci", st))
            if "HP" in st and "Tidak bisa ditarik kembali" not in texts_:
                bad.append(("HP tanpa peringatan", st))
    return used, bad


N900 = C["n900"].upper()


if __name__ == "__main__":
    total = 0
    for p in sys.argv[1:]:
        seen, bad = audit(p)
        n = sum(len(v) for v in bad.values()); total += n
        print(f"\n== {os.path.relpath(p)}: {n} pelanggaran")
        print("   dipakai:", {k: sorted(v) if k != "warna" else len(v) for k, v in seen.items()})
        for k, v in bad.items():
            print(f"   ! {k}: {len(v)} -> {v[:6]}")
        js = os.path.splitext(p)[0] + ".json"
        if os.path.exists(js):
            hits, codes = copy_check(js); total += len(hits) + len(codes)
            print(f"   kata terlarang: {len(hits)}" + (f" -> {hits[:8]}" if hits else ""))
            print(f"   kode kasus (R-0x) di luar baris info: {len(codes)}" + (f" -> {codes[:8]}" if codes else ""))
        if os.path.basename(p) == "components-returjaga.figcraft":
            cc = catalog_checks(p); total += sum(len(v) for v in cc.values())
            print("   katalog:", cc or "merah di header hanya UrgentAlert; Toko contoh netral; tidak ada logo digambar selain G Google resmi")
        if "/screens/" in p:
            db = dark_blocks(p)
            print(f"   blok neutral.900 (>=100x40): {len(db)} {db}  | tanda brand 28 px (pengecualian): {brand_marks(p)}")
            if len(db) > max(1, nframes(p)): total += 1      # satu VerdictBar per bingkai (layar v5 memuat desktop dan mobile berdampingan)
            hv = header_variants(p)
            print("   AppHeader:", hv or "(tanpa header)")
            if "s1-antrean" in p or "m3-menu" in p:
                order = install_order(p); print("   urutan kolom antrean:", order)
                if not order or "InstallWrap" not in order[-1]: total += 1; print("   ! InstallCard bukan yang terakhir")
            print("   frame putih (cek sengaja):", dict(white_frames(p)))
            used, pbad = panel_checks(p)
            if used:
                print("   ApprovalPanel v5:", used, "| baris kunci / peringatan HP:", "OK" if not pbad else pbad); total += len(pbad)
    sys.exit(1 if total else 0)
