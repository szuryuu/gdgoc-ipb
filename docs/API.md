# Kontrak API aplikasi ReturJaga

Kontrak antara antarmuka (`web/`) dan layanan aplikasi (`app/`). Antarmuka **tidak pernah** memanggil marketplace langsung.

- Semua respons JSON memakai `snake_case`.
- Semua waktu dalam ISO 8601 UTC (`2026-12-12T08:30:00Z`). Antarmuka yang menghitung sisa waktu.
- Semua nominal dalam rupiah, bilangan bulat.
- Autentikasi lewat cookie sesi (`HttpOnly`, `SameSite=Lax`). Semua permintaan yang mengubah data (`POST`, `PUT`, `PATCH`, `DELETE`) ke `/api/` wajib mengirim header `X-Requested-With: returjaga`; tanpa itu server menjawab `403 forbidden`. `GET` tidak butuh header ini.

`web/js/api-fixture.js` mengembalikan bentuk data yang **sama persis** dengan dokumen ini. Kalau backend mengubah bentuk data, ubah dokumen ini dan fixture-nya di commit yang sama.

---

## Error

Setiap respons gagal (4xx/5xx) memakai bentuk ini:

```json
{
  "error": {
    "code": "approval_expired",
    "message": "Persetujuan sudah kedaluwarsa.",
    "retryable": false
  }
}
```

| HTTP | `code`               | Arti                                                        | Yang dilakukan antarmuka                                          |
| ---- | -------------------- | ----------------------------------------------------------- | ----------------------------------------------------------------- |
| 401  | `unauthenticated`    | Sesi habis atau belum masuk                                 | Modal "Sesi berakhir", lalu ke halaman masuk                      |
| 403  | `forbidden`          | POST/PUT/PATCH/DELETE ke `/api/` tanpa `X-Requested-With`   | Toast galat umum (seharusnya tidak pernah terjadi dari antarmuka) |
| 403  | `shop_not_connected` | Toko belum dihubungkan                                      | Ke halaman hubungkan toko                                         |
| 404  | `not_found`          | Kasus atau persetujuan tidak ada                            | Halaman "Kasus tidak ditemukan"                                   |
| 409  | `approval_expired`   | Token persetujuan lewat 30 menit                            | Panel: "Persetujuan kedaluwarsa", tombol "Siapkan ulang"          |
| 409  | `case_changed`       | Kasus berubah sejak saran dibuat (`revision` beda)          | Panel: "Kasusnya berubah", tombol "Muat ulang kasus"              |
| 409  | `approval_used`      | Token sudah dipakai                                         | Muat ulang kasus                                                  |
| 413  | `file_too_large`     | Video > 100 MB                                              | Pesan di form unggah                                              |
| 415  | `unsupported_media`  | Bukan MP4/MOV                                               | Pesan di form unggah                                              |
| 422  | `invalid_input`      | Input salah, `field` menyebut kolomnya                      | Pesan di kolom terkait                                            |
| 429  | `rate_limited`       | Terlalu sering                                              | Toast, coba lagi                                                  |
| 502  | `marketplace_error`  | Marketplace menolak atau tidak menjawab                     | Panel: "Belum terkirim", tombol "Coba lagi" bila `retryable`      |
| 500  | `server_error`       | Error lain                                                  | Halaman "Gagal memuat" dengan tombol "Coba lagi"                  |
| 501  | `not_implemented`    | Rute belum dibuat (selama pengembangan)                     | Blok "Bagian ini belum tersedia." (tanpa "Coba lagi")             |

Kegagalan jaringan (fetch gagal) dipetakan antarmuka menjadi `code: "network"`.

---

## Kapabilitas

### `GET /api/capabilities`

Daftar fitur yang sudah aktif di server. Tidak butuh sesi.

```json
{
  "connect":   false,
  "telegram":  false,
  "approvals": false,
  "history":   false,
  "upload":    false,
  "test_cases": false
}
```

Nilai `true` berarti semua rute fitur itu sudah ada handler sungguhan. `false` berarti belum.
Antarmuka memakai respons ini untuk menonaktifkan item navigasi dan mencegah akses ke rute yang belum siap.
Di mode fixture, semua fitur `true`.
Saat slice mengimplementasikan suatu fitur, perbarui `featureRoutes` di `internal/app/httpapi/httpapi.go` —
nilai di endpoint ini akan otomatis berubah menjadi `true`.

---

## Sesi dan akun

### `GET /api/session`

```json
{
  "user": {
    "name": "Dewi Wulandari",
    "email": "dewi@rumahrapi.test",
    "initials": "DW"
  },
  "shop": {
    "id": "shop_demo_1",
    "name": "Rumah Rapi",
    "initials": "RR",
    "marketplace": "shopee",
    "connected": true,
    "demo": false
  },
  "telegram": { "connected": true }
}
```

`401 unauthenticated` kalau belum masuk.

### `POST /api/session/demo`

Masuk sebagai toko contoh tanpa akun. Respons sama dengan `GET /api/session`, dengan `shop.demo = true`.

### `GET /auth/google/start`

Navigasi browser biasa (bukan fetch). Setelah Google selesai, server mengarahkan ke:

- berhasil, toko belum terhubung: `/#/hubungkan`
- berhasil, toko sudah terhubung: `/#/antrean`
- gagal: `/#/masuk?error=<code>` dengan `code` salah satu dari `access_denied` (dibatalkan pengguna), `account_not_allowed`, `server_error`

### `POST /api/session/logout`

`204`.

---

## Toko

### `POST /api/shop/connect`

```json
{ "authorize_url": "https://mock.returjaga.test/authorize?..." }
```

Antarmuka mengarahkan browser ke `authorize_url`. Setelah selesai, server mengarahkan ke `/#/hubungkan?status=<status>`: `ok`, `denied` (seller menolak izin), atau `expired` (halaman izin kedaluwarsa).

### `POST /api/shop/disconnect`

`204`.

---

## Telegram

### `POST /api/telegram/link`

```json
{
  "deep_link": "https://t.me/ReturJagaBot?start=K7Q2M9",
  "code": "K7Q2M9",
  "expires_at": "2026-12-12T08:45:00Z"
}
```

### `GET /api/telegram/status`

```json
{ "connected": false }
```

Antarmuka memanggil ini tiap 3 detik selama halaman Telegram terbuka.

---

## Kasus

### `GET /api/cases`

```json
{ "cases": [ CaseSummary, ... ] }
```

**CaseSummary**

```json
{
  "id": "R-01",
  "return_sn": "2612110187",
  "order_sn": "261209HC4P7R1D",
  "title": "Pembeli bilang tutup botolnya tidak ada",
  "reason": "Barang tidak lengkap",
  "item": { "name": "Botol minum 1 L + tutup", "price": 89000 },
  "thumb": "/api/cases/R-01/thumb",
  "status": "needs_decision",
  "deadline_at": "2026-12-12T13:50:00Z",
  "suggestion": {
    "option": "dispute",
    "label": "Ajukan banding",
    "reason": "Di video packing detik 0:14 tutupnya jelas ikut masuk kardus"
  },
  "outcome": null
}
```

| `status`             | Label di antarmuka       |
| -------------------- | ------------------------ |
| `checking`           | Sedang dicek             |
| `check_failed`       | Pemeriksaan gagal        |
| `needs_decision`     | Perlu keputusanmu        |
| `waiting_buyer`      | Menunggu balasan pembeli |
| `appeal_in_progress` | Banding diproses         |
| `done`               | Selesai                  |

`thumb` adalah string URL atau `null`. `null` berarti marketplace tidak punya gambar untuk retur itu; antarmuka menampilkan kotak placeholder. Kalau ada, isinya URL milik aplikasi (`/api/cases/{id}/thumb`), bukan URL marketplace, karena browser tidak boleh memanggil marketplace langsung. Begitu juga `evidence.*.media` (`/api/cases/{id}/media/{nama}`).

`outcome` (hanya untuk `done`): `null` atau `{ "type": "accepted" | "partial_refund" | "appeal_won" | "appeal_lost" | "auto_accepted", "amount": 89000, "at": "..." }`.

Hasil banding dari marketplace (`appeal_won`/`appeal_lost`) ditulis oleh sinkronisasi kasus setelah
mock menetapkan hasilnya (lihat `POST /api/cases/{id}/dev-dispute-result`).

`suggestion.option`: `accept`, `partial`, `dispute`, atau `accept_offer` (setelah pembeli meminta nominal lain). `null` kalau belum ada saran.

### `GET /api/cases/{id}`

CaseSummary ditambah:

```json
{
  "revision": 3,
  "buyer": { "masked": "n***a" },
  "comparison": { "label": "Tidak cocok", "tone": "mismatch" },
  "evidence": {
    "buyer": {
      "label": "Foto dari pembeli",
      "meta": "foto 1 dari 1",
      "media": "https://.../a.jpg",
      "caption": "Kata pembeli: tutupnya tidak ada",
      "sub": "Foto hanya menampilkan botol",
      "referenced": false
    },
    "seller": {
      "label": "Video packing kamu",
      "meta": "0:14 / 0:31",
      "media": "https://.../b.jpg",
      "caption": "Detik 0:14: tutup dimasukkan ke kardus",
      "sub": "Botol dan tutup masuk paket yang sama",
      "referenced": true
    },
    "frames": [
      { "t": "0:02", "media": "/api/cases/R-01/frames/frame-a.jpg", "source": "buyer", "referenced": false },
      { "t": "0:14", "media": "/api/cases/R-01/frames/frame-b.jpg", "source": "seller", "referenced": true }
    ],
    "note": "Detik yang ditandai biru dipakai sebagai bukti."
  },
  "verdict": {
    "title": "Ajukan banding",
    "text": "Di video packing detik 0:14 tutupnya jelas ikut masuk kardus...",
    "confidence": "high",
    "facts": [
      { "value": "Kuat", "label": "bukti kamu" },
      { "value": "Rp0", "label": "rugi kalau menang" }
    ]
  },
  "options": [
    {
      "key": "accept",
      "title": "Terima retur",
      "loss": 89000,
      "evidence": "Tanpa bukti, hari ini",
      "note": "...",
      "recommended": false
    },
    {
      "key": "partial",
      "title": "Tawarkan refund 30%",
      "loss": 26700,
      "evidence": "Sedang, 1–2 hari kerja",
      "note": "...",
      "recommended": false,
      "default_amount": 26700
    },
    {
      "key": "dispute",
      "title": "Ajukan banding",
      "loss": 0,
      "evidence": "Kuat, 5–7 hari kerja",
      "note": "...",
      "recommended": true
    }
  ],
  "findings": [
    {
      "side": "seller",
      "text": "Di video packing detik 0:14 tutupnya ikut dikemas",
      "source": "video packing detik 0:14",
      "clarity": "high",
      "at": "0:14",
      "video": "seller"
    }
  ],
  "steps": [
    {
      "label": "Ambil detail retur",
      "tool": "returns.get_return_detail",
      "status": "done",
      "ms": 300
    }
  ],
  "history": [
    {
      "at": "2026-12-09T03:04:00Z",
      "text": "Kamu mengajukan banding.",
      "tool": "returns.dispute"
    }
  ],
  "offer": null
}
```

Catatan:

- Selama kasus belum dianalisis (analisis kosong, `status = checking` atau belum pernah diperiksa): `comparison` dan `verdict` bernilai `null`, `suggestion` `null`, `options`/`findings`/`steps` kosong, dan `evidence` memuat foto pertama pembeli dari daftar bukti marketplace (label "Foto dari pembeli", `sub` "Belum dicocokkan") dengan `evidence.seller` `null`. Tidak ada data yang dikarang.
- `evidence.seller` bernilai `null` kalau tidak ada video packing untuk pesanan itu. Antarmuka menampilkan kondisi "Tidak ada video packing".
- `verdict.confidence`: `high`, `medium`, `low`. Kalau `low`, antarmuka menampilkan peringatan "Keyakinan rendah".
- `verdict` bernilai `null` selama `status = checking` atau `check_failed`.
- `check_error` (teks) hanya ada saat `status = check_failed`, berisi alasan pemeriksaan berhenti. Langkah yang gagal ditandai `steps[].status = "failed"`.
- `findings[].side`: `seller` (menguatkan posisi seller), `buyer`, `neutral`. `clarity`: `high` (jelas), `medium` (cukup jelas), `low` (kurang jelas). Temuan video boleh menyertakan `at` (`m:ss`) dan `video` (`buyer` atau `seller`); antarmuka menjadikannya tautan seek ke media yang sesuai.
- `offer` setelah tawaran dikirim: `{ "amount": 19200, "sent_at": "...", "counter": null }`, dengan `status = waiting_buyer`. Kalau pembeli meminta nominal lain, server mengisi `"counter": { "amount": 25600, "at": "..." }`, mengubah `status` kembali ke `needs_decision`, memperbarui `deadline_at`, dan mengisi `suggestion.option = "accept_offer"`.
- `appeal` untuk `appeal_in_progress`: `{ "submitted_at": "...", "files": 3, "expected_at": "..." }`.
- `options[].key` untuk gerbang G3 tidak ada di sini. G3 muncul dari `offer.counter`.

### `GET /api/cases/{id}/thumb`

Gambar kecil kasus. Server mengambilnya dari marketplace lalu meneruskannya; butuh sesi. **Sudah tersedia (slice 1).**

- `200` dengan `Content-Type: image/*`. Responsnya dikunci (`X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox`) karena SVG dari luar bisa memuat skrip.
- `404 not_found`: kasus tidak ada, atau `thumb` bernilai `null`.
- `502 marketplace_error`: gambar tidak bisa diambil dari marketplace.

### `GET /api/cases/{id}/media/{nama}`

Berkas bukti untuk `evidence.*.media` pada CaseDetail. Server mengambilnya dari marketplace lalu meneruskannya; butuh sesi.

- `200` dengan `Content-Type` dari daftar yang diizinkan (`.jpg`/`.jpeg`, `.png`, `.webp`, `.svg`, `.mp4`, `.mov`) — diputuskan dari nama berkas, bukan diteruskan dari marketplace. Header: `Cache-Control: private`, `X-Content-Type-Options: nosniff`, dan `Content-Security-Policy: sandbox` (SVG dari luar bisa memuat skrip). Video mendukung `Range`: rentang sah mendapat `206` dan `Content-Range`; rentang tidak sah mendapat `416`.
- `{nama}` hanya boleh nama berkas yang tercatat di daftar bukti kasus itu; `../`, path absolut, dan URL ditolak. Aplikasi tidak pernah mengikuti URL yang dikirim klien.
- Batas ukuran 100 MB: `413 file_too_large`. Jenis di luar daftar: `415 unsupported_media`.
- `404 not_found`: kasus tidak ada (termasuk kasus toko lain) atau `{nama}` bukan bukti kasus itu.
- `502 marketplace_error`: berkas tidak bisa diambil dari marketplace.

### `GET /api/cases/{id}/frames/{nama}`

Frame JPEG turunan dari video bukti, untuk `evidence.frames[].media`. Butuh sesi pemilik kasus; nama dibatasi seperti media bukti dan server hanya membaca folder frame kasus itu. Respons `200` (atau `206` untuk `Range`) memakai `Content-Type: image/jpeg`, `Cache-Control: private`, dan `X-Content-Type-Options: nosniff`.

### `GET /api/cases/{id}/events` (Server-Sent Events)

Dipakai selama `status = checking`. Server membuka aliran, mengirim semua catatan trace yang sudah
tersimpan (snapshot dari database), lalu tiap langkah baru lewat event `trace`. Begitu pemeriksaan
selesai, aliran ditutup dengan `done` atau `failed`.

```
event: trace
data: {"round": 1, "stage": 1, "step": 1, "attempt": 1, "kind": "read", "status": "running", ...}

event: trace
data: {"round": 1, "stage": 1, "step": 1, "attempt": 1, "kind": "read", "status": "done", ...}

event: done
data: {"status": "needs_decision"}

event: failed
data: {"index": 4, "message": "Bukti tidak bisa diperiksa. Coba periksa ulang nanti."}
```

Isi `data` pada `trace` adalah satu catatan trace (lihat "trace kasus" di bawah).

### `POST /api/test-cases` (hanya `DEMO_MODE=true`)

`multipart/form-data`: `item_name`, `order_sn`, `reason`, `complaint`, `price`, `buyer_video` (wajib), `packing_video` (opsional), dan sampai tiga `buyer_photos`. Video hanya MP4/MOV, semua berkas maksimal 100 MB, dan server memeriksa isi berkas (bukan hanya ekstensi). Video unboxing selalu diperlakukan sebagai bukti pembeli, sedangkan `packing_video` sebagai bukti seller. Respons `201`: `{ "case_id": "R-09" }`. Kasus dibuat `checking` dan langsung masuk antrean analisis.

### `POST /api/cases/{id}/recheck`

`202`. Kasus kembali ke `checking` dan masuk antrean analisis lagi. Endpoint pengembang: hanya aktif
untuk toko demo (sesi demo); permintaan lain menjawab `501 not_implemented`. Wajib `X-Requested-With`
(berlaku untuk semua POST).

### `GET /api/cases/{id}/proof`

Paket bukti banding (PDF) untuk kasus ini. Butuh sesi pemilik kasus; `404 not_found` kalau paket belum dibuat.

- `200` dengan `Content-Type: application/pdf`, `Content-Disposition: inline`, `Cache-Control: private`,
  `X-Content-Type-Options: nosniff`, dan `Content-Security-Policy: default-src 'none'; sandbox`.
- Isi: ringkasan kasus (barang, nomor pesanan, klaim pembeli), daftar temuan yang dikonfirmasi seller
  (kalimat + frame + detik + sumber video: pembeli atau seller), alasan banding dalam kalimat biasa,
  kode persetujuan 8 karakter, serta tanggal dan waktu. Hanya temuan yang dikonfirmasi yang masuk.
  Ukuran ≤ 5 MB; semua gambar di-encode ulang ke JPEG.

### `POST /api/cases/{id}/dev-dispute-result` (hanya toko demo)

Body: `{ "result": "won" | "lost" }`. Menetapkan hasil banding di marketplace tiruan, lalu menyinkronkan
kasus: status menjadi `Selesai` dengan `outcome.type` = `appeal_won` (dana tetap milik seller, `amount` 0)
atau `appeal_lost` (`amount` = nominal refund), dan riwayat kasus mencatat hasilnya. Bila banding belum
ada di marketplace, menjawab `409 dispute_not_started` dengan pesan yang menjelaskan bahwa banding belum
diajukan; penolakan marketplace lain pada rentang 4xx diteruskan sebagai 4xx. Permintaan selain toko demo
menjawab `501 not_implemented`.

---

## Persetujuan

### `POST /api/cases/{id}/approvals`

Body:

```json
{ "option": "accept" | "partial" | "dispute" | "accept_offer", "amount": 26700, "revision": 3, "frames": [{ "at": "0:14", "source": "seller" }] }
```

`amount` hanya untuk `partial` (wajib, 1 sampai harga barang dikurangi 1) dan `accept_offer` (harus sama dengan `offer.counter.amount`).

`frames` hanya untuk `dispute` dan **wajib**: daftar frame bukti yang sudah diperiksa seller. Server memeriksa
bahwa daftarnya tidak kosong dan setiap frame (`at` + `source`) adalah frame dari temuan kasus itu
(terdaftar di `evidence.frames` dan dikutip `findings`); selain itu `422 invalid_input` dengan
`field: "frames"`. Konfirmasi ditegakkan di server, bukan hanya di UI.

Respons **ApprovalRequest**:

```json
{
  "id": "apr_8f2c",
  "gate": "G2",
  "title": "Ajukan banding untuk retur Botol minum 1 L + tutup, lengkap dengan buktinya?",
  "calls": [
    {
      "endpoint": "returns.dispute",
      "args": {
        "return_sn": "2612110187",
        "reason": "barang dikirim sesuai pesanan"
      }
    },
    {
      "endpoint": "returns.upload_proof",
      "args": {
        "return_sn": "2612110187",
        "files": ["paket-bukti-2612110187.pdf", "2 potongan video packing"]
      }
    }
  ],
  "effect": "Marketplace akan meninjau banding ini. Dananya ditahan sampai ada keputusan.",
  "irreversible": true,
  "amount": null,
  "payload_hash": "3f9a2c71e0b4…(64 hex)",
  "expires_at": "2026-12-12T09:00:00Z",
  "proof_url": "/api/cases/R-01/proof"
}
```

| `option`       | Gerbang | Panggilan                                 |
| -------------- | ------- | ----------------------------------------- |
| `accept`       | G1      | `returns.confirm`                         |
| `partial`      | G1      | `returns.offer`                           |
| `dispute`      | G2      | `returns.dispute`, `returns.upload_proof` |
| `accept_offer` | G3      | `returns.accept_offer`                    |

Antarmuka menampilkan `calls` sebagai satu kalimat bahasa seller per panggilan (mis. "Terima retur. Dana Rp89.000 dikembalikan ke pembeli."), bukan sebagai nama method. `amount` berisi nominal yang dikirim; untuk `accept` boleh `null` dan antarmuka memakai nilai barang, untuk `dispute` selalu `null`. `proof_url` (hanya `dispute`) adalah tautan paket bukti PDF. Isi `calls` dan `payload_hash` tidak berubah oleh tampilan ini.

Untuk `dispute`, `payload_hash` mengikat alasan banding (`returns.dispute` args), daftar frame yang
dikonfirmasi, dan `pdf_sha256` pada args `returns.upload_proof` — yaitu hash SHA-256 isi PDF (semua
bagian kecuali kode persetujuan, yang dikosongkan saat menghitung hash supaya kode persetujuan bisa
memuat 8 karakter pertama `payload_hash` tanpa ketergantungan melingkar). PDF dibangun deterministik:
berkas final berbeda dari yang di-hash hanya pada 8 karakter kode persetujuan, dan saat approve PDF
dibangun ulang dari isi persetujuan (berkas di disk tidak bisa ditukar).

### `POST /api/approvals/{id}/approve`

Body: `{ "payload_hash": "<64 hex>" }`. `payload_hash` adalah SHA-256 penuh (64 karakter hex) dari isi aksi yang dikanonikkan. Antarmuka hanya **menampilkan** 8 karakter pertama, tapi selalu mengirim nilai penuh. Server menerbitkan token, adapter memverifikasi, lalu memanggil marketplace.

Berhasil:

```json
{ "status": "sent", "message": "Banding terkirim bersama buktinya.", "case": CaseDetail }
```

Gagal: `409 approval_expired`, `409 case_changed`, `409 approval_used`, `502 marketplace_error`.

### `POST /api/approvals/{id}/cancel`

`204`. Dicatat di riwayat sebagai "Dibatalkan".

---

## Riwayat keputusan

### `GET /api/audit`

```json
{
  "entries": [
    {
      "id": "aud_31",
      "at": "2026-12-12T08:31:00Z",
      "case_id": "R-01",
      "item": "Botol minum 1 L + tutup",
      "action": "Ajukan banding",
      "endpoints": ["returns.dispute", "returns.upload_proof"],
      "amount": null,
      "approved_by": "Dewi Wulandari",
      "result": "sent",
      "payload_hash": "3f9a2c71e0b4…(64 hex)"
    }
  ]
}
```

`result`: `sent`, `failed`, `expired`, `cancelled`.

---

## Unggah video packing

### `POST /api/uploads` (multipart)

Kolom: `order_sn` (teks), `file` (MP4 atau MOV, maksimal 100 MB).

```json
{
  "order_sn": "261211KQ8M3T2B",
  "matched": true,
  "case_id": null,
  "duration_s": 27
}
```

`matched = false` artinya nomor pesanan belum ada di data toko. Video tetap disimpan dan akan dicocokkan saat pesanan muncul.

---

## Trace kasus

`GET /api/cases/{id}/trace` mengembalikan semua catatan trace kasus. Satu catatan = satu langkah:
panggilan tool, analisis model, atau keputusan manusia. Tahap 1 sampai 3 diisi agen pemeriksa
(slice 3a); tahap 4 sampai 6 masih diisi dari data kasus dan Riwayat keputusan seperti sebelumnya
(slice 4 mengisinya dari server).

```json
{
  "case_id": "R-01",
  "steps": [
    {
      "round": 1,
      "stage": 2,
      "step": 2,
      "attempt": 1,
      "kind": "read",
      "status": "done",
      "started_at": "2026-12-12T08:44:06Z",
      "finished_at": "2026-12-12T08:44:07Z",
      "label": "Buka video packing, detik 0:12–0:16",
      "tool": "evidence.extract_frames",
      "params_ringkas": "order_sn 261209HC4P7R1D, detik 0:12–0:16",
      "result_ringkas": "5 potongan gambar diambil.",
      "payload_hash": null
    }
  ]
}
```

| Kolom | Arti |
| ----- | ---- |
| `round` | Putaran, mulai 1. Naik saat pembeli membalas tawaran dengan nominal lain: tahap 4 sampai 6 muncul lagi (G3) dengan `round` 2. Putaran lama tidak pernah diubah atau dihapus. |
| `stage` | 1 Ambil data retur, 2 Periksa bukti, 3 Hitung pilihan, 4 Keputusanmu, 5 Kirim ke marketplace, 6 Tunggu hasil. Putaran 2 dan seterusnya hanya berisi tahap 4 sampai 6. |
| `step` | Urutan langkah di dalam tahap, mulai 1. |
| `attempt` | Percobaan ke-n untuk langkah yang sama (kirim ulang setelah gagal, "Siapkan ulang" setelah kedaluwarsa), mulai 1. Status tahap dihitung dari percobaan terakhir; percobaan lama tetap tampil. |
| `kind` | `read` (baca), `analyze` (analisis), `write` (aksi tulis ke marketplace), `decision` (keputusan seller di gerbang G1/G2/G3), `wait` (menunggu pembeli atau marketplace). |
| `status` | `queued`, `running`, `waiting` (menunggu seller), `done`, `failed`, `skipped`, `expired`, `cancelled`, `changed` (kasus berubah). |
| `started_at`, `finished_at` | ISO 8601 UTC atau `null`. |
| `label` | Kalimat untuk seller. Tidak memuat nama tool, `return_sn`, atau kode hash. |
| `tool` | Nama tool atau method, atau `null` untuk `decision` dan `wait`. Hanya tampil di detail teknis. |
| `params_ringkas` | Parameter penting dalam satu baris teks, atau `null`. |
| `result_ringkas` | Ringkasan hasil dalam satu atau dua kalimat, atau `null`. |
| `payload_hash` | SHA-256 penuh (64 hex) isi aksi yang disetujui, hanya untuk `write`. Antarmuka menampilkan 8 karakter pertama. |

Kolom opsional: `gate` (`G1`, `G2`, `G3`, untuk `decision`), `confidence` (`high`, `medium`, `low`, untuk langkah yang mencatat temuan), `status_text` (kata status pengganti, mis. "Ditolak" untuk banding yang ditolak), `catatan` (catatan pendek untuk ringkasan tahap, mis. "tidak ada video packing").

Tahap tidak disimpan: antarmuka mengelompokkan catatan per `round` dan `stage`. Tahap tanpa catatan tampil "Belum dimulai". Status tahap: ada `failed` jadi Gagal; ada `waiting` jadi Menunggu kamu; ada `running` jadi Berjalan; ada `expired`, `changed`, atau `cancelled` jadi status itu (netral); semua `done` atau `skipped` jadi Selesai (semua `skipped` jadi Dilewati); semua `queued` atau kosong jadi Belum dimulai.

Selama tahap 4 menunggu, aksi tulis yang akan dikirim (tahap 5) boleh dikirim server sebagai `queued` dengan `payload_hash` dari persetujuan yang sedang terbuka; antarmuka menggantikannya dengan isi panel persetujuan yang aktif.

### Kolom tambahan catatan analyze (slice 3a)

Langkah `analyze` yang merupakan panggilan model membawa dua kolom tambahan: `input_tokens` dan
`output_tokens` (dari usage metadata model). Hanya muncul di detail teknis; tidak ditampilkan ke seller.

### SSE

`GET /api/cases/{id}/events` mengirim satu catatan trace per event `trace` (bentuk di atas); antarmuka
mengganti catatan dengan `round`, `stage`, `step`, `attempt` yang sama, atau menambahkannya kalau belum ada.
Server juga mengirim ulang semua catatan tersimpan sebagai snapshot saat aliran dibuka, jadi antarmuka yang
tersambung belakangan (atau setelah app di-restart) tidak kehilangan langkah.

```
event: trace
data: {"round": 1, "stage": 2, "step": 2, "attempt": 1, "kind": "read", "status": "running", "started_at": "2026-12-12T08:44:06Z", "finished_at": null, "label": "Cari video packing", "tool": "evidence.open_packing_video", "params_ringkas": null, "result_ringkas": null, "payload_hash": null}
```

### Kuota model dan cache (slice 3a)

- Kalau kuota model penuh (429/RESOURCE_EXHAUSTED), kasus TETAP berstatus `checking` dan mendapat
  langkah netral "Pemeriksaan tertunda, dicoba lagi otomatis"; pemeriksaan dijadwalkan ulang otomatis.
  Tidak pernah ada pesan error mentah ke seller.
- Kasus dengan isi identik (detail retur + bukti + versi aturan/prompt + model) memakai hasil cache
  bersama, tanpa panggilan model lagi — termasuk antar toko.
- `ANALYZE_ONLY=R-01,R-03` (env): hanya kasus yang disebut dianalisis; kasus lain tetap `checking`
  dengan langkah netral "Belum dijadwalkan". Kosong = semua kasus.
