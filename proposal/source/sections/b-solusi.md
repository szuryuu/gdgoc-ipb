# 2. Solusi yang Ditawarkan

<app-name> adalah aplikasi web dengan agen AI yang memeriksa setiap pengajuan retur, menyiapkan bukti dan hitungannya, lalu menjalankan keputusan ke marketplace setelah seller menyetujuinya. Aplikasi juga bisa dipasang di ponsel.

2.1 Fitur utama

Antrean retur berdasarkan sisa waktu. Kasus kritis muncul sebagai peringatan di semua halaman.

Pemeriksaan bukti berdampingan. Bukti pembeli dibandingkan dengan video packing, dan setiap temuan menyebut detik sumbernya.

Tiga pilihan dengan hitungan rugi. Terima, refund sebagian, atau banding, masing-masing dengan rugi, kekuatan bukti, dan lama proses yang dihitung oleh kode.

Eksekusi dengan persetujuan. Setiap aksi ditahan di panel yang menampilkan panggilan API dan akibatnya; banding disertai paket bukti PDF.

Bukti packing dan notifikasi. Video packing terhubung ke nomor pesanan, dan notifikasi dikirim lewat Telegram.

2.2 Keunggulan dibanding solusi yang ada

<app-name> memakai bukti yang sudah ada untuk menilai, menghitung, dan mengeksekusi keputusan dengan persetujuan seller.

Gambar: Perbandingan solusi yang ada

Solusi | Yang sudah dikerjakan | Yang belum dikerjakan

Seller Centre bawaan marketplace | Daftar retur, tombol terima atau banding, unggah bukti manual, pengingat banding | Seller tetap mencari, menilai, dan menyusun bukti sendiri

Ginee Return Management | Menerima refund dan retur dari beberapa marketplace | Untuk Shopee belum mendukung penolakan; tidak menganalisis bukti

BigSeller After-sales | Status retur dan fitur Pembeli Berisiko untuk pencegahan | Tidak menganalisis bukti per kasus dan tidak menyusun banding

Aplikasi rekam packing (S Record, PackRight) | Merekam video packing per pesanan | Menyimpan video, tetapi tidak memakainya untuk memutuskan atau membela retur

2.3 Pembagian peran agen dan manusia

Jika bukti pembeli kuat, misalnya barang retak dan kardusnya penyok, saran <app-name> adalah menerima retur.

Gambar: Pembagian peran dan batas kendali

Pihak | Mengerjakan | Tidak boleh

Agen AI (model bahasa + vision) | Memecah kasus jadi langkah, memanggil tool, membaca gambar dan video, menulis penjelasan dan alasan banding | Mengubah angka, memutuskan sendiri, mengirim aksi tanpa token persetujuan, menuduh pembeli

Aturan (kode Go) | Kebijakan, tenggat, hitungan rugi, kekuatan bukti, pilihan yang disarankan | --

Seller | Semua keputusan yang mengubah status retur atau memindahkan uang | --
