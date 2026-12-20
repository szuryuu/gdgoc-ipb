# ReturJaga

Agen AI yang membantu seller marketplace menangani pengajuan retur dengan adil: membaca bukti pembeli, mencocokkannya dengan video packing, menghitung pilihan terbaik, lalu menjalankan keputusan lewat API marketplace **hanya setelah seller menyetujui**.

Tim **Galon Overthinking** (2 orang) · Tech League 2026, GDG on Campus IPB University · tema *Agentic Era: Human-AI Collaboration in the Digital Economy*.

- Demo publik: TODO (tautan setelah deploy)
- Dokumen: [PRD](docs/PRD.md) · [Kontrak API](docs/API.md) · [Mock API](docs/MOCK_API.md) · [Roadmap](docs/ROADMAP.md) · [Berkontribusi](docs/CONTRIBUTING.md)
- Mode simulasi: semua toko, pembeli, pesanan, dan retur fiktif. Marketplace yang dipakai adalah tiruan, dimodelkan mengikuti format publik Shopee Returns API v2 (nama field belum diverifikasi) dengan tanda tangan HMAC-SHA256.

## Key features

Status per 20 Des 2026. Yang belum ada ditandai TODO; jangan menganggapnya sudah jalan.

| Fitur | Status |
|---|---|
| Masuk sebagai toko contoh (sesi cookie `HttpOnly`, `SameSite=Lax`, proteksi `X-Requested-With`) | Jalan |
| Antrean retur disinkronkan dari marketplace tiruan lewat adapter `returns.Client`, disimpan di Postgres | Jalan |
| Marketplace tiruan: daftar retur dan detail pesanan bertanda tangan HMAC, 8 retur contoh | Jalan |
| Penegakan persetujuan di adapter: token sekali pakai, terikat `payload_hash`, ada masa berlaku, diverifikasi ke tabel `approvals` dalam satu transaksi | Jalan (diuji) |
| Antarmuka lengkap (antrean, berkas kasus, kartu persetujuan, riwayat, unggah, Telegram) | Jalan dalam mode data contoh; mode `http` baru antrean dan sesi |
| Analisis bukti Gemini (gambar/video), hitungan tiga pilihan Go, linimasa langkah agen (SSE), frame FFmpeg privat | Jalan |
| Gerbang G1 (terima, tawarkan refund) dan G2 (banding + paket bukti PDF) ke marketplace tiruan | Jalan (diuji); G3 masih TODO |
| Google OAuth, hubungkan toko, notifikasi Telegram, unggah video packing, penjadwal tenggat | TODO |

## Tech stack

- **Backend:** Go 1.26, `net/http`, `log/slog`; PostgreSQL 16 lewat `pgx`; migrasi `goose` dan kode query `sqlc` (keduanya tool lokal di `go.mod`).
- **Antarmuka:** HTML, CSS, dan JavaScript modul tanpa langkah build, disajikan dari binary (`go:embed`). Token desain di `design/tokens.json`, dihasilkan ke `web/css/tokens.css`.
- **LLM:** Gemini API (function calling dan vision/video); aturan Go menentukan saran, model hanya mengamati.
- **Lain-lain:** FFmpeg untuk ekstraksi frame, Telegram Bot API, PDF paket bukti dengan `signintech/gopdf` ≥ v0.39.1, Docker Compose.

> Bagian "Arsitektur dan tech stack" di PRD §16 masih menyebut Python/FastAPI/Next.js; stack yang berlaku adalah yang di atas.

## System prerequisites

- Go 1.26.11 atau lebih baru
- Docker dengan Docker Compose v2
- `make`, `openssl` (untuk `make env`)
- Python 3 (hanya stdlib; untuk `make tokens` dan `make lint`)
- FFmpeg hanya bila app dijalankan di luar Docker (image app sudah membawanya)

## Environment variables

Salin lewat `make env`: membuat `.env` dari `.env.example` dan mengisi rahasia lokal secara acak. `.env` di-gitignore; `.env.example` tidak berisi nilai rahasia.

| Variabel | Fungsi | Wajib untuk |
|---|---|---|
| `DATABASE_URL` | Koneksi Postgres | app |
| `POSTGRES_PASSWORD` | Password container Postgres (Docker Compose) | compose |
| `SESSION_SECRET` | Kunci HMAC untuk token sesi | app |
| `MARKETPLACE_BASE_URL` | Alamat marketplace (tiruan atau asli) | app |
| `MARKETPLACE_PARTNER_ID`, `MARKETPLACE_PARTNER_KEY`, `MARKETPLACE_SHOP_ID` | Kredensial penanda tangan | app, mock (dua pertama) |
| `WEBHOOK_SECRET` | Rahasia webhook marketplace | TODO |
| `APPROVAL_TOKEN_TTL_MINUTES` | Masa berlaku token persetujuan, bawaan 30 | app |
| `APP_BASE_URL` | Alamat publik app; `https://` mengaktifkan atribut `Secure` pada cookie | app |
| `WEB_API_MODE` | `http` (bawaan) atau `fixture` | app |
| `MEDIA_DIR` | Folder media privat, termasuk unggahan demo dan frame FFmpeg; bawaan `var/media` | app, mock |
| `DEMO_MODE` | Mengaktifkan halaman kasus uji dan endpoint mock pembuat retur demo bertanda tangan | app, mock |
| `GEMINI_API_KEY`, `GEMINI_MODEL`, `GEMINI_VIDEO_MODEL` | Gemini untuk observasi; model video boleh dipisahkan | app |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Google OAuth | TODO |
| `TELEGRAM_BOT_TOKEN` | Bot Telegram | TODO |

## Getting started

```bash
make env     # buat .env
make dev     # postgres, mock (:8081), dan app (:8080); app memigrasi database sendiri
```

Buka <http://localhost:8080>, tekan **Coba dengan toko contoh**. Port hanya terikat ke `127.0.0.1`.

| Perintah | Fungsi |
|---|---|
| `make test` | menyalakan Postgres lalu `go test ./...` (tes DB wajib jalan) |
| `make test-web` | uji logika linimasa Proses dan bahasa seller (`node --test web/test`, butuh Node 22+) |
| `make lint` | `go vet`, cek `gofmt`, cek `tokens.css` sesuai `tokens.json` |
| `make build` | `bin/app` dan `bin/mock` |
| `make tokens` | hasilkan `web/css/tokens.css` dari `design/tokens.json` |
| `make sqlc` | hasilkan kode dari `db/queries` ke `internal/app/store` |
| `make migrate` | migrasi tanpa app (app sudah memigrasi sendiri saat start) |
| `make seed` | seed ulang: mulai ulang mock, tenggat dihitung ulang dari sekarang |
| `make reset-demo` | hapus semua data lokal (database, `var/`, state mock) dan siapkan ulang |
| `make down` | matikan stack |

## Usage example

```bash
H='X-Requested-With: returjaga'          # wajib pada semua POST /api/*
curl -s -c jar -H "$H" -X POST localhost:8080/api/session/demo
curl -s -b jar localhost:8080/api/cases | head -c 400
```

Antrean berisi 8 retur dari marketplace tiruan; retur baru berstatus `checking` sampai observasi Gemini selesai, lalu aturan Go menghitung tiga pilihan. Di `DEMO_MODE=true`, halaman `/#/uji-kasus` mengirim upload ke endpoint mock bertanda tangan; app kemudian menyinkronkannya seperti retur biasa. Rute yang belum ada membalas `501` berbentuk error kontrak (`code: "not_implemented"`).

Marketplace tiruan bisa dipanggil langsung; tanda tangannya dijelaskan di [docs/MOCK_API.md](docs/MOCK_API.md).

Mode data contoh tanpa backend: jalankan dengan `WEB_API_MODE=fixture`, lalu buka `/#/kondisi` untuk daftar kondisi antarmuka.

## Demo credential

Tanpa akun: tombol **Coba dengan toko contoh** membuka toko fiktif *Rumah Rapi* atas nama Dewi Wulandari (`dewi@rumahrapi.test`). Saat ini semua pengunjung demo berbagi satu toko dan satu set kasus; toko per sesi adalah tugas berikutnya ([roadmap](docs/ROADMAP.md)). TODO: akun demo di URL publik.

## License & acknowledgments

Kode di repo ini berlisensi [MIT](LICENSE), © 2026 Galon Overthinking.

Aset pihak ketiga yang ikut didistribusikan, dengan lisensinya masing-masing:

| Aset | Lisensi | Berkas lisensi |
|---|---|---|
| Ikon [Lucide](https://lucide.dev) (30 ikon yang dipakai) | ISC, dengan bagian MIT untuk ikon turunan Feather | `design/assets/icons/lucide/LICENSE` |
| Font [Plus Jakarta Sans](https://github.com/tokotype/PlusJakartaSans) | SIL OFL 1.1 | `web/fonts/OFL-PlusJakartaSans.txt` dan `design/assets/fonts/OFL-PlusJakartaSans.txt` |
| Font [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) | SIL OFL 1.1 | `web/fonts/OFL-JetBrainsMono.txt` |
| Font [Pixelify Sans](https://github.com/eifetx/Pixelify-Sans) (hanya poster dan pitch deck) | SIL OFL 1.1 | `design/assets/fonts/OFL-PixelifySans.txt` |
| Maskot kucing (di `web/assets/mascot/`; sumber: `design/assets/mascots/`) | Dibuat dengan bantuan model gambar AI (Gemini) | — |

Plus Jakarta Sans di `web/fonts/` adalah dua instance statis (400 dan 600) dari berkas variabel di `design/assets/fonts/`.

Pustaka Go: [pgx](https://github.com/jackc/pgx), [goose](https://github.com/pressly/goose), dan [sqlc](https://github.com/sqlc-dev/sqlc) (tool lokal). Semua data contoh fiktif; video packing akan direkam sendiri oleh tim.

Maskot dibuat dengan bantuan model gambar AI (Gemini). Penggunaan AI ini wajib dicantumkan dalam deklarasi penggunaan AI lomba Tech League.
