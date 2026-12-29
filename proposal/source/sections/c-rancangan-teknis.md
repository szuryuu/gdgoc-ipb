# Rancangan Teknis

<app-name> terdiri dari dua layanan Go dan satu basis data, dengan satu jalur aksi tulis yang dijaga token persetujuan.

Diagram arsitektur sistem

Gambar: Arsitektur <app-name>: aplikasi Go, marketplace tiruan, dan gerbang persetujuan G1.

Aksi tulis ke marketplace hanya bisa lewat adapter, dan adapter menolak panggilan tanpa token persetujuan yang cocok.

Aplikasi Go. Antarmuka, agen, persetujuan, dan sinkronisasi retur.

Marketplace tiruan Go terpisah. Menyediakan API retur bertanda tangan HMAC dan data kasus sintetis.

Adapter ReturnsClient. Implementasi saat ini memakai marketplace tiruan; adapter resmi Shopee adalah rencana integrasi setelah akses developer tersedia.

Alur kerja pengguna dan agen

[H]

Gambar: Alur yang berjalan: agen menyiapkan saran, lalu seller mengambil keputusan pada gerbang G1.

Agen mengerjakan pemeriksaan sampai saran siap. Setiap aksi yang mengubah status retur berhenti di gerbang G1 sampai seller memutuskan. Banding dan tawaran balik merupakan pengembangan berikutnya, bukan fitur yang dinyatakan sudah berjalan.

Spesifikasi integrasi AI

Model dan framework. Agen memakai Gemini API dengan function calling, input gambar, dan output terstruktur. Orkestrasi memakai pekerja Go; state dan jejak audit disimpan ke PostgreSQL agar pemeriksaan dapat ditelusuri. Model pengembangan adalah gemini-3.5-flash-lite; model demo adalah gemini-3.8-flash.

Pembagian kerja di dalam agen. Keputusan tidak diambil langsung oleh model.

Model melihat dan mencatat. Vision mengisi kolom terstruktur: kondisi barang saat packing, kardus dan barang saat dibuka, detik sumber, dan keyakinan per kolom.

Aturan menyimpulkan. Kode Go menerapkan tabel aturan, sehingga saran konsisten dan bisa diuji.

Model menjelaskan. Setiap kalimat untuk seller merujuk detik video sebagai buktinya.

Tool yang dipanggil agen saat ini adalah tool baca berikut.

Gambar: Tool baca yang tersedia untuk agen

Tool | Fungsi

returns.get_return_detail | Detail retur: alasan pembeli, barang, nominal refund, status, dan tenggat.

orders.get_order_detail | Detail pesanan asal: barang, jumlah, harga, ongkir, dan waktu kirim.

evidence.list_buyer_evidence | Daftar berkas bukti yang dilampirkan pembeli.

evidence.open_buyer_evidence | Membuka satu gambar bukti pembeli sebagai media model.

evidence.open_packing_video | Melaporkan ketersediaan video packing; pembukaan potongan video belum tersedia.

Penegakan persetujuan. Persetujuan seller menerbitkan token yang terikat ke hash isi aksi (jenis, nomor retur, nominal, bukti), berlaku 30 menit, dan sekali pakai. Adapter menolak panggilan tulis tanpa token yang cocok, sehingga pengamannya ada di kode, bukan di prompt. Teks dan gambar pembeli diperlakukan sebagai data untuk mencegah prompt injection.

Tech stack

Gambar: Tech stack implementasi saat ini

Lapisan | Teknologi utama

Antarmuka | HTML, CSS, dan JavaScript modul tanpa framework; manifest aplikasi web.

Backend dan agen | Go 1.26.11; net/http, log/slog, dan SDK google.golang.org/genai v1.82.0.

Basis data | PostgreSQL 16; pgx v5.13.0, goose v3.30.2, dan sqlc v1.31.1.

Marketplace | Layanan marketplace tiruan Go dengan API retur dan tanda tangan HMAC-SHA256.

Model AI | Gemini API; model pengembangan gemini-3.5-flash-lite dan model demo gemini-3.8-flash.

Deploy | Docker Compose: aplikasi, marketplace tiruan, dan PostgreSQL.
