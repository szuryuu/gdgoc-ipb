"""dsl — helper spesifikasi node figcraft. Semua nilai visual dari design/tokens.json (diduplikasi di
sini sebagai konstanta; tools/check_tokens.py membandingkannya dengan tokens.json)."""
import json, os, re

HERE = os.path.dirname(os.path.abspath(__file__))
DESIGN = os.path.dirname(HERE)

_t = json.load(open(os.path.join(DESIGN, "tokens.json")))
def _c(*path):
    n = _t["color"]
    for p in path:
        n = n[p]
    return n["$value"]

C = {
    "blue": _c("brand", "blue"), "red": _c("brand", "red"), "yellow": _c("brand", "yellow"), "green": _c("brand", "green"),
    "tol_blue": _c("text-on-light", "blue"), "tol_red": _c("text-on-light", "red"),
    "tol_yellow": _c("text-on-light", "yellow"), "tol_green": _c("text-on-light", "green"),
    "tint_blue": _c("tint", "blue"), "tint_red": _c("tint", "red"), "tint_yellow": _c("tint", "yellow"), "tint_green": _c("tint", "green"),
    "n0": _c("neutral", "0"), "n50": _c("neutral", "50"), "n100": _c("neutral", "100"), "n200": _c("neutral", "200"),
    "n400": _c("neutral", "400"), "n600": _c("neutral", "600"), "n800": _c("neutral", "800"), "n900": _c("neutral", "900"),
}
UI = _t["font"]["ui"]["$value"][0]
MONO = _t["font"]["mono"]["$value"][0]
TEXT = {k: int(v["$value"][:-2]) for k, v in _t["size"]["text"].items()}      # xs..2xl
SP = {k: int(v["$value"][:-2]) for k, v in _t["size"]["space"].items()}
R = {"sm": 4, "md": 8, "pill": 999}
BORDER_STRONG = int(_t["size"]["border"]["strong"]["$value"][:-2])   # 2px: HANYA saran & bukti yang dirujuk
W_REG, W_SEMI = 400, 600   # maksimal 2 bobot per layar


def T(name, text, size=14, weight=W_REG, fill=None, mono=False, wrap=False, align=None, w=None, h=None, tnum=False, **extra):
    """Spesifikasi teks. wrap=True: lebar mengisi induk dan tinggi menyesuaikan (teks membungkus);
    False: lebar & tinggi menyesuaikan isi (tidak pindah baris)."""
    p = {"fontFamily": MONO if mono else UI, "fontSize": size, "fontWeight": weight,
         "fill": fill or C["n900"], "textAutoResize": "height" if wrap else "widthAndHeight"}
    if wrap:
        p["sizingH"] = "fill"
    if align:
        p["textAlign"] = align
    if tnum:   # angka tabular: harga, rugi, hitung mundur (Plus Jakarta Sans 600, bukan mono)
        p["features"] = {"tnum": True}
    xy = {k: extra.pop(k) for k in ("x", "y") if k in extra}
    if w:      # lebar tetap, tinggi menyesuaikan
        p.update({"sizingH": "fixed", "textAutoResize": "height"}); xy["width"] = w
    if h:      # tinggi tetap (menyamakan baris antar-kartu)
        p.update({"sizingV": "fixed", "textAutoResize": "none"}); xy["height"] = h
    p.update(extra)
    return {"type": "text", "name": name, "text": text, "props": p, **xy}


def F(name, children=None, layout=None, gap=None, pad=None, fill="none", stroke=None, sw=1, radius=None,
      w=100, h=100, sh="hug", sv="hug", main=None, cross=None, kind="frame", **extra):
    """Frame. fill default 'none' (transparan) supaya tidak ada pita putih yang tak disengaja.
    sh/sv: hug | fill | fixed."""
    p = {"fill": fill, "sizingH": sh, "sizingV": sv}
    if layout: p["layout"] = layout
    if gap is not None: p["gap"] = gap
    if pad is not None: p["padding"] = pad
    if stroke: p.update({"stroke": stroke, "strokeWeight": sw})
    if radius is not None: p["cornerRadius"] = radius
    if main: p["mainAlign"] = main
    if cross: p["crossAlign"] = cross
    xy = {k: extra.pop(k) for k in ("x", "y") if k in extra}
    p.update(extra)
    n = {"type": kind, "name": name, "width": w, "height": h, "props": p, **xy}
    if children:
        n["children"] = children
    return n


# ---------- ikon Lucide dibaca dari design/assets/icons/lucide/*.svg ----------
ICON_DIR = os.path.join(DESIGN, "assets", "icons", "lucide")

def _attrs(s):
    return dict(re.findall(r'([\w-]+)="([^"]*)"', s))

_NUM = re.compile(r"-?(?:\d*\.\d+|\d+\.?)(?:[eE][-+]?\d+)?")
_ARGS = dict(M=2, L=2, H=1, V=1, C=6, S=4, Q=4, T=2, A=7, Z=0)

def _scale_path(d, k):
    """Skala semua koordinat path SVG dengan k (ikon 24 -> 20 px). Bendera busur (arc) tidak diskalakan."""
    out, i, n, cmd = [], 0, len(d), None
    fmt = lambda v: ("%.4f" % v).rstrip("0").rstrip(".")
    while i < n:
        c = d[i]
        if c in " ,\t\n":
            i += 1; continue
        if c.isalpha():
            cmd = c; out.append(c); i += 1; continue
        vals = []
        for j in range(_ARGS[cmd.upper()]):
            while i < n and d[i] in " ,\t\n":
                i += 1
            if cmd.upper() == "A" and j in (3, 4):
                vals.append(d[i]); i += 1; continue
            m = _NUM.match(d, i); vals.append(float(m.group())); i = m.end()
        if cmd.upper() == "A":
            vals = [vals[0] * k, vals[1] * k, vals[2], vals[3], vals[4], vals[5] * k, vals[6] * k]
        else:
            vals = [v * k for v in vals]
        out.append(" ".join(v if isinstance(v, str) else fmt(v) for v in vals))
    return " ".join(out)


def _shape_to_d(tag, a):
    f = lambda k, d=0: float(a.get(k, d))
    if tag == "path":
        d = a["d"].strip()
        if d[:1] == "m":   # m pertama dalam <path> = mutlak, tapi pasangan berikutnya relatif (lineto). Setelah path digabung harus tetap begitu
            m = re.match(r"m\s*(-?(?:\d*\.\d+|\d+\.?))[\s,]*(-?(?:\d*\.\d+|\d+\.?))(.*)$", d, re.S)
            rest = m.group(3)
            d = f"M{m.group(1)} {m.group(2)}" + (("l" + rest) if rest[:1] in "-.0123456789 " and rest.strip() else rest)
        return d
    if tag == "circle":
        cx, cy, r = f("cx"), f("cy"), f("r")
        return f"M{cx-r} {cy}a{r} {r} 0 1 0 {2*r} 0a{r} {r} 0 1 0 {-2*r} 0Z"
    if tag == "ellipse":
        cx, cy, rx, ry = f("cx"), f("cy"), f("rx"), f("ry")
        return f"M{cx-rx} {cy}a{rx} {ry} 0 1 0 {2*rx} 0a{rx} {ry} 0 1 0 {-2*rx} 0Z"
    if tag == "line":
        return f"M{f('x1')} {f('y1')}L{f('x2')} {f('y2')}"
    if tag in ("polyline", "polygon"):
        pts = [float(v) for v in re.findall(r"-?\d*\.?\d+", a["points"])]
        d = "M" + " ".join(f"{pts[i]} {pts[i+1]}" + ("L" if i + 2 < len(pts) else "") for i in range(0, len(pts), 2)).replace("L ", "L")
        return d + ("Z" if tag == "polygon" else "")
    if tag == "rect":
        x, y, w, h = f("x"), f("y"), f("width"), f("height")
        rx = f("rx", a.get("ry", 0)); ry = f("ry", rx)
        if rx == 0:
            return f"M{x} {y}h{w}v{h}h{-w}Z"
        return (f"M{x+rx} {y}h{w-2*rx}a{rx} {ry} 0 0 1 {rx} {ry}v{h-2*ry}a{rx} {ry} 0 0 1 {-rx} {ry}"
                f"h{-(w-2*rx)}a{rx} {ry} 0 0 1 {-rx} {-ry}v{-(h-2*ry)}a{rx} {ry} 0 0 1 {rx} {-ry}Z")
    raise ValueError(f"elemen SVG tidak didukung: {tag}")

def icon(name, color, label=None, size=20):
    """Ikon Lucide dari berkas aset, garis 2px, ukuran size px (default 20 = svg.i di prototipe; 24 = ukuran asli).
    Gagal keras kalau berkas tidak ada."""
    path = os.path.join(ICON_DIR, name + ".svg")
    if not os.path.exists(path):
        raise FileNotFoundError(f"ikon lucide tidak ada: {path} (berhenti dan tanyakan)")
    svg = open(path).read()
    shapes = re.findall(r"<(path|circle|ellipse|line|polyline|polygon|rect)\s+([^>]*?)/?>", svg)
    d = " ".join(_shape_to_d(t, _attrs(a)) for t, a in shapes)
    if size != 24:
        d = _scale_path(d, size / 24)
    vec = {"type": "vector", "name": f"lucide/{name}", "x": 0, "y": 0, "path": d,
           "props": {"fill": "none", "stroke": color, "strokeWeight": 2, "strokeCap": "round", "strokeJoin": "round"}}
    return F(label or f"Icon {name}", [vec], w=size, h=size, sh="fixed", sv="fixed", clip=False)


# ---------- peta nama -> id dari hasil node.create ----------
def idmap(spec, res, out=None):
    out = {} if out is None else out
    out.setdefault(spec["name"], []).append(res["id"])
    for cs, cr in zip(spec.get("children", []) or [], res.get("children", []) or []):
        idmap(cs, cr, out)
    return out

def one(m, name):
    v = m[name]
    assert len(v) == 1, f"nama layer tidak unik: {name} -> {v}"
    return v[0]


def side(top=0, right=0, bottom=0, left=0, color=None):
    """Garis 1 px hanya di sisi tertentu (default neutral.200)."""
    return dict(stroke=color or C["n200"], strokeTopWeight=top, strokeRightWeight=right, strokeBottomWeight=bottom, strokeLeftWeight=left)


def tag_contoh(name, x, y):
    """Label kecil "contoh" di atas placeholder bukti (pil putih; bukan blok gelap)."""
    return F(name, [T(name + "Teks", "contoh", TEXT["xs"], W_REG, C["n600"])], layout="horizontal", cross="center",
             pad=[SP["1"], SP["2"], SP["1"], SP["2"]], fill=C["n0"], stroke=C["n200"], radius=R["pill"], absolute=True, x=x, y=y)


def brand(name="Brand"):
    """Tanda brand: kotak 28 px neutral.900 (pengecualian blok gelap, lihat DESIGN.md) + tulisan Clockwork."""
    return F(name, [F("Tanda", [icon("undo-2", C["n0"], size=16)], layout="horizontal", main="center", cross="center", fill=C["n900"], radius=R["md"],
                      w=28, h=28, sh="fixed", sv="fixed"),
                    T("NamaBrand", "Clockwork", TEXT["lg"], W_SEMI, C["n900"])], layout="horizontal", gap=SP["2"], cross="center", w=130, h=28, sh="hug", sv="hug")
