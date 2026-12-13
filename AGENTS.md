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

## Arti warna

Biru = aksi/info, kuning = butuh penilaian manusia, hijau = berhasil, merah = gagal, netral = kedaluwarsa/dibatalkan/dilewati. Tidak boleh ada hex baru di luar token (`make lint` memeriksa). Detail di `design/DESIGN.md`.

## Wajib dibaca sebelum menyentuh UI

1. `design/DESIGN.md` — aturan desain. Bagian "Dilarang" bersifat mutlak.
2. `design/tokens.json` — satu-satunya sumber warna, font, ukuran, spasi, radius.
3. `design/components.json` — komponen dasar. Pakai ulang, jangan membuat varian baru.

## Alur perubahan UI: FigCraft dulu

Setiap perubahan UI (layar, komponen, teks yang tampil, tata letak) dikerjakan dengan urutan ini. Jangan lompat ke `web/`.

1. **Perbarui FigCraft.** Ubah komponen dan layar yang terdampak lewat skrip di `design/tools/`, untuk desktop 1280 dan mobile 390, termasuk semua state-nya (normal, memuat, kosong, gagal, dan state khusus fiturnya). Catat keputusan desain baru di `design/DESIGN.md` dengan nomor lanjutan.
2. **Render ke `design/`.** Hasil render tetap di-ignore git (`design/**/*.png`). Lihat gambarnya dan cek terhadap daftar "Dilarang".
3. **Baru ubah `web/`**, supaya sama persis dengan desain: komponen yang sama, token yang sama, teks yang sama.
4. **Bandingkan berdampingan.** Render FigCraft vs tangkapan layar `web/` (simpan di `var/`, tidak di-commit), desktop dan mobile. Selisih yang tersisa wajib disebut di laporan; jangan disembunyikan.

Kalau desain dan `web/` berbeda dan kamu tidak bisa menyamakannya, berhenti dan laporkan. Jangan memperbaiki satu sisi diam-diam.

## Aturan

- Jangan menambah warna, font, ukuran, atau radius di luar `tokens.json`. Kalau butuh nilai baru, berhenti dan tanyakan.
- Ikon hanya dari `design/assets/icons/lucide/`. Jangan menggambar ikon sendiri, jangan pakai emoji.
- Font: Plus Jakarta Sans (UI), JetBrains Mono (data teknis). Pixelify Sans hanya untuk poster/pitch deck.
- Desain FigCraft dibuat sebagai skrip JSON di `design/` lalu dirender dengan `figcraft-cli`. Jangan mengedit file `.figcraft` secara langsung.
- Setelah merender, lihat PNG hasilnya dan cek terhadap daftar "Dilarang" sebelum melapor selesai. Sebutkan pelanggaran yang masih ada, jangan disembunyikan.
- Data contoh: sintetis, konteks Indonesia, masuk akal. Tidak ada data pribadi asli.

## Git

- Commit boleh, hanya kalau diminta. **Jangan pernah push** atau menjalankan perintah git yang mengubah riwayat, kecuali diminta secara eksplisit.
- Pesan commit: Conventional Commits, bahasa Inggris, subject ≤ 72 karakter.
- Jangan commit gambar raster. Jangan commit apa pun di `var/`.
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
