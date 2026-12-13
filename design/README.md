# design/

Desain ReturJaga (FigCraft). Aturan desain ada di `DESIGN.md`, nilai visual di `tokens.json`, komponen di `components*.json`.

## Gambar render tidak ikut di repo

Semua gambar raster di bawah `design/` (`*.png`, `*.jpg`, `*.jpeg`, `*.webp`) di-ignore git (lihat `.gitignore`): hasil render dan tangkapan layar tidak disimpan di riwayat. Yang di-track adalah sumbernya (`*.json`, `*.figcraft`, `tools/`, `tokens.json`). Buat ulang gambarnya dengan skrip di bawah (butuh `figcraft-cli`); `references/shots/v4/capture.py` membuat tangkapan layar prototipe. Galeri `overview/index.html` baru menampilkan gambar setelah `build_all.py` dan `build_overview.py` dijalankan.

## Membangun ulang

```bash
python3 design/tools/build_all.py           # komponen -> layar (screens/*.json, .figcraft, .png). Lama: sekitar 15 menit
python3 design/tools/build_overview.py      # galeri semua layar -> design/overview/   (sekitar 25 detik)
python3 design/tools/check_tokens.py design/components.figcraft design/components-returjaga.figcraft design/screens/*.figcraft
```

Jalankan `build_overview.py` setelah `build_all.py`. Skrip ini hanya **membaca** `screens/`, dan berhenti dengan pesan kalau ada berkas di sana yang berubah selama ia jalan.

## design/overview/

| Berkas | Isi |
|---|---|
| `index.html` | Galeri satu berkas, tanpa dependensi, gambar dibaca dari `../screens/*.png`. Buka dengan dobel klik. Klik gambar untuk ukuran penuh, panah kiri/kanan pindah layar, Esc atau klik di luar menutup, tombol saring per kelompok. Layar yang PNG-nya lebih lama daripada JSON ditandai "perlu render ulang" |
| `board.json` / `board.figcraft` / `board.png` | Papan FigCraft: salinan semua layar sebagai frame, per kelompok dari kiri ke kanan, jarak frame 160 px dan antar-kelompok 400 px. `board.png` dirender maksimal 8192 px di sisi terpanjang |
| `screens-overview.png` | Satu gambar ringkasan, lebar 4000 px, untuk dikirim lewat chat |
| `screens.sha256` | Checksum isi `screens/` saat galeri dibuat |

Kelompok dan urutan ada di `GROUPS` pada `tools/build_overview.py`. Layar yang tidak cocok aturan mana pun masuk **Lainnya**, jadi layar dari batch berikutnya tetap muncul. Urutan memakai urutan alami kode (s1, s2, s3, s3-viewport, s5b, s7, …, s9, s10).

Papan dibuat tanpa menulis ulang isi layar: `board.json` membuka tiap `screens/*.figcraft`, menyalin frame layarnya, menempelkannya ke papan, lalu melepas instance komponennya supaya frame di papan mandiri. Jangan edit `board.figcraft` langsung; ubah skripnya dan jalankan ulang.

## Aset pihak ketiga

- **Ikon:** `assets/icons/lucide/` hanya berisi ikon [Lucide](https://github.com/lucide-icons/lucide) yang benar-benar dipakai oleh skrip di `tools/` dan antarmuka `web/` (30 dari 2.506), lisensi ISC di `LICENSE` di folder itu. `dsl.icon()` berhenti dengan pesan jelas kalau ikon yang diminta tidak ada. Ikon baru: salin berkas `<nama>.svg` dari paket Lucide ke folder itu, bersama lisensinya yang sudah ada.
- **Font:** `assets/fonts/` berisi Plus Jakarta Sans (UI) dan Pixelify Sans (hanya poster dan pitch deck), masing-masing dengan teks SIL OFL 1.1 di sampingnya (`OFL-*.txt`).
