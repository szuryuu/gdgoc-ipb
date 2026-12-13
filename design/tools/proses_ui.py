"""proses_ui — mengisi daftar tahap Proses dengan INSTANCE ProcessStage / ProcessStep / ProcessRound (dipakai gen_screens, gen_kondisi, gen_proses)."""
from dsl import *

def proses_list(s, parent, rounds, hp=False):
    """Isi kartu daftar tahap. rounds: keluaran proses_data (daftar putaran -> tahap -> langkah)."""
    b = s.b
    first = True
    for rd in rounds:
        if rd.get("judul"):
            s.inst("ProcessRound", parent, {"Judul": rd["judul"]}, sizingH="fill")
            first = False
        for stg in rd["tahap"]:
            kata = stg.get("kata") or {"Selesai": "Selesai", "Berjalan": "Berjalan", "Menunggu": "Menunggu kamu", "Gagal": "Gagal", "Dilewati": "Dilewati",
                                        "Kedaluwarsa": "Kedaluwarsa", "Belum": "Belum dimulai"}[stg["status"]]
            sp = {"Status": stg["status"], "Judul": f'{stg["no"]}. {stg["judul"]}', "Kata": kata, "Sisa": stg["sisa"]}
            if stg.get("tag"):
                sp.update({"TampilTag": True, "Tag": stg["tag"]})
            i = s.inst("ProcessStage", parent, sp, sizingH="fill")
            if first and stg["status"] != "Menunggu":
                b.do("node.set", {"ids": [i], "strokeTopWeight": 0})
            first = False
            if not stg["steps"] or not stg["open"]:
                continue
            b.do("node.set", {"ids": s.named(i, "Panah"), "rotation": 180})
            for st in stg["steps"]:
                r = b.do("instance.slotInsert", {"id": i, "slot": "Langkah", "component": s.c["ProcessStep"]})["id"]
                props = {"Jenis": st["kind"], "Status": st["status"], "Layout": "HP" if hp else "Desktop", "Label": st["label"], "KataStatus": st["kata"], "Waktu": st["waktu"] or "", "Detail": bool(st["detail"])}
                for k, v in (("Tool", st["tool"]), ("Param", st["param"]), ("Hasil", st["hasil"]), ("Kode", st["kode"]), ("Gerbang", st["gate"])):
                    if v:
                        props[k] = v
                s.set_props([r], props)
                b.do("node.set", {"ids": [r], "sizingH": "fill"})
                if st["detail"]:
                    b.do("node.set", {"ids": s.named(r, "PanahLangkah"), "rotation": 180})
                    for nm, key in (("BarisGerbang", "gate"), ("BarisTool", "tool"), ("BarisParam", "param"), ("BarisHasil", "hasil"), ("BarisKode", "kode")):
                        if not st[key]:
                            s.hide(r, nm)
                if not st["waktu"]:
                    s.hide(r, "Waktu")


def detail_on(rounds, no, steps=None):
    """Buka detail teknis langkah di tahap `no` (semua langkah, atau yang disebut)."""
    for rd in rounds:
        for stg in rd["tahap"]:
            if stg["no"] == no and stg["steps"]:
                stg["open"] = True
                for k, st in enumerate(stg["steps"]):
                    if steps is None or k in steps:
                        st["detail"] = True
    return rounds


