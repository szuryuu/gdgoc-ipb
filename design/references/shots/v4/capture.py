#!/usr/bin/env python3
"""Ambil screenshot semua kondisi prototipe (http://localhost:8765) ke folder ini. Pakai agent-browser.
Jalankan prototipe dulu:  cd design/references/prototipe && python3 -m http.server 8765
Pakai:  AGENT_BROWSER_SESSION=<id> python3 capture.py [nama ...]"""
import json, os, subprocess, sys, time
OUT = os.path.dirname(os.path.abspath(__file__))
URL = "http://localhost:8765/"
def ab(*a):
    p = subprocess.run(["agent-browser", *a], capture_output=True, text=True)
    return p.stdout.strip()
def js(code): return ab("eval", code)
def sleep(s): time.sleep(s)
def vp(w, h): ab("set", "viewport", str(w), str(h))
def shot(name, full=False):
    ab("screenshot", os.path.join(OUT, name + ".png"), *(["--full"] if full else []))
def go(text, flags=None, wait=1.5):
    """Buka daftar kondisi, klik tautan bernama `text` (flags: timpa data-flags), tunggu."""
    ab("open", URL + f"?t={int(time.time()*1000)}#/kondisi"); sleep(1.0)   # muat ulang penuh: buang render tertunda dari halaman sebelumnya
    fl = "" if flags is None else f"a.dataset.flags={json.dumps(flags)};"
    r = js(f"(()=>{{const a=[...document.querySelectorAll('.cond-list a')].find(a=>a.textContent.trim()==={json.dumps(text)});if(!a)return 'TIDAK ADA';{fl}a.click();return 'ok'}})()")
    if "TIDAK ADA" in r: print("!! tautan tidak ada:", text)
    sleep(wait)
def click(sel, wait=0.8):
    js(f"document.querySelector({json.dumps(sel)})&&document.querySelector({json.dumps(sel)}).click()"); sleep(wait)
def clicktext(txt, wait=0.8):
    js(f"[...document.querySelectorAll('button,a')].find(b=>b.textContent.trim().includes({json.dumps(txt)}))?.click()"); sleep(wait)

def desk(w=1440, h=900): vp(w, h)

S = {}
def reg(f): S[f.__name__] = f; return f

@reg
def antrean():
    desk(); go("Antrean normal"); shot("s1b-antrean"); shot("s1b-antrean-full", True)
@reg
def antrean_kosong():
    go("Antrean kosong"); shot("s20-antrean-kosong"); 
@reg
def antrean_beres():
    go("Semua sudah dijawab"); shot("s21-antrean-beres"); shot("s21-antrean-beres-full", True)
@reg
def antrean_memuat():
    go("Memuat (lambat)", wait=0.7); shot("s22-antrean-memuat")
@reg
def antrean_gagal():
    go("Gagal memuat", wait=2.0); shot("s23-antrean-gagal")
@reg
def kasus_memuat():
    go("Perlu keputusan, saran banding (R-01)", flags="lambat", wait=0.8); shot("x-kasus-memuat")
@reg
def kasus_gagal():
    go("Gagal memuat kasus", wait=2.0); shot("x-kasus-gagal")
@reg
def r01():
    go("Perlu keputusan, saran banding (R-01)", wait=2.0); shot("r01-siap"); shot("r01-siap-full", True)
@reg
def r01_menyiapkan():
    go("Perlu keputusan, saran banding (R-01)", flags="lambat", wait=2.6); shot("r01-menyiapkan")
@reg
def r01_mengirim():
    go("Perlu keputusan, saran banding (R-01)", wait=2.0); js("document.querySelector('#gGo').click()"); sleep(0.25); shot("r01-mengirim"); sleep(1.5)
@reg
def r01_gagal():
    go("Persetujuan ditolak marketplace, lalu coba lagi", wait=2.0); click("#gGo", 1.5); shot("s9-r01-gagal"); shot("s9-r01-gagal-full", True)
    click("#gRetry", 1.5); shot("s10-r01-berhasil"); shot("s10-r01-berhasil-full", True)
@reg
def r01_kedaluwarsa():
    go("Persetujuan kedaluwarsa", wait=2.0); click("#gGo", 1.5); shot("s11-r01-kedaluwarsa"); shot("s11-r01-kedaluwarsa-full", True)
@reg
def r01_berubah():
    go("Kasus berubah sebelum dikirim", wait=2.0); click("#gGo", 1.5); shot("s12-r01-berubah"); shot("s12-r01-berubah-full", True)
@reg
def r04():
    go("Saran refund sebagian, nominal bisa diubah (R-04)", wait=2.0); shot("r04-siap"); shot("r04-siap-full", True)
@reg
def r04_nominal():
    go("Nominal tidak valid: kosongkan atau isi melebihi harga", wait=2.0)
    js("(()=>{const i=document.querySelector('#amtIn');i.value='90000';i.dispatchEvent(new Event('input',{bubbles:true}))})()"); sleep(1.0)
    shot("s13-r04-nominal-salah"); shot("s13-r04-nominal-salah-full", True)
@reg
def r04_menunggu():
    go("Tawaran terkirim, lalu pembeli minta nominal lain (G3)", wait=2.0); click("#gGo", 1.5); shot("s14-r04-menunggu"); shot("s14-r04-menunggu-full", True)
    click("#devCounter", 2.0); shot("s5b-r04-g3"); shot("s5b-r04-g3-full", True)
@reg
def r06():
    go("Saran belum jelas, keyakinan rendah (R-06)", wait=2.0); shot("s15-r06-rendah"); shot("s15-r06-rendah-full", True)
@reg
def r07():
    go("Tidak ada video packing (R-07)", wait=2.0); shot("s16-r07-tanpa-video"); shot("s16-r07-tanpa-video-full", True)
@reg
def r03():
    go("Perlu keputusan, saran terima, tenggat kritis (R-03)", wait=2.0); shot("r03-siap"); shot("r03-siap-full", True)
@reg
def r02_gagal():
    go("Pemeriksaan gagal di tengah jalan (R-02)", wait=1.2); shot("r02-berjalan"); sleep(4.5); shot("s17-r02-gagal"); shot("s17-r02-gagal-full", True)
@reg
def r02_selesai():
    go("Sedang dicek, langkah berjalan langsung (R-02)", wait=1.2); shot("r02-sedang-dicek"); sleep(6.5); shot("r02-selesai"); shot("r02-selesai-full", True)
@reg
def r05():
    go("Banding diproses, dengan simulasi hasil (R-05)", wait=2.0); shot("r05-diproses"); shot("r05-diproses-full", True)
    click("#devLost", 1.5); shot("s18-r05-ditolak"); shot("s18-r05-ditolak-full", True)
    go("Banding diproses, dengan simulasi hasil (R-05)", wait=2.0); click("#devWon", 1.5); shot("r05-dikabulkan"); shot("r05-dikabulkan-full", True)
@reg
def r08():
    go("Selesai, retur diterima (R-08)", wait=2.0); shot("s19-r08-selesai"); shot("s19-r08-selesai-full", True)
@reg
def r99():
    go("Kasus tidak ditemukan", wait=2.0); shot("s34-r99")
@reg
def unggah():
    go("Unggah video packing", wait=1.5); shot("unggah-kosong")
    click("#devFile", 0.6); shot("unggah-file")
    js("document.querySelector('#ord').value='123'"); click("#save", 0.6); shot("s26-unggah-salah"); 
    js("(()=>{const i=document.querySelector('#ord');i.value='261211KQ8M3T2B';i.dispatchEvent(new Event('input',{bubbles:true}))})()")
    click("#save", 1.0); shot("s27-unggah-progres"); sleep(2.5); shot("s28a-unggah-tersambung")
@reg
def unggah_nomatch():
    go("Unggah video packing", wait=1.5); click("#devFile", 0.5)
    js("(()=>{const i=document.querySelector('#ord');i.value='999999ABCDEFGH';i.dispatchEvent(new Event('input',{bubbles:true}))})()"); click("#save", 4.0); shot("s28b-unggah-belum-ditemukan")
@reg
def unggah_gagal():
    go("Unggahan terputus", wait=1.5); click("#devFile", 0.5)
    js("(()=>{const i=document.querySelector('#ord');i.value='261211KQ8M3T2B';i.dispatchEvent(new Event('input',{bubbles:true}))})()"); click("#save", 3.5); shot("s29-unggah-gagal")
@reg
def unggah_r07():
    go("Unggah untuk pesanan tanpa video (dari R-07)", wait=1.5); shot("unggah-dari-r07")
@reg
def riwayat():
    go("Riwayat keputusan", wait=1.5); shot("s24-riwayat"); shot("s24-riwayat-full", True)
    go("Riwayat, saring yang gagal", wait=1.5); shot("riwayat-gagal")
@reg
def riwayat_kosong():
    go("Riwayat kosong", wait=1.5); shot("s25-riwayat-kosong")
@reg
def masuk():
    go("Halaman masuk", wait=1.5); shot("s7-masuk")
    go("Masuk dibatalkan di Google", wait=1.5); shot("s7b-masuk-dibatalkan")
    go("Akun Google tidak diizinkan", wait=1.5); shot("x-masuk-akun")
    go("Masuk gagal karena server", wait=1.5); shot("x-masuk-server")
    go("Setelah sesi berakhir", wait=1.5); shot("s7c-masuk-sesi")
@reg
def masuk_demo_gagal():
    go("Toko contoh gagal dibuka", wait=1.5); click("#demoIn", 1.5); shot("x-masuk-demo-gagal")
@reg
def hubungkan():
    go("Toko belum terhubung", wait=1.5); shot("s8a-hubungkan")
    go("Izin toko ditolak", wait=1.5); shot("s8c-izin-ditolak")
    go("Halaman izin kedaluwarsa", wait=1.5); shot("x-izin-kedaluwarsa")
    go("Toko baru terhubung", wait=2.0); shot("s8b-hubungkan-ok")
    go("Pengaturan toko (sudah terhubung)", wait=1.5); shot("s8d-pengaturan"); click("#mkOff", 0.8); shot("s8d-pengaturan-modal")
@reg
def telegram():
    go("Hubungkan Telegram", wait=1.5); shot("s30-telegram-menunggu")
    go("Kode Telegram kedaluwarsa", wait=10.0); shot("s31-telegram-kedaluwarsa")
    go("Telegram sudah terhubung", wait=1.5); shot("s32-telegram-terhubung")
@reg
def lain():
    go("Halaman tidak ditemukan (404)", wait=1.5); shot("s33-404")
    go("Koneksi putus", wait=2.0); shot("s35-koneksi-putus")
    go("Sesi habis di tengah jalan", wait=2.0); shot("s36-sesi-habis")
@reg
def menu():
    go("Antrean normal", wait=1.5); click("#meBtn", 0.5); shot("m3-menu"); click("#popOut", 0.6); shot("s37-keluar")
    go("Antrean normal", wait=1.5); click("#meBtn", 0.5); click("#popInst", 0.6); shot("x-modal-pasang")
@reg
def mobile():
    vp(390, 844)
    go("Antrean normal", wait=1.5); shot("m-antrean"); shot("m-antrean-full", True)
    go("Perlu keputusan, saran banding (R-01)", wait=2.0); shot("m4-r01-tertutup"); shot("m4-r01-tertutup-full", True)
    click("#gMore", 0.6); shot("m4-r01-terbuka")
    go("Riwayat keputusan", wait=1.5); shot("m5-riwayat"); shot("m5-riwayat-full", True)
    go("Antrean normal", wait=1.5); click("#meBtn", 0.5); shot("m-menu")
    go("Persetujuan ditolak marketplace, lalu coba lagi", wait=2.0); click("#gGo", 1.5); shot("m-r01-gagal")
    go("Unggah video packing", wait=1.5); shot("m-unggah")
    vp(1440, 900)

if __name__ == "__main__":
    only = sys.argv[1:] or list(S)
    for k in only:
        print("==", k, flush=True)
        S[k]()
    ab("set", "viewport", "1440", "900")
