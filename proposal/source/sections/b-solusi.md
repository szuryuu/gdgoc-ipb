Solusi dan Fitur yang Diusulkan

<app-name> adalah aplikasi web yang membantu penjual menangani pengajuan retur
dengan membandingkan bukti dari pembeli dan penjual menggunakan AI, lalu
menyajikan temuan beserta saran tindakan dan perkiraan kerugiannya dalam satu
tampilan. Dengan informasi tersebut, penjual dapat memutuskan secara lebih yakin
apakah akan menerima retur, menawarkan pengembalian dana sebagian, atau
mengajukan banding.

## Fitur Utama

Pengajuan Retur Terintegrasi dengan Shopee
Semua pengajuan retur terkumpul dalam satu halaman beserta statusnya.
Melalui integrasi dengan API Shopee, pengajuan retur dari toko penjual akan
masuk ke daftar ini tanpa perlu dicatat manual.

Pemeriksaan Bukti Retur
Foto dan video dari pembeli dibandingkan dengan video pengemasan dari penjual.
Hasilnya berupa daftar temuan yang dilengkapi cuplikan gambar dan waktu pada
video.

Rekomendasi dan Keputusan Penjual.
Sistem menyarankan tindakan berdasarkan alasan retur dan bukti yang ada.
Penjual tetap bebas memilih untuk menerima retur, menawarkan pengembalian dana
sebagian, atau mengajukan banding. Perkiraan kerugian tiap opsi ditampilkan, dan tidak ada yang
dikirim ke marketplace sebelum penjual mengonfirmasi.

Laporan Bukti Banding
Saat penjual mengajukan banding, temuan yang sudah diperiksa disusun menjadi
laporan PDF berisi ringkasan kasus, cuplikan bukti, dan alasan banding.

Riwayat Keputusan
Setiap keputusan tersimpan beserta proses pemeriksaannya, sehingga bisa
dilihat kembali kapan pun dibutuhkan.

## Rencana Pengembangan

[h]

1.4
|cm|||||

2*Kegiatan | 4c|Minggu

2-5
| 1 | 2 | 3 | 4

Riset masalah: studi data retur, penentuan fitur, dan perancangan awal
| blue!35 | | |

Pengembangan fitur dasar: daftar retur, rekomendasi tindakan, dan
konfirmasi penjual
| | blue!35 | |

Pengembangan fitur bukti: pemeriksaan video dan laporan bukti banding
| | | blue!35 |

Pengembangan lanjutan: unggah video pengemasan, balasan tawaran
pembeli, dan notifikasi Telegram
| | | blue!35 | blue!35

Simulasi: marketplace tiruan, toko contoh, dan kasus retur sintetis
| | blue!35 | blue!35 | blue!35

Pengujian: uji fungsi, uji alur penuh, dan perbaikan kendala
| | blue!35 | blue!35 | blue!35

Rencana alur pengembangan <app-name>.

## Batasan Prototipe

Menggunakan marketplace tiruan
Pengajuan retur pada prototipe disimulasikan melalui API tiruan yang dirancang
dengan mengacu pada endpoint retur Shopee Open Platform v2 .

Menggunakan data sintetis
Seluruh data toko, pembeli, pesanan, dan bukti retur merupakan data buatan.
Pengujian tahap ini difokuskan pada kelancaran alur penanganan retur,
sedangkan ketepatan temuan dan rekomendasi akan divalidasi lebih lanjut menggunakan kasus nyata.

Difokuskan pada Shopee
Cakupan awal prototipe dibatasi pada Shopee sebagai marketplace dengan pangsa
pasar terbesar di Indonesia, yaitu sekitar 54\% dari nilai transaksi pada 2025
.

% Rekomendasi memakai aturan yang terbatas.
% Aturan mencakup jenis alasan retur tertentu, dan ongkos kirim retur belum
% dihitung dalam kerugian. Alasan: data biaya tersebut belum tersedia
% dalam simulasi.
%
% Belum mendeteksi bukti rekayasa.
% Sistem belum dapat memastikan apakah foto atau video telah diedit atau dibuat
% dengan AI. Alasan: deteksi tersebut membutuhkan metode dan pengujian
% tersendiri di luar lingkup prototipe.

% # Solusi
%
% <app-name> adalah aplikasi web dengan agen AI yang membantu penjual mengevaluasi kasus retur dan refund secara terstruktur. Aplikasi berjalan di peramban dan dapat dipasang di ponsel; antarmuka penjual dilayani layanan aplikasi Go yang pada masa lomba membaca dan menulis ke marketplace tiruan berisi data retur sintetis. Sistem memeriksa bukti yang sudah tersedia, menghitung pilihan tindakan beserta ruginya, lalu menjalankan keputusan ke marketplace hanya setelah penjual menyetujuinya.
%
% Fitur utama
%
% Antrean retur berdasarkan sisa waktu. Daftar retur diurutkan menurut sisa waktu tanggapan ke marketplace, dan kasus kritis muncul sebagai peringatan di semua halaman. Penjual melihat kasus yang paling dekat tenggatnya lebih dulu tanpa membuka setiap retur satu per satu.
%
% Pemeriksaan bukti berdampingan. Bukti pembeli dibandingkan dengan video packing pesanan, lalu setiap temuan ditampilkan pada waktu yang sama di kedua berkas dan menyebut detik sumbernya. Penjual dapat menilai apakah kerusakan sudah ada sejak pengemasan, bukan hanya membaca alasan pengembalian dari pembeli.
%
% Tiga pilihan dengan hitungan rugi. Agen menyiapkan tiga pilihan tindakan, yaitu terima retur, refund sebagian, atau banding. Setiap pilihan disertai nominal kerugian, kekuatan bukti, dan lama proses yang dihitung oleh aturan kode Go, bukan oleh model bahasa, sehingga penjual membandingkan angka yang konsisten dan dapat diuji.
%
% Eksekusi dengan persetujuan. Setiap aksi yang mengubah status retur atau memindahkan uang ditahan di panel persetujuan yang menampilkan panggilan API dan akibatnya. Aksi dijalankan hanya setelah penjual menyetujui, dengan token sekali pakai yang terikat ke hash isi aksi; banding disertai paket bukti PDF yang memuat temuan dan rujukan detik videonya.
%
% Riwayat keputusan yang dapat ditelusuri. Saran, pilihan penjual, token persetujuan, dan hasil pengiriman ke marketplace dicatat dalam riwayat keputusan beserta kode persetujuannya, sehingga setiap tindakan dapat ditelusuri kembali.
%
% Keunggulan dibanding solusi yang ada
%
% Alat yang tersedia saat ini umumnya membantu penjual mengelola retur, tetapi belum membantu menilai isi bukti. Tabel berikut membandingkan <app-name> dengan empat solusi terdekat. Seller Centre bawaan marketplace menyediakan daftar retur dan tombol terima atau banding, tetapi penjual tetap harus mencari, menilai, dan menyusun bukti sendiri. Ginee Return Management mengumpulkan retur dari beberapa marketplace, tetapi untuk Shopee belum mendukung penolakan dan tidak menganalisis bukti. BigSeller After-sales menyediakan status retur serta penanda Pembeli Berisiko, namun tidak memeriksa bukti per kasus. Aplikasi perekam packing seperti S Record dan PackRight menyimpan video pengemasan, tetapi video itu tidak dipakai untuk memutuskan atau membela retur.
%
%
%
% Gambar: Perbandingan solusi yang ada
%
%
% Solusi | Yang sudah dikerjakan | Yang belum dikerjakan

%
% Seller Centre bawaan marketplace | Daftar retur, tombol terima atau banding, unggah bukti manual, pengingat banding | Penjual tetap mencari, menilai, dan menyusun bukti sendiri

% Ginee Return Management | Menerima refund dan retur dari beberapa marketplace | Untuk Shopee belum mendukung penolakan; tidak menganalisis bukti

% BigSeller After-sales | Status retur dan fitur Pembeli Berisiko untuk pencegahan | Tidak menganalisis bukti per kasus dan tidak menyusun banding

% Aplikasi rekam packing (S Record, PackRight) | Merekam video packing per pesanan | Menyimpan video, tetapi tidak memakainya untuk memutuskan atau membela retur

%
%
%
%
% Keunggulan <app-name> terletak pada penggabungan pembandingan bukti pembeli dengan video packing beserta rujukan detiknya, hitungan rupiah untuk setiap pilihan dengan aturan yang dapat diuji, serta eksekusi aksi ke marketplace yang selalu melewati persetujuan penjual.
%
% Pembagian peran agen dan manusia
%
% <app-name> membagi pekerjaan antara agen AI, aturan kode, dan penjual. Agen AI memecah kasus menjadi langkah, memanggil tool baca untuk mengambil detail retur, pesanan, dan bukti, mengamati gambar serta video, lalu menulis penjelasan dan alasan banding. Model tidak mengubah angka dan tidak memutuskan sendiri: penetapan angka dan pilihan yang disarankan dipegang kode Go yang menerapkan kebijakan, tenggat, hitungan rugi, dan kekuatan bukti. Penjual adalah satu-satunya pihak yang boleh memutuskan tindakan yang mengubah status retur atau memindahkan uang.
%
% Jika bukti pembeli kuat, misalnya barang retak dan kardusnya penyok, saran <app-name> adalah menerima retur. Bila informasi kurang atau ketidakpastian tinggi, kasus diteruskan kepada penjual dengan catatan bagian yang belum dapat dipastikan. Kendali manusia dijalankan sebagai dua gerbang persetujuan: G1 untuk menerima retur atau menawarkan refund sebagian, dan G2 untuk mengirim banding beserta paket bukti. Adapter marketplace menolak panggilan tulis tanpa token persetujuan yang cocok, sehingga batas kendali berada di kode, bukan di instruksi prompt.
%
%
%
% Gambar: Pembagian peran dan batas kendali
%
%
% Pihak | Mengerjakan | Tidak boleh

%
% Agen AI (model bahasa + vision) | Memecah kasus jadi langkah, memanggil tool, membaca gambar dan video, menulis penjelasan dan alasan banding | Mengubah angka, memutuskan sendiri, mengirim aksi tanpa token persetujuan, menuduh pembeli

% Aturan (kode Go) | Kebijakan, tenggat, hitungan rugi, kekuatan bukti, pilihan yang disarankan | --

% Penjual | Semua keputusan yang mengubah status retur atau memindahkan uang | --

%
%
%
