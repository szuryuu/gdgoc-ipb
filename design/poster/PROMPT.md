# Prompt 1: pasang dan cek (sekali saja)

Kamu bekerja di FigCraft versi ArtCraft (storytold/figcraft) lewat server MCP atau `figcraft-cli`. Folder ini berisi lima poster yang SUDAH JADI dan sudah berlapis. Tugasmu memasangnya, bukan menggambar ulang.

ATURAN
- Jangan membuat, menggambar ulang, menyederhanakan, merapikan, atau menggabungkan (flatten) layer apa pun.
- Jangan mengubah posisi, ukuran, rotasi, warna, urutan, atau nama layer.
- Kalau ada langkah yang gagal, berhenti dan laporkan pesan errornya. Jangan mencari jalan lain dengan menggambar sendiri.

LANGKAH
1. Pasang font dulu. Tanpa font ini teks poster hilang:
   `mkdir -p ~/.local/share/fonts && cp font/PlusJakartaSans.ttf ~/.local/share/fonts/ && fc-cache -f`
   Lalu tutup dan buka lagi FigCraft.
2. Kalau tool `agent_folders` ada, panggil untuk melihat folder yang boleh kamu akses, lalu salin seluruh folder ini ke sana.
3. Buka `Poster Clockwork.figcraft` dengan `open_file`.
4. Pastikan ada satu halaman "Poster Clockwork" berisi tepat 5 frame, masing-masing 1080 x 1350:
   Poster 1 - Jam weker, Poster 2 - Kucing detektif, Poster 3 - Dua tangan, Poster 4 - Isi paket, Poster 5 - Penjual kecil.
5. Pastikan setiap frame punya layer: Latar krem, Logo, Headline, Fitur, Label paket (di dalamnya ada QR CODE), dan layar aplikasi (Layar ponsel atau Layar aplikasi).
6. Jalankan `text.missingFonts`. Plus Jakarta Sans tidak boleh muncul di daftar itu.
7. Ekspor kelima frame ke PNG skala 1 dan bandingkan dengan gambar di `referensi/`. Laporkan bedanya, jangan memperbaikinya sendiri.

CADANGAN, hanya kalau file .figcraft tidak bisa dibuka: buat dokumen baru, lalu jalankan `file.import` untuk setiap file di `svg/` dengan `y: 0` dan `x: 0, 1200, 2400, 3600, 4800` sesuai urutan nomor poster. Hasilnya layer yang sama.

---

# Prompt 2: ganti QR code

Ganti QR code di kelima poster dalam `Poster Clockwork.figcraft`. Tautan baru: [TEMPEL TAUTAN DI SINI]

1. Buat gambarnya: `qrencode -l M -m 0 -s 40 --foreground=1C1B18 -o qr/qr-baru.png "TAUTAN"`
   (kalau belum ada: `sudo dnf install qrencode`)
2. Cari kelima layer bernama "QR CODE" dan catat id-nya.
3. Jalankan `image.replace` dengan `{"ids": [kelima id], "path": "<path lengkap qr-baru.png>"}`.
   Perintah ini mempertahankan posisi, ukuran, dan rotasi. Jangan menghapus lalu membuat layer baru.
4. Simpan, lalu ekspor kelima frame ke PNG skala 1.
5. Pastikan setiap QR hasil ekspor terbaca dan mengarah ke tautan baru. Layer lain tidak boleh berubah.

---

# Prompt 3: ubah hal lain

Di `Poster Clockwork.figcraft`, ubah HANYA [nama layer] pada [nama poster]: [perubahan yang diinginkan].
Jangan menyentuh layer lain dan jangan menggabungkan layer. Simpan, lalu ekspor frame itu ke PNG supaya bisa saya cek.
