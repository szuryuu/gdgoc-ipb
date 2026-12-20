# Mock API

Marketplace tiruan (`cmd/mock`, `:8081`), dimodelkan mengikuti format publik Shopee Returns API v2 (nama field belum diverifikasi). Ini bukan klaim kompatibilitas. Paket `internal/mock/...` tidak boleh meng-import `internal/app/...` (dijaga `internal/mock/boundary_test.go`).

**Status: bentuk respons masih tebakan.** `docs/shopee-returns-reference.md` (PRD §10.1) belum ada, jadi semua nama field, kode error, dan nilai enum di bawah ditulis dari ingatan terhadap Shopee Open Platform v2 dan harus dicocokkan dengan dokumentasi resmi sebelum klaim "kompatibel" dipakai di proposal. Lihat bagian "Yang masih tebakan".

## Tanda tangan

Semua endpoint `/api/v2/...` memakai query `partner_id`, `timestamp` (detik Unix, toleransi ±5 menit), `sign`, dan opsional `shop_id`, `access_token`.

```
sign = hex( HMAC-SHA256( key = MARKETPLACE_PARTNER_KEY,
                         pesan = partner_id + api_path + timestamp + access_token + shop_id ) )
```

`access_token` dan `shop_id` yang kosong tidak ikut dalam pesan. Kunci kosong tidak pernah sah. Mock sengaja tidak memeriksa nilai `access_token`/`shop_id`.

## Pembungkus

```json
{ "error": "", "message": "", "request_id": "9f2c...", "response": { ... } }
```

Gagal: `response` tidak ada, `error` terisi. `400 error_param` (parameter hilang atau salah), `403 error_sign` (tanda tangan, partner, atau timestamp salah).

## Endpoint

| Endpoint | Parameter | `response` |
|---|---|---|
| `GET /api/v2/returns/get_return_list` | `page_no` (mulai 0), `page_size` (1–100, bawaan 20) | `{ "more": bool, "return": [Return] }` |
| `GET /api/v2/returns/get_return_detail` | `return_sn` | `ReturnDetail` = `Return` ditambah `evidence` |
| `GET /api/v2/returns/get_evidence_file` | `return_sn`, `name` | isi berkas bukti (bukan JSON); 404 `error_not_found` kalau `name` bukan bukti retur itu |
| `POST /api/v2/demo/create_return` | Hanya saat mock `DEMO_MODE=true`; multipart `item_name`, `order_sn`, `reason`, `complaint`, `price`, `buyer_video`; opsional `packing_video`, maksimal 3 `buyer_photos` | `{ "return_sn": "DEMO-MOCK-..." }`; semua upload disaring ukuran/jenis dan disimpan privat oleh mock |
| `GET /api/v2/order/get_order_detail` | `order_sn_list` (dipisah koma, maks. 50) | `{ "order_list": [Order] }`; pesanan tak dikenal tidak ikut dikembalikan |
| `GET /media/{nama}.svg` | | gambar contoh, tanpa tanda tangan (URL publik seperti CDN) |
| `GET /healthz` | | `{"ok":true}` |

**Return**: `return_sn`, `order_sn`, `reason`, `text_reason`, `image` (URL), `refund_amount`, `currency` (`IDR`), `create_time`, `update_time`, `due_date` (0 = tanpa tenggat), `status`, `user.username`, `item[]` (`name`, `item_price`, `amount`).

**ReturnDetail** menambah `evidence[]`: `{ "name": "bottle.svg", "type": "image" }`. `name` adalah nama berkas di `seed/media/` yang diambil lewat `get_evidence_file`; `type` `image` (foto) atau `video`. Sementara ini seed hanya berisi foto pembeli; R-05 (paket tidak sampai) sengaja tanpa bukti.

**Order**: `order_sn`, `order_status`, `create_time`, `ship_time`, `actual_shipping_fee`, `total_amount`, `item_list[]` (`item_name`, `model_quantity_purchased`, `model_original_price`).

Nominal dalam rupiah (bilangan bulat), waktu dalam detik Unix. Endpoint demo tetap melewati middleware HMAC; app hanya boleh memakainya dari halaman kasus uji saat `DEMO_MODE=true`, lalu membaca kembali retur melalui endpoint GET biasa.

## Data awal

`seed/cases.json`: 8 retur padanan R-01…R-08 di `web/js/fixtures.js` (return_sn, order_sn, alasan, teks pembeli, nilai sama). Waktu ditulis relatif (`created_min_ago`, `due_in_min`, `updated_min_ago`) dan dihitung dari saat mock dijalankan, jadi **memulai ulang mock sama dengan seed ulang dan tenggat dihitung ulang dari sekarang** (`make seed`, `make reset-demo`). Urutan berkas = urutan yang dikembalikan; aplikasi memberi nomor tampilan R-01, R-02, … sesuai urutan kedatangan.

Status awal: enam retur `REQUESTED`, R-05 `SELLER_DISPUTE`, R-08 `ACCEPTED`. Keadaan mock hanya di memori (state banding/tawaran/konfirmasi persisten per toko di `mock.shop_state`); belum ada webhook atau panel simulator.

## Yang masih tebakan

- Pembungkus `error` / `message` / `request_id` / `response`, dan isi `request_id`.
- Kode error `error_param` dan `error_sign`, serta status HTTP-nya (400 dan 403).
- Nama field semua objek di atas, termasuk `more` dan `return` pada daftar retur, `order_list` pada detail pesanan.
- Paginasi: `page_no` berbasis 0 dan `page_size` maksimum 100.
- Nilai `status` retur: `REQUESTED`, `ACCEPTED`, `CANCELLED`, `JUDGING`, `CLOSED`, `PROCESSING`, `SELLER_DISPUTE` (dari sumber sekunder, PRD §9.2).
- Nilai `reason`: `NONRECEIPT`, `ITEM_DAMAGED`, `MISSING_ITEM`, `DIFFERENT_COLOR`, `WRONG_SIZE`. Dua yang terakhir sengaja dibuat agar label antarmuka sama dengan fixture; kode asli Shopee kemungkinan berbeda.
- `get_order_detail`: hanya sebagian field, dan `ship_time` sebagai nama waktu kirim.
- Pesanan tak dikenal menghasilkan daftar kosong (bukan error).
- `accept_offer` dan `get_reverse_tracking_info` belum ada di mock.
- `dispute` (POST, body `return_sn`, `reason`, `idempotency_key`): retur → `SELLER_DISPUTE`. Key sama = idempotent; aksi berbeda = 409 `already_done`.
- `upload_proof` (POST multipart: field `return_sn`, `idempotency_key`, berkas `proof_files`): nama, ukuran, dan sha256 berkas tercatat. Wajib setelah `dispute` (400 kalau belum).
- `demo/set_dispute_result` (POST, hanya `DEMO_MODE`, body `return_sn`, `result: won|lost`): menutup banding (`CLOSED` + `dispute_result`); hasil pertama yang menang. State banding/bukti/hasil persisten di `mock.shop_state`.
