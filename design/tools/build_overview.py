#!/usr/bin/env python3
"""Galeri semua layar Clockwork -> design/overview/ . Jalankan setelah build_all.py:   python3 design/tools/build_overview.py

Membaca design/screens/ (hanya baca; dicek dengan checksum sebelum dan sesudah, skrip berhenti kalau ada yang berubah) dan menulis:
  overview/board.json + board.figcraft + board.png   papan FigCraft: salinan setiap layar sebagai frame, per kelompok, dengan judul dan label
  overview/index.html                                galeri satu file, gambar dibaca lewat ../screens/*.png (relatif)
  overview/screens-overview.png                      satu gambar ringkasan (lebar 4000 px) untuk dikirim lewat chat
  overview/screens.sha256                            checksum design/screens/ pada saat skrip jalan (bukti tidak berubah)

Cara papan dibuat (terbukti lewat figcraft-cli, lihat README): satu skrip `run` membuka tiap screens/*.figcraft sebagai tab baru
(file.open), menyalin frame layarnya (edit.copy), pindah ke tab papan (doc.switch 0), menempel (edit.paste) lalu menutup tab tadi.
Instance hasil tempel masih menunjuk komponen yang tidak ada di papan, jadi dilepas (component.detach): frame di papan mandiri.
Id instance untuk detach ditemukan lewat satu putaran tahap (seperti fcb.Builder) dan ditanam di board.json; hasil akhir diverifikasi
dengan menjalankan board.json dari awal dan membandingkan tiap frame dengan PNG aslinya piksel demi piksel.

Pengelompokan ada di GROUPS (atas berkas ini). Layar yang tidak cocok polanya masuk "Lainnya".
Opsi:  --screens DIR (uji dengan salinan)  --out DIR  --only board|html|png  --no-verify"""
import argparse, datetime, hashlib, html, json, os, re, shutil, struct, subprocess, sys, zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
DESIGN = os.path.dirname(HERE)
sys.path.insert(0, HERE)
from dsl import C, TEXT, T, W_SEMI, W_REG          # token warna, ukuran, font: satu-satunya sumber nilai visual
from fcb import run_script, FC

# ------------------------------------------------------------------ konfigurasi
GAP_FRAME = 160        # jarak antar-frame di papan (px)
GAP_GROUP = 400        # jarak antar-kelompok di papan (px)
HP_MAX_WIDTH = 480     # kode M* hanya masuk "HP" kalau frame-nya selebar ini atau kurang (M3 menu akun adalah layar desktop 1440 px)
BOARD_MAX_SIDE = 8192  # sisi terpanjang board.png; skala render dipilih otomatis supaya tidak lebih dari ini
OVERVIEW_WIDTH = 4000  # lebar maksimal screens-overview.png

# (nama kelompok, aturan). Aturan menerima (huruf, nomor, akhiran, lebar_frame_pertama). Urutan = urutan kelompok di galeri.
GROUPS = [
    ("Alur utama", lambda L, n, suf, w: L == "s" and n in (1, 2, 3)),
    ("Panel persetujuan", lambda L, n, suf, w: L == "s" and (9 <= n <= 14 or (n == 5 and suf == "b"))),
    ("Kasus khusus", lambda L, n, suf, w: L == "s" and 15 <= n <= 19),
    ("Masuk dan pengaturan", lambda L, n, suf, w: L == "s" and n in (7, 8)),
    ("Proses dan halaman v5 (desktop 1280, mobile 390)", lambda L, n, suf, w: L == "p"),
    ("HP", lambda L, n, suf, w: L == "m" and w is not None and w <= HP_MAX_WIDTH),
]
OTHER = "Lainnya"      # layar yang tidak cocok dengan aturan mana pun, supaya layar dari batch berikutnya tetap muncul

STEM_RE = re.compile(r"^([a-z]+)(\d+)([a-z]?)(?:[-_](.*))?$", re.I)
NAME_RE = re.compile(r"^([A-Za-z]\d+[a-z]?)\s+(.+)$")


# ------------------------------------------------------------------ bantu
def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def snapshot(d):
    """{nama berkas: (sha256, ukuran)} untuk semua berkas di folder (tidak rekursif)."""
    return {n: (sha256(os.path.join(d, n)), os.path.getsize(os.path.join(d, n))) for n in sorted(os.listdir(d)) if os.path.isfile(os.path.join(d, n))}


def png_size(path):
    with open(path, "rb") as f:
        head = f.read(24)
    if head[:8] != b"\x89PNG\r\n\x1a\n":
        return None
    return struct.unpack(">II", head[16:24])


def natural_key(stem):
    m = STEM_RE.match(stem)
    if not m:
        return ("~", 0, "", stem)
    return (m.group(1).lower(), int(m.group(2)), m.group(3).lower(), (m.group(4) or "").lower())


def sentence_from_stem(stem):
    """s15-r06-keyakinan-rendah -> "S15 · R-06 keyakinan rendah"."""
    parts = stem.split("-")
    code = parts[0][0].upper() + parts[0][1:]
    rest = [re.sub(r"^([a-z])(\d+)$", lambda m: f"{m.group(1).upper()}-{m.group(2)}", p) for p in parts[1:]]
    return code + (" · " + " ".join(rest) if rest else "")


def label_from_name(name, stem):
    m = NAME_RE.match(name or "")
    if m:
        return m.group(1), f"{m.group(1)} · {m.group(2)}", m.group(2)
    s = sentence_from_stem(stem)
    code = s.split(" · ")[0]
    return code, s, s.split(" · ", 1)[1] if " · " in s else s


def json_names(path):
    """Nama halaman dan nama frame tingkat atas dari skrip .json layar (sumber nama layar)."""
    page, frames = None, []
    for c in json.load(open(path)):
        p = c.get("params", {})
        if c.get("command") == "page.add" and page is None:
            page = p.get("name")
        if c.get("command") in ("node.create", "frame.create") and p.get("type", "frame") == "frame" and "parent" not in p and p.get("name"):
            frames.append(p["name"])
    return page, frames


def read_doc(path):
    d = json.loads(zipfile.ZipFile(path).read("document.json"))
    return d, {int(k): v for k, v in d["nodes"].items()}


# ------------------------------------------------------------------ temukan layar
def discover(screens_dir):
    files = [f for f in os.listdir(screens_dir) if f.endswith((".json", ".figcraft", ".png")) and ".run." not in f]
    stems = sorted({os.path.splitext(f)[0] for f in files}, key=natural_key)
    out = []
    for stem in stems:
        p = {e: os.path.join(screens_dir, stem + "." + e) for e in ("json", "figcraft", "png")}
        has = {e: os.path.exists(p[e]) for e in p}
        s = {"stem": stem, "paths": p, "has": has, "page": None, "frames": [], "problems": []}
        jpage, jframes = json_names(p["json"]) if has["json"] else (None, [])
        s["page"] = jpage
        if has["figcraft"]:
            doc, nodes = read_doc(p["figcraft"])
            page_id = next((i for i in doc["pages"] if jpage and nodes[i]["name"] == jpage), doc["pages"][-1])
            kids = [c for c in nodes[page_id].get("children", []) if nodes[c].get("type") == "frame"]
            for k, c in enumerate(kids):
                n = nodes[c]
                tr = n.get("transform") or [1, 0, 0, 1, 0, 0]
                name = jframes[k] if len(jframes) == len(kids) else n["name"]      # nama dari JSON; cadangan: nama di dokumen
                s["frames"].append({"id": c, "name": name, "w": n["width"], "h": n["height"], "x": tr[4], "y": tr[5]})
            s["page_id"] = page_id
            s["frames"].sort(key=lambda f: (f["x"], f["y"]))
            if not kids:
                s["problems"].append("tidak ada frame di halaman layar")
        else:
            s["problems"].append("tidak ada .figcraft: tidak bisa masuk papan")
        if not has["json"]:
            s["problems"].append("tidak ada .json")
        if not has["png"]:
            s["problems"].append("tidak ada PNG")
        name0 = (s["frames"][0]["name"] if len(s["frames"]) == 1 else (jpage or (s["frames"][0]["name"] if s["frames"] else None)))
        s["code"], s["label"], s["name"] = label_from_name(name0, stem)
        s["size"] = png_size(p["png"]) if has["png"] else None
        s["stale"] = bool(has["png"] and has["json"] and os.path.getmtime(p["png"]) < os.path.getmtime(p["json"]))
        m = STEM_RE.match(stem)
        L, n, suf = (m.group(1).lower(), int(m.group(2)), m.group(3).lower()) if m else ("", 0, "")
        w0 = s["frames"][0]["w"] if s["frames"] else (s["size"][0] if s["size"] else None)
        s["group"] = next((g for g, rule in GROUPS if rule(L, n, suf, w0)), OTHER)
        out.append(s)
    order = [g for g, _ in GROUPS] + [OTHER]
    out.sort(key=lambda s: (order.index(s["group"]), natural_key(s["stem"])))
    return out


def groups_of(screens):
    order = [g for g, _ in GROUPS] + [OTHER]
    return [(g, [s for s in screens if s["group"] == g]) for g in order if any(s["group"] == g for s in screens)]


# ------------------------------------------------------------------ papan FigCraft
def board_commands(screens):
    """Skrip lengkap papan (tanpa detach) dan tata letak: [(frame, x, y)] untuk verifikasi. Posisi semua dihitung di sini, bukan di FigCraft."""
    cmds = [{"command": "page.rename", "params": {"id": 1, "name": "Board"}}, {"command": "page.setBackground", "params": {"color": C["n200"]}}]
    labels, layout = [], []
    TITLE_H, TITLE_GAP, LABEL_H, LABEL_GAP = 40, 48, 30, 16
    gy = 0
    for g, items in groups_of([s for s in screens if s["frames"]]):
        labels.append(T("Kelompok · " + g, g, TEXT["2xl"], W_SEMI, C["n900"], x=0, y=gy))
        label_y = gy + TITLE_H + TITLE_GAP
        frame_y = label_y + LABEL_H + LABEL_GAP
        x, row_h = 0, 0
        for s in items:
            for f in s["frames"]:
                code, label, _ = label_from_name(f["name"], s["stem"])
                labels.append(T("Label · " + f["name"], label, TEXT["xl"], W_SEMI, C["n900"], x=x, y=label_y))
                cmds += [{"command": "file.open", "params": {"path": s["paths"]["figcraft"]}},
                         {"command": "page.select", "params": {"id": s["page_id"]}},
                         {"command": "select.set", "params": {"ids": [f["id"]]}},
                         {"command": "edit.copy", "params": {}},
                         {"command": "doc.switch", "params": {"index": 0}},
                         {"command": "select.none", "params": {}},
                         {"command": "edit.paste", "params": {"parent": 1, "x": x, "y": frame_y}},
                         {"command": "file.close", "params": {"index": 1, "force": True}}]
                layout.append({"stem": s["stem"], "name": f["name"], "x": x, "y": frame_y, "w": f["w"], "h": f["h"], "src": f})
                x += f["w"] + GAP_FRAME
                row_h = max(row_h, f["h"])
        gy = frame_y + row_h + GAP_GROUP
    cmds.append({"command": "doc.switch", "params": {"index": 0}})
    cmds += [{"command": "node.create", "params": spec} for spec in labels]
    width = max((l["x"] + l["w"] for l in layout), default=0)
    return cmds, layout, (width, gy - GAP_GROUP)


def build_board(screens, out_dir, work):
    cmds, layout, (bw, bh) = board_commands(screens)
    stage = os.path.join(work, "board-stage.figcraft")
    find = [{"command": "node.find", "params": {"root": 1, "type": "INSTANCE"}}]
    detached = 0
    for rnd in range(16):                                                      # putaran detach: instance bersarang baru muncul setelah induknya dilepas
        run_script(cmds, None, stage)                                          # tahap: jalankan skrip sejauh ini dari nol
        ids = run_script(find, stage, os.path.join(work, "board-find.figcraft"))[0]["result"]["ids"]
        if not ids:
            break
        cmds = cmds + [{"command": "component.detach", "params": {"ids": ids}}]
        detached += len(ids)
    else:
        raise SystemExit("instance di papan tidak habis setelah 16 putaran detach")
    script = os.path.join(out_dir, "board.json")
    with open(script, "w") as f:
        json.dump(cmds, f, ensure_ascii=False, indent=1)
        f.write("\n")
    out = os.path.join(out_dir, "board.figcraft")
    # tahap akhir: jalankan board.json dari nol, persis seperti orang lain akan menjalankannya
    p = subprocess.run([FC, "run", script, "--out", out], capture_output=True, text=True)
    if p.returncode != 0:
        raise SystemExit("board.json gagal dijalankan:\n" + (p.stdout + p.stderr)[-1500:])
    left = run_script([{"command": "node.find", "params": {"root": 1, "type": "INSTANCE"}}], out, os.path.join(work, "board-find2.figcraft"))[0]["result"]["ids"]
    if left:
        raise SystemExit(f"masih ada {len(left)} instance di board.figcraft setelah detach")
    scale = round(min(1.0, BOARD_MAX_SIDE / max(bw, bh)), 3)
    png = os.path.join(out_dir, "board.png")
    subprocess.run([FC, "render", out, "-o", png, "--page", "Board", "--scale", str(scale)], check=True, capture_output=True)
    return {"commands": len(cmds), "detached": detached, "frames": len(layout), "size": (bw, bh), "scale": scale, "layout": layout}


def verify_board(board, screens, work):
    """Ekspor tiap frame papan (skala 1) dan bandingkan dengan PNG aslinya. Hasil: [(nama, status, detail)]."""
    from PIL import Image, ImageChops
    d, nodes = read_doc(os.path.join(os.path.dirname(work), "board.figcraft"))
    page = next(i for i in d["pages"] if nodes[i]["name"] == "Board")
    by_name = {nodes[c]["name"]: c for c in nodes[page].get("children", []) if nodes[c].get("type") == "frame"}
    stems = {s["stem"]: s for s in screens}
    res = []
    for l in board["layout"]:
        c = by_name.get(l["name"])
        if c is None:
            res.append((l["name"], "HILANG", "frame tidak ada di board.figcraft")); continue
        tr = nodes[c].get("transform") or [1, 0, 0, 1, 0, 0]
        pos_ok = abs(tr[4] - l["x"]) < 0.5 and abs(tr[5] - l["y"]) < 0.5
        tmp = os.path.join(work, "v.png")
        subprocess.run([FC, "export", os.path.join(os.path.dirname(work), "board.figcraft"), "--page", "Board", "--node", str(c), "-o", tmp, "--scale", "1"], check=True, capture_output=True)
        s = stems[l["stem"]]
        if not s["has"]["png"]:
            res.append((l["name"], "TANPA-PNG", "tidak ada PNG asli untuk dibandingkan")); continue
        a = Image.open(tmp).convert("RGB")
        o = Image.open(s["paths"]["png"]).convert("RGB")
        box = (int(round(l["src"]["x"])), int(round(l["src"]["y"])), int(round(l["src"]["x"])) + a.size[0], int(round(l["src"]["y"])) + a.size[1])
        if box[2] > o.size[0] or box[3] > o.size[1]:
            res.append((l["name"], "UKURAN", f"ekspor {a.size} tidak muat di PNG asli {o.size}")); continue
        diff = ImageChops.difference(a, o.crop(box))
        bbox = diff.getbbox()
        if bbox is None:
            res.append((l["name"], "IDENTIK" if pos_ok else "POSISI", "0 piksel beda"))
        else:
            hist = diff.convert("L").histogram()
            px, mx = sum(hist[1:]), max(i for i, n in enumerate(hist) if n)
            pct = 100 * px / (a.size[0] * a.size[1])
            # SERUPA: selisih anti-aliasing/pembulatan sub-piksel (tag "contoh", garis tepi); diuji sama tanpa detach, jadi bukan akibat detach
            res.append((l["name"], "SERUPA" if (pct <= 0.5 and mx <= 32 and pos_ok) else "BEDA", f"{px} piksel beda ({pct:.3f}%), selisih terbesar {mx}/255, di kotak {bbox}"))
        os.remove(tmp)
    return res


# ------------------------------------------------------------------ index.html
MONTHS = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"]


def stamp():
    n = datetime.datetime.now()
    return f"{n.day} {MONTHS[n.month - 1]} {n.year}, {n.hour:02d}.{n.minute:02d}"


def rgba(hex_, a):
    h = hex_.lstrip("#")
    return f"rgba({int(h[0:2], 16)},{int(h[2:4], 16)},{int(h[4:6], 16)},{a})"


HTML = """<!DOCTYPE html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Layar Clockwork</title>
<style>
:root{color-scheme:light;--bg:%(n50)s;--surf:%(n0)s;--sunk:%(n100)s;--line:%(n200)s;--n400:%(n400)s;--muted:%(n600)s;--n800:%(n800)s;--ink:%(n900)s;
--blue:%(blue)s;--blueT:%(tol_blue)s;--yelTint:%(tint_yellow)s;--yelT:%(tol_yellow)s;--scrim:%(scrim)s}
*{box-sizing:border-box;min-width:0}
body{margin:0;background:var(--bg);color:var(--ink);font:400 16px/1.5 "Plus Jakarta Sans",system-ui,sans-serif}
h1,h2{margin:0;font-weight:600}
button{font:inherit;color:inherit;cursor:pointer}
button:focus-visible,a:focus-visible{outline:2px solid var(--blue);outline-offset:2px}
.bar{position:sticky;top:0;z-index:5;background:var(--surf);border-bottom:1px solid var(--line);padding:16px 32px}
.bar h1{font-size:24px;line-height:32px}
.bar p{margin:0;font-size:14px;color:var(--muted)}
.filters{display:flex;flex-wrap:wrap;gap:8px;margin-top:12px}
.chip{height:36px;padding:0 16px;border-radius:999px;border:1px solid var(--line);background:var(--surf);font-size:14px;font-weight:600;color:var(--n800)}
.chip span{font-weight:400;color:var(--muted);margin-left:4px}
.chip[aria-pressed=true]{background:var(--ink);border-color:var(--ink);color:var(--surf)}
.chip[aria-pressed=true] span{color:var(--line)}
main{padding:24px 32px 48px}
section{margin-bottom:48px}
section[hidden]{display:none}
section h2{font-size:20px;line-height:28px;margin-bottom:12px}
section h2 span{font-weight:400;color:var(--muted);font-size:14px;margin-left:8px}
.grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(var(--min,320px),1fr));gap:24px}
figure{margin:0;background:var(--surf);border:1px solid var(--line);border-radius:8px;padding:12px}
.thumb{display:block;width:100%%;aspect-ratio:4/3;padding:0;border:0;border-radius:4px;background:var(--sunk);overflow:hidden}
.thumb img{width:100%%;height:100%%;object-fit:contain;display:block}
.none{display:grid;place-items:center;width:100%%;height:100%%;font-size:14px;color:var(--muted)}
figcaption{margin-top:12px;font-size:14px;color:var(--n800)}
figcaption b{display:block;font-weight:600;color:var(--ink);font-size:16px}
.tag{display:inline-block;margin-top:4px;padding:0 8px;border-radius:999px;background:var(--yelTint);color:var(--yelT);font-size:12px;font-weight:600;line-height:20px}
.tag.err{background:var(--sunk);color:var(--n800)}
#lb{position:fixed;inset:0;z-index:20;background:var(--scrim);display:flex;flex-direction:column}
#lb[hidden]{display:none}
.lbbar{display:flex;gap:16px;align-items:center;padding:12px 16px;background:var(--surf);border-bottom:1px solid var(--line)}
.lbbar .t{flex:1;font-size:14px;color:var(--n800)}
.lbbar .t b{font-weight:600;color:var(--ink)}
.lbbar button,.lbbar a{height:36px;padding:0 16px;border-radius:999px;border:1px solid var(--line);background:var(--surf);font-size:14px;font-weight:600;color:var(--n800);display:inline-flex;align-items:center;text-decoration:none}
.lbbody{flex:1;overflow:auto;padding:24px;display:flex}
.lbbody img{margin:auto;display:block;background:var(--surf);max-width:none;flex:none}
.lbbody img.fit{max-width:100%%;height:auto}
.empty{padding:48px 0;color:var(--muted)}
</style>
</head>
<body>
<header class="bar"><h1>Layar Clockwork</h1><p id="meta"></p>
<nav class="filters" id="filters" aria-label="Saring kelompok"></nav></header>
<main id="main"></main>
<div id="lb" hidden role="dialog" aria-modal="true" aria-label="Pratinjau layar">
<div class="lbbar"><button id="prev" type="button" aria-label="Layar sebelumnya">&larr;</button><button id="next" type="button" aria-label="Layar berikutnya">&rarr;</button>
<div class="t" id="cap"></div><button id="fit" type="button">Pas layar</button><a id="raw" target="_blank" rel="noopener">Buka PNG</a><button id="close" type="button">Tutup (Esc)</button></div>
<div class="lbbody" id="body"></div></div>
<script id="data" type="application/json">%(data)s</script>
<script>
(function () {
  var D = JSON.parse(document.getElementById('data').textContent), S = D.screens, filter = 'all', cur = -1, opener = null;
  var $ = function (id) { return document.getElementById(id); };
  var esc = function (s) { return String(s).replace(/[&<>"']/g, function (c) { return {'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]; }); };
  function tags(s) {
    var t = '';
    if (s.stale) t += '<span class="tag">perlu render ulang</span> ';
    if (!s.png) t += '<span class="tag err">tanpa PNG</span> ';
    if (s.problems.length && s.png) t += '<span class="tag err">' + esc(s.problems.join(', ')) + '</span>';
    return t;
  }
  function draw() {
    var main = $('main'), h = '';
    D.groups.forEach(function (g) {
      var items = S.map(function (s, i) { return [s, i]; }).filter(function (p) { return p[0].group === g.name; });
      h += '<section data-g="' + esc(g.name) + '"><h2>' + esc(g.name) + '<span>' + items.length + ' layar</span></h2><div class="grid" style="--min:' + g.min + 'px">';
      items.forEach(function (p) {
        var s = p[0];
        h += '<figure><button class="thumb" type="button" data-i="' + p[1] + '" aria-label="Lihat ' + esc(s.label) + '">' +
          (s.png ? '<img loading="lazy" src="' + esc(s.png) + '" alt="' + esc(s.label) + '">' : '<span class="none">Tanpa PNG</span>') +
          '</button><figcaption><b>' + esc(s.code) + '</b>' + esc(s.name) + '<br>' + tags(s) + '</figcaption></figure>';
      });
      h += '</div></section>';
    });
    main.innerHTML = h;
    var f = '<button class="chip" type="button" data-f="all" aria-pressed="true">Semua<span>' + S.length + '</span></button>';
    D.groups.forEach(function (g) { f += '<button class="chip" type="button" data-f="' + esc(g.name) + '" aria-pressed="false">' + esc(g.name) + '<span>' + g.count + '</span></button>'; });
    $('filters').innerHTML = f;
    var stale = S.filter(function (s) { return s.stale; }).length, none = S.filter(function (s) { return !s.png; }).length;
    $('meta').textContent = S.length + ' layar, dibuat ' + D.generated + (stale ? ', ' + stale + ' perlu render ulang' : '') + (none ? ', ' + none + ' tanpa PNG' : '') + '.';
    apply();
  }
  function apply() {
    document.querySelectorAll('.chip').forEach(function (b) { b.setAttribute('aria-pressed', String(b.getAttribute('data-f') === filter)); });
    document.querySelectorAll('section').forEach(function (s) { s.hidden = !(filter === 'all' || s.getAttribute('data-g') === filter); });
  }
  function visible() { return S.map(function (s, i) { return i; }).filter(function (i) { return filter === 'all' || S[i].group === filter; }); }
  function show(i) {
    cur = i; var s = S[i], v = visible(), pos = v.indexOf(i) + 1;
    $('cap').innerHTML = '<b>' + esc(s.label) + '</b> &middot; ' + (s.w ? s.w + '&times;' + s.h + ' px &middot; ' : '') + pos + ' / ' + v.length + (s.stale ? ' &middot; perlu render ulang (PNG lebih lama daripada JSON)' : '');
    $('body').innerHTML = s.png ? '<img src="' + esc(s.png) + '" alt="' + esc(s.label) + '">' : '<p class="empty">Layar ini belum punya PNG.</p>';
    $('raw').style.display = s.png ? '' : 'none'; if (s.png) $('raw').href = s.png;
    $('fit').textContent = 'Pas layar';
  }
  function open(i) { opener = document.activeElement; $('lb').hidden = false; show(i); $('close').focus(); }
  function close() { $('lb').hidden = true; cur = -1; if (opener) opener.focus(); }
  function step(d) { var v = visible(), p = v.indexOf(cur); if (p < 0) return; show(v[(p + d + v.length) %% v.length]); }
  document.addEventListener('click', function (e) {
    var t = e.target.closest ? e.target.closest('[data-i],[data-f]') : null;
    if (t && t.hasAttribute('data-i')) return open(+t.getAttribute('data-i'));
    if (t && t.hasAttribute('data-f')) { filter = t.getAttribute('data-f'); return apply(); }
    if (e.target === $('lb') || e.target === $('body')) close();
  });
  $('close').addEventListener('click', close); $('prev').addEventListener('click', function () { step(-1); }); $('next').addEventListener('click', function () { step(1); });
  $('fit').addEventListener('click', function () { var im = $('body').querySelector('img'); if (!im) return; var f = im.classList.toggle('fit'); this.textContent = f ? 'Ukuran asli' : 'Pas layar'; });
  document.addEventListener('keydown', function (e) {
    if ($('lb').hidden) return;
    if (e.key === 'Escape') close(); else if (e.key === 'ArrowLeft') { e.preventDefault(); step(-1); } else if (e.key === 'ArrowRight') { e.preventDefault(); step(1); }
    else if (e.key === 'Tab') { var f = [].slice.call($('lb').querySelectorAll('button,a')).filter(function (x) { return x.offsetParent; }), a = f[0], z = f[f.length - 1];
      if (e.shiftKey && document.activeElement === a) { e.preventDefault(); z.focus(); } else if (!e.shiftKey && document.activeElement === z) { e.preventDefault(); a.focus(); } }
  });
  draw();
})();
</script>
</body>
</html>
"""


def build_html(screens, out_dir, screens_dir):
    rel = os.path.relpath(screens_dir, out_dir)
    data = {"generated": stamp(),
            "groups": [{"name": g, "count": len(items), "min": 200 if g == "HP" else 320} for g, items in groups_of(screens)],
            "screens": [{"stem": s["stem"], "group": s["group"], "code": s["code"], "name": s["name"], "label": s["label"],
                         "png": f"{rel}/{s['stem']}.png" if s["has"]["png"] else None, "w": s["size"][0] if s["size"] else None, "h": s["size"][1] if s["size"] else None,
                         "stale": s["stale"], "problems": s["problems"]} for s in screens]}
    blob = json.dumps(data, ensure_ascii=False).replace("</", "<\\/")
    page = HTML % {**C, "scrim": rgba(C["n900"], 0.8), "data": blob}
    with open(os.path.join(out_dir, "index.html"), "w", encoding="utf-8") as f:
        f.write(page)


# ------------------------------------------------------------------ screens-overview.png
def load_font(size, weight):
    from PIL import ImageFont
    cands = []
    try:
        cands.append(subprocess.run(["fc-match", "-f", "%{file}", "Plus Jakarta Sans"], capture_output=True, text=True).stdout.strip())
    except OSError:
        pass
    cands += [os.path.expanduser("~/.local/share/fonts/PlusJakartaSans.ttf"), "/usr/share/fonts/dejavu-sans-fonts/DejaVuSans.ttf"]
    for p in cands:
        if p and os.path.exists(p):
            try:
                f = ImageFont.truetype(p, size)
                try:
                    f.set_variation_by_axes([weight])
                except Exception:
                    pass
                return f
            except OSError:
                continue
    return ImageFont.load_default(size)


def wrap(draw, text, font, width):
    words, lines, cur = text.split(), [], ""
    for w in words:
        t = (cur + " " + w).strip()
        if draw.textlength(t, font=font) <= width or not cur:
            cur = t
        else:
            lines.append(cur); cur = w
    return lines + ([cur] if cur else [])


def build_overview_png(screens, out_dir):
    from PIL import Image, ImageDraw
    W, M, GAP, COLS = OVERVIEW_WIDTH, 96, 56, 4
    tile = (W - 2 * M - (COLS - 1) * GAP) // COLS          # lebar layar desktop 1440 px -> tile; layar HP memakai skala yang sama
    scale = tile / 1440
    f_title, f_group, f_code, f_name, f_tag = load_font(72, 600), load_font(52, 600), load_font(30, 600), load_font(28, 400), load_font(24, 600)
    hexc = lambda h: tuple(int(h.lstrip("#")[i:i + 2], 16) for i in (0, 2, 4))
    probe = ImageDraw.Draw(Image.new("RGB", (10, 10)))
    placed, y = [], M
    head_y = y
    y += 72 + 16 + 36 + 72                                   # judul + keterangan
    group_pos = []
    for g, items in groups_of(screens):
        group_pos.append((g, y, len(items)))
        y += 52 + 40
        x, row_h, row_items = M, 0, []
        def flush():
            nonlocal y, row_h, row_items
            for it in row_items:
                it["y"] = y
            y += row_h + GAP; row_h = 0; row_items = []
        for s in items:
            tw, th = (round(s["size"][0] * scale), round(s["size"][1] * scale)) if s["size"] else (tile, round(tile * 0.625))
            slot = max(tw, 360)
            lines = wrap(probe, s["name"], f_name, slot)
            lab_h = 34 + 36 * len(lines) + (40 if (s["stale"] or not s["has"]["png"]) else 0) + 8
            if x + slot > W - M + 1 and row_items:
                flush(); x = M
            it = {"s": s, "x": x, "tw": tw, "th": th, "slot": slot, "lines": lines, "lab_h": lab_h}
            row_items.append(it); placed.append(it)
            row_h = max(row_h, th + 16 + lab_h)
            x += slot + GAP
        flush()
        y += 48
    H = y + M - GAP
    img = Image.new("RGB", (W, H), hexc(C["n50"]))
    d = ImageDraw.Draw(img)
    d.text((M, head_y), "Layar Clockwork", font=f_title, fill=hexc(C["n900"]))
    n_stale = sum(1 for s in screens if s["stale"]); n_none = sum(1 for s in screens if not s["has"]["png"])
    sub = f"{len(screens)} layar · dibuat {stamp()}" + (f" · {n_stale} perlu render ulang" if n_stale else "") + (f" · {n_none} tanpa PNG" if n_none else "")
    d.text((M, head_y + 72 + 16), sub, font=f_name, fill=hexc(C["n600"]))
    for g, gy, n in group_pos:
        d.text((M, gy), g, font=f_group, fill=hexc(C["n900"]))
        d.text((M + d.textlength(g, font=f_group) + 24, gy + 18), f"{n} layar", font=f_name, fill=hexc(C["n600"]))
        d.line([(M, gy + 52 + 14), (W - M, gy + 52 + 14)], fill=hexc(C["n200"]), width=2)
    for it in placed:
        s, x, y0, tw, th = it["s"], it["x"], it["y"], it["tw"], it["th"]
        if s["has"]["png"]:
            im = Image.open(s["paths"]["png"]).convert("RGB").resize((tw, th), Image.LANCZOS)
            img.paste(im, (x, y0))
        else:
            d.rectangle([x, y0, x + tw, y0 + th], fill=hexc(C["n100"]))
            d.text((x + tw // 2, y0 + th // 2), "Tanpa PNG", font=f_name, fill=hexc(C["n600"]), anchor="mm")
        d.rectangle([x, y0, x + tw, y0 + th], outline=hexc(C["n200"]), width=2)
        ty = y0 + th + 16
        d.text((x, ty), s["code"], font=f_code, fill=hexc(C["n900"]))
        for k, line in enumerate(it["lines"]):
            d.text((x, ty + 34 + 36 * k), line, font=f_name, fill=hexc(C["n800"]))
        if s["stale"] or not s["has"]["png"]:
            txt = "perlu render ulang" if s["stale"] else "tanpa PNG"
            tw2 = d.textlength(txt, font=f_tag) + 32
            ty2 = ty + 34 + 36 * len(it["lines"]) + 8
            d.rounded_rectangle([x, ty2, x + tw2, ty2 + 32], radius=16, fill=hexc(C["tint_yellow"]))
            d.text((x + 16, ty2 + 16), txt, font=f_tag, fill=hexc(C["tol_yellow"]), anchor="lm")
    out = os.path.join(out_dir, "screens-overview.png")
    img.save(out, optimize=True)
    return (W, H)


# ------------------------------------------------------------------ utama
def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--screens", default=os.path.join(DESIGN, "screens"))
    ap.add_argument("--out", default=os.path.join(DESIGN, "overview"))
    ap.add_argument("--only", choices=["board", "html", "png"])
    ap.add_argument("--no-verify", action="store_true")
    a = ap.parse_args()
    screens_dir, out_dir = os.path.abspath(a.screens), os.path.abspath(a.out)
    os.makedirs(out_dir, exist_ok=True)
    work = os.path.join(out_dir, ".build")                  # berkas sementara tetap di dalam ~/techleague
    os.makedirs(work, exist_ok=True)
    before = snapshot(screens_dir)
    screens = discover(screens_dir)
    do = lambda k: a.only in (None, k)

    if do("board"):
        b = build_board([s for s in screens if s["has"]["figcraft"]], out_dir, work)
        print(f"board: {b['frames']} frame, {b['detached']} instance dilepas, {b['commands']} perintah, {int(b['size'][0])}×{int(b['size'][1])} px, board.png skala {b['scale']}")
        if not a.no_verify:
            res = verify_board(b, screens, work)
            n_id = sum(1 for r in res if r[1] == "IDENTIK"); n_sim = sum(1 for r in res if r[1] == "SERUPA")
            bad = [r for r in res if r[1] not in ("IDENTIK", "SERUPA")]
            print(f"verifikasi papan vs PNG asli ({len(res)} frame): {n_id} identik piksel demi piksel, {n_sim} serupa (selisih anti-aliasing kecil), {len(bad)} bermasalah")
            for r in res:
                if r[1] != "IDENTIK":
                    print("  ", *r)
            if bad:
                raise SystemExit("verifikasi papan gagal")
    if do("html"):
        build_html(screens, out_dir, screens_dir)
        print("index.html ditulis")
    if do("png"):
        w, h = build_overview_png(screens, out_dir)
        print(f"screens-overview.png: {w}×{h} px")

    after = snapshot(screens_dir)
    if before != after:
        changed = sorted(set(before) ^ set(after) | {k for k in before if k in after and before[k] != after[k]})
        raise SystemExit("PERINGATAN: isi screens/ berubah selama skrip jalan: " + ", ".join(changed))
    with open(os.path.join(out_dir, "screens.sha256"), "w") as f:
        for n, (h, _sz) in after.items():
            f.write(f"{h}  {n}\n")
    shutil.rmtree(work, ignore_errors=True)
    # ringkasan
    print(f"\n{len(screens)} layar (screens/ tidak berubah: {len(after)} berkas, checksum sama sebelum dan sesudah)")
    for g, items in groups_of(screens):
        print(f"  {g}: {len(items)}  [{', '.join(s['stem'] for s in items)}]")
    stale = [s["stem"] for s in screens if s["stale"]]
    nopng = [s["stem"] for s in screens if not s["has"]["png"]]
    nofig = [s["stem"] for s in screens if not s["has"]["figcraft"]]
    print("PNG basi (lebih lama daripada JSON):", stale or "tidak ada")
    print("tanpa PNG:", nopng or "tidak ada", "| tanpa .figcraft (tidak masuk papan):", nofig or "tidak ada")


if __name__ == "__main__":
    main()
