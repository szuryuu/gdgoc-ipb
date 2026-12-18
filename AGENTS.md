# AGENTS.md — Tech League SoftDev

Berlaku untuk semua pekerjaan di `~/techleague` (desain dan kode).

## Ringkasan proyek

Aplikasi PWA untuk seller marketplace yang menangani retur. Mencocokkan bukti pembeli dengan video packing, lalu menghitung 3 pilihan — terima, refund sebagian, banding — beserta ruginya dalam rupiah. Seller memutuskan di gerbang G1 (terima/tawarkan), G2 (banding + paket bukti), G3 (terima tawaran balik). Tidak ada yang dikirim tanpa persetujuan seller. Untuk lomba Tech League 2026, deadline 6 Januari 2027. Demo wajib memperlihatkan: tool calling, tahap-tahap proses, dan titik keputusan manusia. Detail: `docs/PRD.md`.

## Stack dan peta folder

- Go: `cmd/app` (aplikasi, port 8080) dan `cmd/mock` (marketplace tiruan, port 8081); logika di `internal/`.
- Postgres via docker compose (`make dev` menyalakan ketiganya).
- `web/`: frontend vanilla JS tanpa framework; `WEB_API_MODE` = `fixture` atau `http`.
- `design/`: desain FigCraft; `design/tokens.json` satu-satunya sumber nilai visual, menghasilkan `web/css/tokens.css` (`make tokens`).
- `docs/`: PRD dan kontrak API (`API.md`). `var/`: berkas buatan sendiri, di-gitignore.

## Teks untuk seller

- Pakai "banding", bukan "sengketa".
- Label saran: "Saran {PRODUCT_NAME}".
- Status: "Perlu keputusanmu" / "Sedang dicek" / "Menunggu balasan pembeli" / "Banding diproses" / "Selesai".
- Tidak ada kata "agen" atau "AI" pada teks yang tampil untuk seller.
- Kode kasus R-0x hanya di baris meta; nama produk selalu dari konstanta `PRODUCT_NAME` (web) / `ProductName` (Go), jangan ditulis langsung.
- Istilah di glosarium teks seller:
  - **Kode persetujuan**: kode pendek di Riwayat keputusan (dan detail teknis Proses) yang memastikan yang dikirim ke marketplace sama persis dengan yang disetujui seller.

## Arti warna

Biru = aksi/info, kuning = butuh penilaian manusia, hijau = berhasil, merah = gagal, netral = kedaluwarsa/dibatalkan/dilewati. Tidak boleh ada hex baru di luar token (`make lint` memeriksa). Detail di `design/DESIGN.md`.

## Wajib dibaca sebelum menyentuh UI

1. `design/DESIGN.md` — aturan desain (arsip). Bagian "Dilarang" bersifat mutlak.
2. `design/tokens.json` — satu-satunya sumber warna, font, ukuran, spasi, radius.
3. `design/components.json` — komponen dasar. Pakai ulang, jangan membuat varian baru.

## Alur perubahan UI

Sumber kebenaran UI adalah `web/` (aplikasi yang berjalan), bukan FigCraft. `design/` adalah arsip dan tidak perlu diperbarui. Setiap perubahan UI (layar, komponen, teks yang tampil, tata letak) dikerjakan dengan urutan ini:

1. **Ubah `web/`.** Komponen yang sama, token yang sama, teks yang sama.
2. **Cek di browser mode fixture**, desktop 1280 dan mobile 390, termasuk state yang terdampak (normal, memuat, kosong, gagal, dan state khusus fiturnya). Simpan tangkapan layar di `var/` (tidak di-commit).
3. **Token warna tetap wajib** (`make lint` memeriksa; tidak boleh ada warna di luar `tokens.json`).

## Kamus ikon

Sebelum memakai ikon, cek tabel ini. Ikon baru harus ditambahkan ke kamus beserta artinya (dan SVG-nya ke `design/assets/icons/lucide/`).
**Ikon yang sama tidak boleh punya dua arti; arti yang sama tidak boleh memakai dua ikon.**

| Kunci | Makna tunggal | Tempat pakai |
|-------|---------------|--------------|
| `bell` | Notifikasi keputusan **di dalam aplikasi** | Header: tombol lonceng saja. Tidak boleh dipakai untuk Telegram atau notifikasi eksternal. |
| `send` | Pesan/notifikasi ke **luar aplikasi** (Telegram, bot) | Header: menu Telegram, link hTg, tombol buka Telegram |
| `check` | Berhasil / konfirmasi | Telegram (terhubung), connect (izin bisa), upload (berhasil), antrean (semua beres), toast ok |
| `x` | Tidak bisa / ditolak | Connect (izin tidak bisa) |
| `back` | Kembali ke halaman sebelumnya | Case view (tombol kembali) |
| `down` | Lipat/buka panel (chevron) | Approval (tombol detail), proses (fold) |
| `video` | Video packing — upload atau terkait | Upload (area drop file) |
| `videoOff` | Tidak ada video packing | Case view (empty state) |
| `alert` | Peringatan kuning (keyakinan rendah) | Case view (keyakinan rendah), approval (ready/sending) |
| `info` | Informasi netral | State "Segera hadir", loadError 501, upload (tidak cocok pesanan) |
| `circleAlert` | Error / tidak bisa dilanjutkan | Telegram, connect, upload (gagal), approval (gagal/irreversible) |
| `timer` | Tenggat / kedaluwarsa | Telegram (kode expired), antrean (sedang dicek), approval (expired) |
| `lock` | Kode persetujuan (hash payload) | Riwayat (catatan kode), proses, approval |
| `refresh` | Muat ulang | (reserved) |
| `wifiOff` | Koneksi terputus | loadError network |
| `store` | Toko | Header menu (toko terhubung) |
| `phone` | Pasang di perangkat | Header menu (pasang di HP), antrean (banner install) |
| `logout` | Keluar | Header menu (keluar) |
| `history` | Riwayat keputusan | History (empty state) |
| `upload` | Unggah (tombol aksi) | Case view (tombol unggah video packing) |
| `search` | Cari / filter kosong | History (tidak ada hasil filter) |
| `server` | Error server | loadError server |
| `eye` | Panduan / tampilkan | Header menu (lihat panduan) |
| `external` | Buka di aplikasi lain | Telegram (tombol buka Telegram) |
| `user` | Pengguna | (reserved) |
| `minus` | Kurangi | (reserved) |
| `inbox` | Kotak masuk | (reserved) |
| `loader` | Memuat | (reserved) |

## Aturan

- Jangan menambah warna, font, ukuran, atau radius di luar `tokens.json`. Kalau butuh nilai baru, berhenti dan tanyakan.
- Ikon hanya dari `design/assets/icons/lucide/`. Jangan menggambar ikon sendiri, jangan pakai emoji.
- Font: Plus Jakarta Sans (UI), JetBrains Mono (data teknis). Pixelify Sans hanya untuk poster/pitch deck.
- `design/` adalah arsip: jangan mengubah atau merender ulang file di sana. Ikuti alur di "Alur perubahan UI".
- Data contoh: sintetis, konteks Indonesia, masuk akal. Tidak ada data pribadi asli.

## Git

- Commit boleh, hanya kalau diminta. **Jangan pernah push** atau menjalankan perintah git yang mengubah riwayat, kecuali diminta secara eksplisit.
- Pesan commit: Conventional Commits, bahasa Inggris, subject ≤ 72 karakter.
- Jangan commit gambar raster, kecuali aset aplikasi di `web/assets/` (mis. maskot dan ikon PWA), dengan ukuran per file ≤ 150 KB, atau lampiran proposal di `docs/screenshots/`, maksimal 6 file dengan ukuran masing-masing ≤ 400 KB. Gambar raster lain tetap tidak boleh; sumber maskot di `design/assets/mascots/` sengaja di-ignore git. Jangan commit apa pun di `var/`.
- Setiap selesai satu slice, jalankan make facts dan commit hasilnya.
- Jangan pernah `gh pr review --approve` atau `gh pr merge`; persetujuan dan merge oleh pemilik repo.

## Cara kerja per tugas

- Kerjakan HANYA yang diminta prompt. Kalau menemukan masalah lain, catat di laporan, jangan diperbaiki.
- Kalau instruksi bertentangan dengan AGENTS.md atau dokumen lain, berhenti dan tanyakan.
- Selalu jalankan verifikasi yang diminta dan laporkan hasilnya apa adanya, termasuk yang gagal.

## Verifikasi standar

```bash
go build ./...
go vet ./...
REQUIRE_DB=1 go test -count=1 ./...
make lint
scripts/secret-scan.sh
```

Plus 0 error di console browser.

## Jangan

- Jangan menulis file di luar `~/techleague`. Pengecualian: cache bawaan alat, yaitu cache modul dan build Go (`GOMODCACHE`, `GOCACHE`, biasanya `~/go/pkg/mod` dan `~/.cache/go-build`) serta image, layer, dan volume Docker. Berkas buatan sendiri (sementara, tangkapan layar, hasil unduhan) tetap harus di dalam repo, misalnya di `var/` yang di-gitignore.
- Jangan menginstal paket global tanpa izin.
