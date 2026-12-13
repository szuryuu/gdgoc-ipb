"""comp — membuat komponen/set varian dengan property teks lewat Builder."""
from dsl import *


def make_component(b, spec, x, y):
    s = dict(spec, x=x, y=y)
    res = b.create(s)
    return res["id"], idmap(s, res)


def make_set(b, set_name, prop, variants, x, y, text_props=None, gap=32, direction="horizontal", bool_props=None):
    """variants: [(nilai, spec_komponen)]. text_props: {nama_property: (default, nama_layer)}.
    Mengembalikan (id_set, [id_varian], [peta_nama_layer_per_varian])."""
    ids, maps, cx = [], [], x
    for val, spec in variants:
        s = dict(spec, name=val if prop is None else f"{prop}={val}", x=cx, y=y)   # prop=None: val = nama varian lengkap ("A=1, B=2")
        res = b.create(s)
        ids.append(res["id"]); maps.append(idmap(s, res)); cx += 400
    set_id = b.do("component.combineVariants", {"ids": ids})["id"]
    b.do("object.rename", {"ids": [set_id], "name": set_name})
    b.do("node.set", {"ids": [set_id], "fill": "none", "stroke": "none", "layout": direction, "gap": gap,
                      "padding": SP["6"], "cornerRadius": 0, "sizingH": "hug", "sizingV": "hug", "crossAlign": "min"})
    for pname, (default, layer) in (text_props or {}).items():
        b.do("component.addProperty", {"id": set_id, "name": pname, "type": "text", "default": default})
        for m in maps:
            b.do("component.bindProperty", {"layer": one(m, layer), "property": pname, "field": "characters"})
    for pname, (default, layer) in (bool_props or {}).items():
        b.do("component.addProperty", {"id": set_id, "name": pname, "type": "boolean", "default": default})
        for m in maps:
            b.do("component.bindProperty", {"layer": one(m, layer), "property": pname, "field": "visible"})
    return set_id, ids, maps


def bold(b, text_id, start, end, weight=W_SEMI):
    """Tebalkan sebagian karakter (end tidak ikut) dalam satu layer teks."""
    b.do("node.set", {"ids": [text_id], "fontWeight": weight, "start": start, "end": end})


def size_of(b, node_id):
    r = b.do("node.get", {"id": node_id, "fields": ["width", "height"]})
    return r["width"], r["height"]


def set_text_in(b, root, name, text):
    """Timpa teks layer bernama `name` (persis) di dalam `root` (instance bersarang di dalam main)."""
    for i in b.find(root, type="text", name=name):
        if b.do("node.get", {"id": i, "fields": ["name"]})["name"] == name:
            b.do("node.set", {"ids": [i], "characters": text})
            return i
    raise KeyError(name)
