# Berkontribusi

Dua orang, satu repo. Aturan ini ada supaya riwayat git bisa dibaca dan `main` selalu bisa dijalankan.

## Sebelum commit

```bash
make lint    # go vet, gofmt, tokens.css sesuai tokens.json, app.css tanpa warna heks
make test    # menyalakan Postgres lalu go test ./... (tes DB wajib jalan)
```

Jangan commit `.env`, `var/`, atau berkas rahasia apa pun. `.env.example` tidak boleh berisi nilai rahasia. Pindai berkas yang di-stage sebelum commit: kunci API (`AIza...`), token GitHub (`ghp_...`, `github_pat_...`), kunci privat (`BEGIN ... PRIVATE KEY`), token bot Telegram, dan nilai asli `*_SECRET`, `*_KEY`, `PASSWORD`.

Untuk UI, ikuti `AGENTS.md` dan `design/DESIGN.md`. Semua warna, font, ukuran, dan radius berasal dari `design/tokens.json`; nilai baru ditambahkan di sana lalu `make tokens`.

## Pesan commit

[Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/), **bahasa Inggris**.

```
type(scope): subject

body (opsional)

Refs: ...
```

- **type:** `feat`, `fix`, `docs`, `style`, `refactor`, `test`, `build`, `ci`, `chore`, `perf`.
- **scope** (opsional): `app`, `mock`, `web`, `db`, `design`, `deploy`, `docs`, `api` (kontrak di `docs/API.md`).
- **subject:** kalimat perintah (imperative), diawali huruf kecil, tanpa titik di akhir, maksimal 72 karakter.
- **body** (bila perlu): bungkus di 72 karakter; jelaskan apa dan kenapa, bukan bagaimana. Tindak lanjut ditulis sebagai baris `Refs:`, bukan kalimat TODO.
- **Satu perubahan logis per commit.** Tidak ada "update files", "wip", atau "misc".
- Perubahan yang merusak kompatibilitas: tambahkan `!` setelah scope (`feat(app)!: ...`) dan jelaskan di body dengan `BREAKING CHANGE:`.

Contoh:

```
feat(app): verify approval token before marketplace writes
fix(web): show first 8 characters of payload_hash only
docs: add per-session demo shop to roadmap
test(db): cover concurrent token consumption
```

## Alur cabang

- `main` selalu bisa dijalankan dan lolos `make lint` dan `make test`. Tidak ada commit langsung ke `main` setelah riwayat awal.
- Kerjakan di cabang `feat/<scope>-<deskripsi-singkat>` atau `fix/<scope>-<deskripsi-singkat>`, misalnya `feat/app-demo-shop-per-session` atau `fix/web-queue-checking-text`.
- Buka pull request ke `main`. Pemilik repo yang menyetujui dan melakukan merge.
- Merge dengan **squash**; judul PR menjadi pesan commit dan harus mengikuti aturan di atas.
- Jangan force-push ke `main` dan jangan menulis ulang riwayat yang sudah di-push.
