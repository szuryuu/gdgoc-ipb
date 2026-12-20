# Roadmap

Hanya butir "Berikutnya" yang sudah diprioritaskan. Sisanya belum diurutkan.

## Selesai: G2 end-to-end (banding + paket bukti PDF)

**Dikerjakan 20 Des 2026.**

- **Paket bukti PDF** (`internal/app/media`): bahasa Indonesia, tanpa kata "agen"/"AI"; berisi ringkasan kasus, daftar temuan yang dikonfirmasi seller (kalimat + frame + detik + sumber video), alasan banding, kode persetujuan 8 karakter, tanggal dan waktu. Deterministik untuk input yang sama (hash stabil), semua gambar di-encode ulang ke JPEG, maksimal 5 MB, disajikan lewat `GET /api/cases/{id}/proof` (sesi pemilik kasus, header keamanan media).
- **Persetujuan G2:** server memeriksa daftar frame yang dikonfirmasi (wajib ada, harus frame dari temuan kasus; selain itu 422). `payload_hash` mengikat alasan banding, daftar frame, dan `pdf_sha256` (hash isi PDF; kode persetujuan dicetak setelah hash dihitung, transformasi dua-pass deterministik). Saat approve, PDF dibangun ulang dari isi persetujuan: berkas di disk tidak bisa ditukar.
- **Kirim:** `returns.dispute` lalu `returns.upload_proof` ke mock, keduanya HMAC + idempotency key; kalau langkah kedua gagal, rollback kedua endpoint sehingga retry tidak membuat banding ganda. Status kasus "Banding diproses", timeline tahap 5 (dua langkah tulis) dan 6 terisi, audit dan Riwayat mencatat semuanya.
- **Mock:** `dispute`, `upload_proof`, dan `demo/set_dispute_result` dengan state persisten di `mock.shop_state`; hasil won/lost ditutup casesync menjadi Selesai (`appeal_won`/`appeal_lost`) plus entri Riwayat.
- **Aturan:** pilihan banding hanya muncul bila ada temuan pendukung (R2/R5/R14); tanpa itu hanya terima dan refund sebagian.
- **UI:** panel G2 dengan daftar frame (kotak centang "Sudah saya periksa", detik bisa diklik), tombol aktif hanya setelah semua dicentang, tautan "Lihat paket bukti (PDF)"; label "Segera" untuk banding dihapus, G3 tetap "Segera".

---

## Berikutnya: toko demo per sesi

**Masalah.** Semua sesi demo berbagi satu toko (`shop_demo_1`, konstanta `auth.DemoShopID`) dan satu set kasus. Keputusan satu pengunjung mengubah antrean pengunjung lain. Ini harus beres sebelum juri diberi akses.

**Sasaran.** Tiap "Coba dengan toko contoh" membuat toko sendiri dengan 8 retur contoh sendiri. Tidak ada kasus, persetujuan, atau riwayat yang terlihat lintas sesi.

**Sudah siap.**
- `shop_id` ada di semua tabel (`sessions`, `cases`, `case_steps`, `approvals`, `audit_entries`, `uploads`, `telegram_links`) dan di semua kueri; handler selalu memakai `session.Shop.ID`.
- Klien marketplace dibuat per toko lewat `casesync.Syncer.ReturnsFor(marketplace_shop_id)`, bukan satu klien global.
- Nomor tampilan (R-01, R-02, ...) dihitung per toko (`shops.case_seq`); ada tes dua toko.

**Yang perlu dikerjakan.**
- `auth.LoginDemo`: buat toko `shop_demo_<acak>` dengan `marketplace_shop_id` unik per sesi; hapus `DemoShopID` dan `Deps.MarketplaceShopID` yang tunggal.
- Mock: keadaan per `shop_id` (sekarang satu `state.Store` global dan `shop_id` pada request diabaikan). Seed dimuat saat toko itu pertama kali dipanggil.
- Pembersihan: hapus toko demo beserta datanya (`ON DELETE CASCADE` sudah ada) saat sesinya kedaluwarsa; batasi jumlah toko demo aktif.
- Batas laju `POST /api/session/demo` (`429 rate_limited`, sudah ada di kontrak).
- Tes: dua sesi demo tidak saling melihat kasus, persetujuan, dan riwayat; `make reset-demo` tetap menghapus semuanya.

## Catatan teknis: DB mock dan app berbagi skema yang sama

**Situasi (dicatat 15 Des 2026).** Mock membaca dan menulis ke skema `mock` di database
yang sama dengan aplikasi (`mock.shop_state`). Isolasi hanya berdasarkan skema, bukan role
database atau koneksi terpisah. Mock menggunakan `DATABASE_URL` yang sama dengan app.

**Risiko.** Kalau app mendapat bug SQL yang menulis ke `mock.*`, data mock bisa rusak.
Sebaliknya, mock tidak punya akses ke tabel app (tidak ada impor `internal/app`), tapi
kalau credential DB bocor, penyerang bisa membaca atau memodifikasi semua data.

**Yang perlu dilakukan (setelah lomba).** Buat role Postgres terpisah:
- `app_role`: akses baca/tulis ke skema `public` (tabel app).
- `mock_role`: akses baca/tulis ke skema `mock` saja.
Dua koneksi pool terpisah, dua variabel env terpisah (`APP_DATABASE_URL`, `MOCK_DATABASE_URL`).

---

## Selesai: analisis video dan kasus uji mock (slice 3)

- Gemini mengamati gambar/video; `GEMINI_VIDEO_MODEL` dapat dipisahkan dari model penjelasan. Aturan Go tetap menghitung saran dan keyakinan.
- Video unboxing pembeli dan video packing seller dipisahkan di server, di-cache dari byte bukti, serta file Gemini dihapus setelah pemakaian.
- FFmpeg mengekstrak frame privat; `GET /api/cases/{id}/media/{nama}` mendukung `Range` agar video bisa di-seek dan temuan dapat membuka detik terkait.
- Saat `DEMO_MODE=true`, kasus uji dibuat terlebih dahulu lewat `POST /api/v2/demo/create_return` di marketplace mock yang bertanda tangan HMAC. App menyinkronkan hasilnya melalui API baca biasa; browser tidak pernah menulis database kasus langsung.

## Sesudahnya (belum diurutkan)

- Verifikasi bentuk mock terhadap `docs/shopee-returns-reference.md` (menunggu dari pemilik produk), lalu perbarui `docs/MOCK_API.md`.
- Gerbang G3 lewat HTTP dan panggilan `accept_offer` ke mock; G1 dan G2 sudah jalan.
- Google OAuth, hubungkan toko, notifikasi Telegram, penjadwal tenggat.
- State machine retur dan webhook pada mock.
