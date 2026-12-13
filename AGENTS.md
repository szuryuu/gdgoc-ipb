# AGENTS.md — Tech League SoftDev

Berlaku untuk semua pekerjaan di `~/techleague` (desain dan kode).

## Wajib dibaca sebelum menyentuh UI

1. `design/DESIGN.md` — aturan desain. Bagian "Dilarang" bersifat mutlak.
2. `design/tokens.json` — satu-satunya sumber warna, font, ukuran, spasi, radius.
3. `design/components.json` — komponen dasar. Pakai ulang, jangan membuat varian baru.

## Aturan

- Jangan menambah warna, font, ukuran, atau radius di luar `tokens.json`. Kalau butuh nilai baru, berhenti dan tanyakan.
- Ikon hanya dari `design/assets/icons/lucide/`. Jangan menggambar ikon sendiri, jangan pakai emoji.
- Font: Plus Jakarta Sans (UI), JetBrains Mono (data teknis). Pixelify Sans hanya untuk poster/pitch deck.
- Desain FigCraft dibuat sebagai skrip JSON di `design/` lalu dirender dengan `figcraft-cli`. Jangan mengedit file `.figcraft` secara langsung.
- Setelah merender, lihat PNG hasilnya dan cek terhadap daftar "Dilarang" sebelum melapor selesai. Sebutkan pelanggaran yang masih ada, jangan disembunyikan.
- Data contoh: sintetis, konteks Indonesia, masuk akal. Tidak ada data pribadi asli.

## Jangan

- Jangan menjalankan `git commit`, `git push`, atau perintah git yang mengubah riwayat kecuali diminta secara eksplisit.
- Jangan menulis file di luar `~/techleague`. Pengecualian: cache bawaan alat, yaitu cache modul dan build Go (`GOMODCACHE`, `GOCACHE`, biasanya `~/go/pkg/mod` dan `~/.cache/go-build`) serta image, layer, dan volume Docker. Berkas buatan sendiri (sementara, tangkapan layar, hasil unduhan) tetap harus di dalam repo, misalnya di `var/` yang di-gitignore.
- Jangan menginstal paket global tanpa izin.
