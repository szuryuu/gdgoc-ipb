# Aturan

Tabel deterministik yang menghitung saran dan tiga pilihan per kasus (internal/app/rules).
**Model hanya mengamati dan menulis penjelasan; angka dan saran di halaman ini dihitung kode, bukan LLM.**
Setiap baris tabel punya test di `internal/app/rules/rules_test.go`.

## Masukan

| Nama | Sumber | Nilai |
| ---- | ------ | ----- |
| `reason` | detail retur marketplace | `ITEM_DAMAGED`, `MISSING_ITEM`, `NONRECEIPT`, `DIFFERENT_COLOR`, `WRONG_SIZE`, atau kode lain |
| `buyer` | temuan model, sisi `buyer` | kekuatan terkuat: `none`, `low`, `medium`, `high` (dari `clarity` temuan) |
| `seller` | temuan model, sisi `seller` | kekuatan terkuat: `none`, `low`, `medium`, `high` |
| `qty` | detail retur | jumlah barang (1 bila tidak ada) |
| `price` | detail retur | harga barang dalam rupiah |
| `confidence` | model, 0–1 | dicatat untuk penelusuran, **tidak dipakai** menghitung keputusan |
| video pembeli | pengamatan video | barang/kondisi yang terlihat, awal video paket, dan nomor label bila terbaca lengkap |

Sebelum tabel: temuan kosong → pemeriksaan **gagal** (`check_failed`), tidak ada saran, tidak ada angka yang dikarang. Angka keyakinan model tidak pernah menjadi dasar keputusan Go.

## Tabel (baris pertama yang cocok menang)

| # | Kondisi | Saran | Keyakinan saran |
| - | ------- | ----- | --------------- |
| R1 | `reason = ITEM_DAMAGED` dan `buyer ≥ high` | **Terima** — kerusakan kemungkinan di perjalanan/cacat produksi | `high` bila `seller ≥ high`, selain itu `low` |
| R2 | `reason = MISSING_ITEM` dan `seller ≥ high` (video packing memperlihatkan barang lengkap) | **Banding** dengan paket bukti | `high` |
| R3 | `reason = WRONG_SIZE` dan `seller ≥ high` (ukuran sesuai pesanan) | **Terima** | `high` |
| R4 | `reason = WRONG_SIZE` | **Terima** — salah ukuran adalah pilihan pembeli, bukan cacat | `low` |
| R5 | `reason = NONRECEIPT` dan `seller ≥ high` (bukti serah terima kurir) | **Banding** dengan bukti pelacakan | `high` |
| R6 | `reason = NONRECEIPT` | **Refund sebagian 30%** — tanpa bukti serah terima banding lemah | `low` |
| R7 | `reason = DIFFERENT_COLOR` dan `seller ≥ high` (foto katalog/pencahayaan) | **Refund sebagian 30%** — warna sulit dibuktikan dua pihak | `medium` |
| R8 | `reason = DIFFERENT_COLOR` | **Refund sebagian 30%** | `low` |
| R9 | `buyer ≥ high` dan `seller ≥ high` saling bertentangan | **Refund sebagian 30%** — bukti kedua pihak ambigu | `medium` |
| R10 | `reason = MISSING_ITEM` dan `qty > 1` | **Refund sebagian seharga 1 unit** (`price / qty`) | `low` |
| R11 | `reason = MISSING_ITEM` | **Refund sebagian 30%** | `low` |
| R12 | `buyer ≥ high` (bukti pembeli kuat, tidak ada bantahan) | **Terima** | `low` |
| R13 | selain di atas (tidak ada bukti kuat dari kedua pihak) | **Refund sebagian 30%** | `low` |
| R14 | video pembeli memperlihatkan barang yang diklaim hilang | **Banding** kandidat, kuning sampai seller memeriksa frame | `low` |
| R15 | video pembeli memperlihatkan barang rusak dan video packing tidak ada | **Terima** (atau refund sebagian bila alasan/aturan lain lebih spesifik) | `low` |

Aturan pengamatan video: video unboxing selalu bukti pembeli dan video packing selalu bukti seller; pemiliknya ditentukan server dari jenis unggahan, bukan oleh model. Video yang tidak mulai dari paket tertutup adalah temuan kuning; nomor label hanya bukti bila terbaca lengkap dan berbeda dari nomor pesanan; nomor sebagian/tidak terbaca netral. Kondisi segel hanya penunjuk netral "Periksa kondisi paket di detik X", tidak pernah kesimpulan otomatis. Keyakinan `low` berarti saran kuning "butuh penilaianmu" — termasuk semua kasus tanpa bukti seller (video packing).

## Hitungan (selalu oleh kode)

| Pilihan | Rugi | Keterangan |
| ------- | ---- | ---------- |
| Terima | `price` | nilai barang kembali dan ongkir retur tidak diketahui, jadi dihitung 0 |
| Refund sebagian | nominal yang ditawarkan | R10: `price / qty`; lainnya 30% dari `price` |
| Banding | `0` (kalau menang) | catatan pilihan menyebut `price` sebagai rugi kalau banding ditolak |

Tiga pilihan selalu ditampilkan lengkap dengan ruginya; pilihan yang disarankan ditandai `recommended`.
Aturan tidak pernah memaksa satu pilihan: seller yang memutuskan di gerbang G1.
