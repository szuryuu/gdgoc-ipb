"""fcb — pembangun skrip figcraft yang bisa membaca id hasil perintah.

Masalah: `figcraft-cli run` tidak bisa merujuk id hasil antar-langkah, padahal instance.create,
node.reparent, component.addProperty dkk butuh id. Solusi: Builder menjalankan perintah per potongan
(chunk), menyimpan dokumen antar-potongan, membaca id dari hasil, lalu menanamkan id itu ke perintah
berikutnya. Berkas JSON akhir = semua perintah berurutan dengan id sudah tertanam; hasilnya
diverifikasi ulang dengan satu kali `run` dari awal (verify()).

Konsekuensi: id tertanam hanya valid terhadap berkas --in yang sama. Ubah berkas dasar -> bangun ulang
skrip (jalankan generatornya lagi). Selalu pakai `ids` eksplisit, jangan bergantung pada seleksi,
karena seleksi hilang antar-potongan.
"""
import json, os, subprocess, shutil

FC = "figcraft-cli"


class BuildError(Exception):
    pass


def run_script(cmds, in_path, out_path):
    """Jalankan satu skrip; kembalikan list hasil per langkah (dict JSON). Raise kalau gagal."""
    script = out_path + ".run.json"
    with open(script, "w") as f:
        json.dump(cmds, f)
    args = [FC, "run", script]
    if in_path:
        args += ["--in", in_path]
    args += ["--out", out_path]
    p = subprocess.run(args, capture_output=True, text=True)
    lines = [json.loads(l) for l in p.stdout.splitlines() if l.startswith("{")]
    if p.returncode != 0:
        bad = [l for l in lines if not l.get("ok")]
        raise BuildError(f"figcraft run gagal: {bad or p.stderr}")
    os.remove(script)
    return lines


class Builder:
    def __init__(self, base, workdir):
        self.base = base
        self.workdir = workdir
        os.makedirs(workdir, exist_ok=True)
        self.cmds = []          # semua perintah (untuk berkas akhir)
        self.results = []       # hasil tiap perintah (sejajar dengan cmds)
        self.stage = base       # berkas dokumen terakhir
        self.pending = []
        self.k = 0
        if base is None:
            self.cmd("file.new", {})

    def cmd(self, command, params=None):
        """Tambah perintah; kembalikan indeksnya."""
        c = {"command": command, "params": params or {}}
        self.cmds.append(c)
        self.pending.append(c)
        return len(self.cmds) - 1

    def sync(self):
        if not self.pending:
            return
        self.k += 1
        out = os.path.join(self.workdir, f"stage{self.k}.figcraft")
        lines = run_script(self.pending, self.stage, out)
        if self.stage and self.stage != self.base and os.path.exists(self.stage):
            os.remove(self.stage)
        self.results += [l.get("result") for l in lines]
        self.stage = out
        self.pending = []

    def do(self, command, params=None):
        """Jalankan sekarang dan kembalikan hasilnya (untuk mengambil id)."""
        i = self.cmd(command, params)
        self.sync()
        return self.results[i]

    def create(self, params):
        """node.create -> {id, children:[...]}"""
        return self.do("node.create", params)

    def components(self):
        """{nama: id} semua komponen/set di dokumen (nama unik)."""
        out = {}
        for c in self.do("component.list", {}):
            if c["type"] == "COMPONENT_SET" or "=" not in c["name"]:
                out[c["name"]] = c["id"]
        return out

    def find(self, root, **kw):
        return self.do("node.find", {"root": root, **kw})["ids"]

    def save_script(self, path):
        with open(path, "w") as f:
            json.dump(self.cmds, f, ensure_ascii=False, indent=1)
            f.write("\n")

    def finish(self, script_path, out_figcraft):
        """Tulis skrip akhir, jalankan sekali dari awal, pastikan hasil identik dengan hasil bertahap."""
        self.sync()
        self.save_script(script_path)
        lines = run_script(self.cmds, self.base, out_figcraft)
        got = [l.get("result") for l in lines]
        if got != self.results:
            diff = [i for i, (a, b) in enumerate(zip(got, self.results)) if a != b]
            raise BuildError(f"verifikasi gagal: hasil run penuh beda dari run bertahap di langkah {diff[:5]}")
        return len(self.cmds)

    def cleanup(self):
        shutil.rmtree(self.workdir, ignore_errors=True)
