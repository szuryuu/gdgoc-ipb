# Roadmap

Hanya butir "Berikutnya" yang sudah diprioritaskan. Sisanya belum diurutkan.

## Risiko kritis sebelum akses juri: sinkronisasi mock–app setelah restart

**Masalah (dicatat slice 4, 14 Des 2026).** `state.Store` mock menyimpan data retur di memori;
restart mock menghapus semua state (konfirmasi, tawaran, status retur). Kalau mock di-restart
sementara app punya approval `sent` di DB, keduanya tidak sinkron: mock tidak tahu retur
sudah dikonfirmasi, dan approval bisa diproses ulang oleh juri kalau ada bug di handler
(saat ini dicegah oleh status `sent` di DB, tapi ini asumsi yang rapuh).

**Kapan terjadi.** `docker compose restart mock` atau `docker compose down && up`. Di demo live
ini sangat mudah terjadi.

**Harus dibereskan bersama "toko demo per sesi"** sebelum juri mengakses.

Opsi:
- Mock menyimpan state ke file (JSON sederhana, dimuat ulang saat start).
- Atau: app memvalidasi ulang status retur ke marketplace saat membaca kasus yang sudah `done`
  (`GET /api/v2/returns/get_return_detail`).

**Jangan dikerjakan sekarang** (di luar lingkup slice 4). Catat sebagai blocker untuk aksesi juri.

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
- Persetujuan G1/G2/G3 lewat HTTP dan panggilan tulis ke mock (`confirm`, `offer`, `dispute`, `upload_proof`, `accept_offer`); penegakan di adapter sudah ada.
- Paket bukti PDF (`signintech/gopdf` >= v0.39.1).
- Google OAuth, hubungkan toko, notifikasi Telegram, penjadwal tenggat.
- State machine retur, webhook, dan panel simulator pada mock.
