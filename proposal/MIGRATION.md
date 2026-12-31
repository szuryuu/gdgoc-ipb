# Catatan Migrasi

## Input yang diterima

- `source/source-proposal.docx` — proposal yang memuat sampul, isi, tiga gambar tersemat, dan draf lama.
- `source/guidebook-software-development.pdf` — guidebook yang menjadi sumber `FORMAT.md`.
- Tidak ada ekspor Markdown Google Docs, template sampul DOCX terpisah, gambar diagram PNG terpisah, atau tangkapan layar aplikasi di `~/techleague/docs/screenshots/` saat migrasi dimulai.

## Keputusan dan keterbatasan

1. **Sampul.** Sampul tidak dibuat ulang. `source/source-proposal.docx` memuat sampul pada halaman pertamanya; target `make cover` mengonversi dokumen itu dengan LibreOffice headless dalam Docker dan mengambil halaman pertama sebagai sampul resmi.
2. **Nama aplikasi dan tim.** `meta.tex` mendefinisikan nama aplikasi sebagai `SaksiRetur` dan nama tim masih sebagai `<team-name>`. Nama ketua dan anggota ditranskripsi dari nama berkas/tabel DOCX.
3. **Draf duplikat tidak dimigrasikan ke isi akhir.** DOCX mempunyai empat paragraf “Latar Belakang” sebelum bagian bernomor `1. Latar Belakang Masalah`, serta bagian `draft lama` setelah Lampiran. Keduanya adalah draf duplikat dan tidak cocok dengan urutan bagian wajib guidebook. Teksnya tetap utuh dalam `source/proposal.docx`; tidak ada teks baru yang dibuat untuk menggantikannya.
4. **Placeholder sumber tidak diisi dengan tebakan.** Teks “Perlu diisi” tentang wawancara seller, kuota model, pemilik peran A/B, dan waktu pemeriksaan tidak dipakai sebagai fakta final. Data tersebut tidak tersedia pada sumber maupun `FACTS.md`; statusnya tidak diarang.
5. **Tech stack dan diagram diperbarui atas instruksi pengguna.** DOCX menyebut FastAPI, LangGraph, dan aturan Python. Implementasi yang dibaca dari `~/techleague` menggunakan Go, `net/http`, PostgreSQL, marketplace tiruan Go, dan SDK Gemini Go. Diagram dan uraian teknis akhir mencerminkan implementasi tersebut, bukan teks teknis lama. Dua diagram PNG baru adalah penyajian ulang fakta implementasi, bukan tambahan klaim produk.
6. **Fitur belum selesai dipisahkan dari fitur berjalan.** `FACTS.md` menyatakan banding, tawaran balik, unggah video packing, Telegram, dan hubungkan toko sebagai *coming soon*. Proposal tidak menyatakannya sebagai implementasi berjalan.
7. **Lampiran tangkapan layar belum dapat dilengkapi.** Direktori sumber sinkronisasi `~/techleague/docs/screenshots/` belum ada. Karena guidebook mewajibkan 3–6 tangkapan layar aplikasi berjalan, `make check` akan menolak PDF sampai tangkapan layar asli tersedia di direktori tersebut. Diagram teknis bukan pengganti tangkapan layar aplikasi.
8. **Sumber daring.** Judul/URL yang bisa diverifikasi dipulihkan ke URL langsung pada Daftar Pustaka. Entri LinkFox/ClawHub tidak dimigrasikan karena halaman spesifiknya tidak ditemukan melalui pencarian. Rujukan Shopee Open Platform hanya dipakai sebagai rencana integrasi, bukan bukti bahwa adapter resmi telah diimplementasikan.
9. **Validasi kesetiaan.** Tidak ada sumber Markdown asli. Berkas `source/sections/*.md` adalah transkripsi baseline per bagian yang dibuat dari DOCX setelah koreksi teknis yang secara eksplisit diminta. Pemeriksaan jumlah kata membandingkan baseline ini terhadap teks hasil ekstraksi PDF; ia tidak dapat membandingkan ekspor Google Docs yang tidak diberikan.
10. **Nama berkas final.** Guidebook hanya memberi pola `SoftDev_Nama Tim_Nama Ketua Tim_Proposal`. DOCX yang diberikan memakai spasi pada nama tim dan ketua. Target `final` mempertahankan spasi di dalam nilai nama serta memakai garis bawah sebagai pemisah bidang, sehingga nama defaultnya `SoftDev_<team-name>_Shafwan Ilham Dzaky_Proposal.pdf`.
11. **Font Docker.** `fc-match` di image `texlive/texlive:latest` memetakan Times New Roman ke Tinos dan Courier New ke Courier, bukan font yang diminta. Build memakai TeX Gyre Termes dan TeX Gyre Cursor yang tersedia di image.

## Verifikasi sumber daring

Diperiksa 19 Desember 2026 dengan permintaan HTTPS langsung, setelah judul/URL dicocokkan melalui pencarian web. Sebelas URL langsung merespons HTTP 200: Mojok, detikNews, detikInet, repositori UGM, kedua halaman BigSeller, Shopee, Ginee, Shopee Open Platform, App Store, dan Shopify App Store. URL artikel Bisnis.com merespons HTTP 403 dari mekanisme anti-bot; hasil pencarian menemukan judul, tanggal, dan URL yang sama, jadi 403 dicatat sebagai pembatasan otomatisasi, bukan tautan mati.

URL langsung yang diverifikasi:

- https://teknologi.bisnis.com/read/20260415/84/1966950/metode-pembayaran-cod-e-commerce-rugikan-seller-untungkan-pembeli-nakal
- https://mojok.co/terminal/retur-barang-shopee-yang-kelewat-mudah-malah-bikin-kepikiran/
- https://news.detik.com/suara-pembaca/d-8023001/shopee-setuju-tanpa-diskusi-pengembalian-barang-yang-sudah-dipakai
- https://inet.detik.com/business/d-8006362/lindungi-penjual-shopee-tingkatkan-sistem-pengembalian-pesanan
- https://etd.repository.ugm.ac.id/penelitian/detail/253467
- https://help.bigseller.com/en_US/detailPage/steps-to-process-shopee-return-and-refund-orders.7675
- https://shopee.co.id/inspirasi-shopee/cara-ganti-rugi-jasa-ekspedisi-yang-didukung-shopee-jika-paket-rusak-atau-hilang/
- https://ginee.com/id/help/return-management/
- https://help.bigseller.com/in/detailPage/pembeli-risiko.9101
- https://open.shopee.com
- https://apps.apple.com/us/app/s-record/id6695760209
- https://apps.shopify.com/packright-1

## Yang perlu disediakan sebelum pengiriman

- 3–6 PNG tangkapan layar aplikasi yang benar-benar berjalan pada `~/techleague/docs/screenshots/`.
- Data wawancara minimal tiga seller bila pernyataan itu ingin dimasukkan.
- Nilai final `<team-name>` di `meta.tex` (nama aplikasi sudah ditetapkan sebagai `SaksiRetur`).
- Konfirmasi bahwa nama berkas akhir dengan spasi di dalam nama diterima oleh dashboard lomba; guidebook tidak mendefinisikan normalisasi spasi.
