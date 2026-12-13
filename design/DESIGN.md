# DESIGN.md — Tech League SoftDev

Sumber kebenaran desain. Agent WAJIB membaca file ini dan `design/tokens.json` sebelum membuat atau mengubah layar/komponen. Jangan menambah warna, font, atau ukuran di luar token.

## Prinsip

1. **Manusia memegang kendali, dan itu terlihat.** Setiap aksi agent harus bisa dibaca sebelum dijalankan: apa, ke mana, dampaknya, bisa dibatalkan atau tidak.
2. **Netral mendominasi, warna punya arti.** ±90% permukaan netral. Empat warna GDG hanya dipakai sebagai *status*, tidak pernah sebagai dekorasi.
3. **Transparan, bukan ajaib.** Tampilkan rencana, tool call, dan hasil. Tidak ada animasi "berpikir" kosong tanpa informasi.
4. **Padat tapi tenang.** Ini alat kerja, bukan landing page.

## Arti warna (tidak boleh ditukar)

| Warna | Arti | Dipakai untuk |
|---|---|---|
| Biru `#4285F4` | Informasi, proses berjalan, agent | Tombol utama **di luar gerbang persetujuan** (mis. "Buka kasus", "Simpan video", "Coba lagi", "Siapkan ulang"), langkah yang sedang berjalan, fokus, saran/pilihan yang disarankan, Callout informasi (sesi berakhir, tawaran terkirim), bilah "Menunggu balasan pembeli" |
| Kuning `#FBBC04` | Perlu penilaian manusia | Badge & panel approval gate, peringatan, **keyakinan rendah**, kode Telegram kedaluwarsa |
| Hijau `#34A853` | Berhasil | Status sukses, tombol utama **di dalam gerbang persetujuan** (kata kerja spesifik: "Ajukan banding", "Setujui Rp25.600"), bilah "Berhasil." |
| Merah `#EA4335` | Gagal atau ditolak | Tombol "Batal"/"Tolak", pesan gagal ("Belum terkirim", "Video belum tersimpan"), login gagal, izin ditolak, aksi destruktif ("Putus koneksi"), banding ditolak. Satu tambahan: **peringatan batas waktu kritis** (UrgentAlert di header dan hitung mundur kritis). Di header, merah **hanya** untuk UrgentAlert |
| Netral (`neutral.100`, garis `neutral.400`) | Kedaluwarsa, dibatalkan, kasus berubah | Panel "Persetujuan kedaluwarsa", panel "Kasusnya berubah", badge "Kedaluwarsa" dan "Dibatalkan" di Riwayat. **Jangan memakai merah untuk kedaluwarsa**: itu bukan kegagalan |

- Kuning **tidak pernah** dipakai sebagai warna teks di atas latar terang. Pakai `text-on-light.yellow` atau teks gelap di atas `tint.yellow`.
- Untuk latar badge/panel status pakai `tint.*`, bukan warna brand penuh.
- Jangan menaruh keempat warna berdampingan sebagai hiasan (strip, logo tiruan, gradient).

## Tipografi

- UI: **Plus Jakarta Sans**. Ukuran body 16px, sekunder 14px, label 12px. Maksimal 2 bobot per layar (400 & 600).
- Judul halaman dan judul kasus: `2xl` (32px), bobot 600.
- **Harga, rugi, dan hitung mundur**: Plus Jakarta Sans 600 dengan `tabular-nums` (OpenType `tnum`). **Bukan mono.**
- Data teknis: **JetBrains Mono 14px**. Dipakai **hanya** untuk nama endpoint dan tool, nomor pesanan, `return_sn`, ID kasus (R-01), dan isi log teknis (LogEntry). Tidak untuk harga, durasi, atau teks biasa.
- Pengecualian ukuran mono (v4): **12px** untuk kode kecil, yaitu kode isi (hash 8 karakter) di baris kunci panel persetujuan, serta baris kode galat di bawah pesan gagal (`server_error (500)`, `network`); **32px** hanya untuk kode Telegram (6 karakter, spasi huruf lebar). Hitung mundur di baris kunci tetap Plus Jakarta Sans tabular-nums, bukan mono. Kode isi di tabel Riwayat tetap mono 14px (data teknis biasa).
- **Pixelify Sans** hanya untuk poster dan pitch deck. Dilarang di UI aplikasi.

## Layout

- Kelipatan 4px (lihat `size.space`). Padding kartu 16px, jarak antar-seksi 24–32px.
- Radius: 8px untuk kartu & input, pill hanya untuk badge status dan tombol utama.
- Border 1px `neutral.200` lebih diutamakan daripada bayangan. Bayangan maksimal satu level, hanya untuk elemen yang melayang (dialog, menu).
- Border tebal `size.border.strong` (2px): untuk pilihan yang disarankan dan bukti yang dirujuk, ditambah **garis bawah tab aktif** di header (keputusan pemilik, v3). Tidak untuk dekorasi.
- Bayangan: belum ada token bayangan di `tokens.json`. AccountMenu memakai garis 1px saja sampai token bayangan disetujui.

### Tiga lapis permukaan (layar kasus)

| Lapis | Token | Dipakai untuk |
|---|---|---|
| Latar | `neutral.50` | halaman |
| Meja periksa | `neutral.100`, tanpa garis | area bukti |
| Kartu keputusan | `neutral.0` + garis 1px | pilihan, daftar, antrean |
| Bilah saran | `neutral.900`, teks `neutral.0` | **satu-satunya** blok gelap per layar kasus |

**Pengecualian: tanda brand.** Kotak 28px `neutral.900`, radius 8, berisi ikon `undo-2` putih (di header, layar Masuk, layar Hubungkan toko) **tidak dihitung** sebagai blok gelap. Di layar kasus, VerdictBar tetap satu-satunya blok gelap lain.

**Pengecualian `neutral.900` (v4, keputusan pemilik):** (1) **Toast**, melayang sementara di atas layar (termasuk layar kasus), bukan bagian tata letak kasus; (2) **NetBanner**, bilah tipis di atas header; (3) **chip filter yang aktif** di Riwayat; (4) **scrim** di belakang Modal (`neutral.900` 45%, bukan blok konten). Selain itu, aturan "satu blok gelap per layar kasus" tetap.

Satu titik fokus per layar: di layar kasus = perbandingan bukti dan bilah saran; di antrean = kasus paling mendesak.
- Mobile 390×844 sebagai acuan; satu kolom.

## Tiga layar inti (prioritas)

1. **Rencana agent** — daftar sub-task bernomor, status tiap langkah (antre / berjalan / menunggu / selesai / gagal), tool yang akan dipanggil terlihat.
2. **Approval gate** — panel `tint.yellow`: aksi yang diminta, target, data yang akan diubah (diff/ringkasan), risiko, apakah bisa dibatalkan. Tombol: Setujui (hijau), Tolak (merah, outline), Ubah (netral). Tidak ada auto-approve tersembunyi.
3. **Log eksekusi** — timeline tool call dengan nama tool (font mono), input ringkas, hasil, durasi. Error ditampilkan apa adanya, tidak disembunyikan.

## Dilarang (anti-slop)

- Gradient ungu–biru, teks gradient, glassmorphism, glow.
- Ikon sparkle ✨ sebagai penanda "AI".
- Hero besar dengan judul generik ("Revolutionize your workflow").
- Kartu bertumpuk di dalam kartu; grid tiga kartu fitur identik.
- Data palsu yang terlalu sempurna (99,99%, "John Doe", "Acme"). Pakai data sintetis yang masuk akal dalam konteks Indonesia.
- Emoji di label tombol atau judul.
- Logo Google/GDG atau tiruannya di dalam aplikasi. Satu-satunya pengecualian: logo "G" resmi di tombol Masuk dengan Google (keputusan 20).

## Header, masuk, dan hubungkan toko

- **Header (AppHeader v3)**: tinggi 64, latar `neutral.0`, garis bawah 1px. Kiri: tanda brand + "ReturJaga", pil toko, tab **Antrean retur, Unggah packing, Riwayat**. Kanan: UrgentAlert (opsional), status Telegram, avatar 32px. Tab aktif: teks `neutral.900` + garis bawah 2px `neutral.900`; tab lain `neutral.600`. Status Telegram: "Notifikasi Telegram aktif" (titik hijau 8px) atau, kalau belum terhubung, tautan biru "Hubungkan Telegram" dengan ikon lonceng.
- **Header di HP (390 px)**: hanya tanda brand (tanpa tulisan "ReturJaga"), tiga tab dengan label pendek (**Antrean, Unggah, Riwayat**) dan avatar. Pil toko, status Telegram, dan UrgentAlert disembunyikan.
- **UrgentAlert** muncul di semua halaman **kecuali** antrean dan halaman kasus yang sedang kritis itu sendiri (peringatan itu akan menunjuk ke halaman yang sama).
- **Label "Toko contoh"**: netral (latar `neutral.0`, garis `neutral.200`, teks `neutral.600`). Kuning tetap khusus "menunggu manusia".
- **Logo pihak ketiga tidak digambar, kecuali "G" Google (keputusan 20).** Tombol Google memakai logo "G" resmi 20px (SVG lokal, tidak diubah ukuran atau warnanya) di sebelah kiri teks "Masuk dengan Google"; latar `neutral.0`, garis 1px `neutral.600`, teks `neutral.900`. Logo Shopee diganti kotak 40px `neutral.100` bertuliskan "Logo"; nama "Shopee" ditulis sebagai teks biasa.
- **Ajakan pasang aplikasi (InstallCard)** hanya di **bawah** antrean, setelah semua kelompok. Tidak boleh di atas kasus paling mendesak.
- **Kode kasus (R-01 dst.)** hanya muncul di baris info kecil (meta kasus, baris antrean, CaseHero). Judul, peringatan, dan panel persetujuan menyebut **nama barang**.

## Kondisi layar (v4)

Setiap layar punya kondisi kosong, memuat, gagal, dan tidak ditemukan. Aturannya:

1. **Satu aksi berikutnya.** Setiap kondisi kosong atau gagal punya **tepat satu tombol utama (biru)**. Tidak ada layar buntu. Tombol kedua (netral) boleh ada, tapi bukan yang utama.
2. **Pesan gagal menyebut akibatnya.** Seller harus tahu uangnya aman: "Tidak ada yang berubah di marketplace", "Tidak ada yang dikirim". Kode teknis (`server_error (500)`, `network`) hanya baris kecil mono 12px di bawah pesan, untuk dilaporkan ke tim.
3. **Arti warna kondisi** mengikuti tabel di atas. Kedaluwarsa, dibatalkan, dan kasus berubah **netral**, bukan merah.
4. **StateBlock**: kartu `neutral.0` + garis 1px, lebar maksimal 560, ikon bulat 48 (latar `neutral.100`; merah tint untuk gagal dan koneksi putus), judul 24/600, teks, tombol, baris kode opsional. Ikon: inbox (kosong), server (gagal), wifi-off (koneksi putus), search (tidak ditemukan).
5. **Callout**: ikon 20 + teks 14, judul tebal di awal kalimat. Kuning (keyakinan rendah, kode Telegram kedaluwarsa), merah (login gagal, izin ditolak), biru (sesi berakhir, tawaran terkirim).
6. **Toast** (kanan atas, di bawah header; di HP selebar layar), **Modal** (lebar 440; Bahaya = judul dan tombol merah) dan **NetBanner** (bilah `neutral.900` menempel di atas header). Belum ada token bayangan, jadi Modal dan Toast memakai garis 1px, bukan bayangan. Scrim di belakang Modal: `neutral.900` 45%.
7. **Skeleton**: blok `neutral.100` tanpa teks, tanpa animasi di desain statis.
8. **Panel persetujuan (ApprovalPanel v4, diganti v5 oleh keputusan 15)**: setiap panel berstatus Siap punya **baris kunci**: gembok + "Berlaku 29:59" (12px). Di HP panel **diringkas**: judul, "Tidak bisa ditarik kembali", kolom nominal (kalau ada), tombol, dan tautan "Lihat yang akan dikirim" yang membuka rincian. Peringatan tidak pernah ikut disembunyikan. Panel yang **bukan persetujuan** (Belum terkirim, Kedaluwarsa, Kasus berubah) memakai tombol utama **biru** ("Coba lagi", "Siapkan ulang", "Muat ulang kasus"), bukan hijau: hijau hanya untuk aksi yang benar-benar dikirim ke marketplace.
9. **Tidak ada kaki halaman.** Tautan "Docs", tombol "Simulasi: …", kotak "Simulasi keputusan marketplace", dan halaman daftar kondisi di prototipe adalah alat uji, bukan produk. Keterangan simulasi cukup satu baris di kartu Shopee (layar Hubungkan toko): "Server tiruan, mengikuti format Shopee Returns API".
10. **CaseRow v3 (baris antrean)**: semua kolom memakai pola sama, label kecil `neutral.600` di atas dan isi di bawah: Barang, Nilai (rata kanan), kolom terakhir. Di kelompok "Perlu keputusanmu" kolom terakhir berisi **Saran** tanpa badge. Di kelompok lain berisi **Status**: titik warna 8px + teks, bukan pil. Di HP: ID dan alasan di kiri, sisa waktu di kanan, "Saran: …" atau "Status: …" di baris bawah.

## Gaya bahasa (teks yang dibaca seller)

Seperti seller online Indonesia: kalimat pendek, "kamu", tanpa pembuka/penutup yang menggurui. Istilah baku: **Ajukan banding** (bukan sengketa), **Saran ReturJaga**, **Kata pembeli: …**, **Rugi**, **Perlu keputusanmu / Sedang dicek / Menunggu balasan pembeli / Banding diproses / Selesai**, **Yang akan dikirim**, **Setelah ini**, **Proses / Lihat detail / Lihat proses**, **Menunggu kamu / Berjalan / Selesai / Gagal / Dilewati / Belum dimulai** (status tahap), **Tidak bisa ditarik kembali**, **Batal**. Jangan pakai kata "agen", "AI", "LLM", "klaim", "tenggat", "pasti", "dijamin" di teks seller (nama endpoint/tool dalam mono boleh). Lama proses banding selalu **5–7 hari kerja**.

Istilah tambahan: **Sisa 1 jam 35 menit untuk menjawab** (header) dan **lewat ini, refund otomatis** (di bawah hitung mundur kritis); **Masuk / Masuk dengan Google / Coba dengan toko contoh / Keluar**; **Hubungkan tokomu / Hubungkan Shopee / Menunggu izin dari Shopee…**; **Yang bisa dilakukan ReturJaga / Yang tidak bisa**; **Pasang ReturJaga di HP / Pasang / Nanti**. Jangan pakai: Login, Logout, Sign in, Demo mode, PWA, Authorize, Connect, Integrasi, Scope, permission, "hampir habis" untuk hitung mundur kritis.

Istilah kondisi (v4):

| Pakai | Jangan pakai |
|---|---|
| Belum terkirim. Marketplace tidak menjawab. | Error 502, Request failed |
| Persetujuan kedaluwarsa / Siapkan ulang | Token expired, Refresh |
| Kasusnya berubah sejak saran ini dibuat / Muat ulang kasus | Conflict, Revision mismatch |
| Koneksi terputus | Network error, Offline |
| Server sedang bermasalah. Datamu tetap aman. | Internal server error |
| Sesi kamu berakhir / Masuk lagi | Session expired, Re-login |
| Halaman tidak ditemukan / Kasus R-99 tidak ditemukan | 404, Not found |
| Belum ada retur / Belum ada keputusan | No data, Empty |
| Keyakinan rendah | Low confidence |
| Pemeriksaan berhenti / Periksa ulang | Pipeline failed, Retry job |
| Riwayat keputusan / Kode isi | Audit log, Payload hash |
| Terkirim / Gagal / Kedaluwarsa / Dibatalkan | Sent, Failed, Expired, Cancelled |

Kata terlarang tambahan di teks seller: `error`, `failed`, `expired`, `token`, `payload`, `audit`, `404`, `offline`, `retry` (kecuali di baris kode mono kecil).

## Keputusan v5 (lanjutan nomor 1–10 di "Kondisi layar")

Tidak ada berkas catatan keputusan terpisah; daftar bernomor 1–10 di atas adalah satu-satunya, jadi nomor berikutnya mulai dari 11.

11. **Posisi Proses.** Bagian "Proses" ada di halaman kasus. **Desktop:** kolom kiri, tepat di bawah meja bukti, selalu tampil (tidak di balik klik, tidak di laci). Alasannya: bukti dan keputusan tetap di atas; tinggi kolom kiri (bukti + Proses) dan kanan (saran, pilihan, temuan) hampir sama; dan di bawah meja bukti sudah ada ringkasan langkah sejak v3, jadi pembaca tahu ke mana mencarinya. Dock persetujuan tidak menutupnya: halaman diberi ruang bawah setinggi dock, dan "Lihat detail" menggulir langkahnya ke tengah layar. **Mobile:** bagian terakhir halaman, bisa dilipat; kepalanya "Proses" + "3 dari 6 tahap selesai, sekarang di Keputusanmu"; terbuka bawaan, tahap aktif tetap terbuka.
12. **Tahap dan status.** Enam tahap berurutan: Ambil data retur, Periksa bukti, Hitung pilihan, Keputusanmu, Kirim ke marketplace, Tunggu hasil. Status tahap: Selesai (hijau), Berjalan (biru), Menunggu kamu (kuning), Gagal (merah), Dilewati, Kedaluwarsa, Dibatalkan, Kasus berubah, Belum dimulai (semuanya netral; Belum dimulai = lingkaran kosong). "Menunggu kamu" hanya dipakai tahap Keputusanmu: latar `tint.yellow` + garis kuning 1px, bobot visual terkuat di daftar. Sebelum disetujui, tahap Kirim ke marketplace berstatus Belum dimulai dengan langkah berkata "Menunggu persetujuanmu" (netral), supaya satu-satunya titik kuning tetap tahap Keputusanmu. Terbuka bawaan: Berjalan, Menunggu kamu, Gagal, Kedaluwarsa, Kasus berubah. Tahap lain tertutup dan tetap punya ringkasan satu baris ("3 langkah · selesai 14.02").
13. **Langkah dan detail teknis.** Satu baris per langkah: ikon jenis (mata = baca, kaca pembesar = analisis, kirim = tulis, orang = keputusan, jam = tunggu), kalimat seller, status, waktu. Detail teknis tertutup bawaan; isinya Gerbang (hanya keputusan), Tool (mono 14), Parameter (mono 14), Hasil, Kode kunci (mono 12, hanya aksi tulis, nilai penuh di tooltip). **Hanya di sini nama tool dan kode kunci boleh muncul.** Keyakinan rendah: kata kuning "Keyakinan rendah" di langkah (pakai varian Menunggu) dan tag kuning di ringkasan tahap.
14. **Putaran.** Tawaran balik pembeli memunculkan tahap Keputusanmu (G3), Kirim, dan Tunggu hasil lagi di bawah putaran pertama, dengan judul "Putaran 2 · pembeli minta Rp25.600". Riwayat putaran pertama tidak pernah ditimpa. Percobaan ulang (kirim ulang, siapkan ulang) menambah catatan; langkah yang gagal tetap terlihat.
15. **Panel persetujuan v5 (menggantikan v4).** Judul berupa pertanyaan. "Yang akan dikirim" = satu kalimat seller per aksi (Terima retur. Dana Rp… dikembalikan ke pembeli. / Tawarkan refund sebagian Rp… ke pembeli. / Ajukan banding: alasan. / Lampirkan bukti: berkas bukti (PDF) dan n potongan video packing. / Terima tawaran balik pembeli Rp….), tanpa nama method, return_sn, nama berkas, atau kode hash. Baris kunci cukup gembok + "Berlaku mm:ss" + tautan kecil "Lihat detail". Pesan kedaluwarsa, kasus berubah, gagal kirim, dan nominal tidak valid tidak berubah. Kata "menunggu kamu" tidak lagi dilarang (status tahap, keputusan 12).
16. **Riwayat.** Tiap entri satu kalimat seller (tanpa nama method), kolom Kode isi tetap, kolom baru "Proses" dengan tautan "Lihat proses" yang membuka tahap Kirim ke marketplace di halaman kasus.
17. **Halaman satu tugas** (Masuk, Unggah, Hubungkan, Telegram, sesi berakhir): satu kolom di tengah, lebar maksimal 600 (Masuk 440, karena isinya hanya tombol); judul dan deskripsi di tengah; label, input, dan teks bantuan di dalam form rata kiri; isi zona unggah di tengah; mobile selebar layar dengan padding 16. Panel kiri Masuk (contoh bukti) dihapus: hiasan itu membuat halaman satu tugas punya dua kolom.
18. **Blok kondisi** (gagal muat, kosong, koneksi putus, belum tersedia, tidak ditemukan): di tengah area main secara mendatar **dan** tegak, teks dan tombol di tengah. Judul halaman (kalau ada) tetap di kiri atas. Kondisi baru **Belum tersedia** (server menjawab 501): ikon info netral, "Bagian ini belum tersedia.", baris kode `Kode: not_implemented (501)`, tanpa "Coba lagi" dan tanpa kalimat "Server sedang bermasalah", satu tombol biru "Ke antrean retur".
19. **Halaman data** (Antrean, Riwayat, Kasus): lebar penuh, rata kiri, tidak di-center.
20. **Logo Google.** Tombol Masuk dengan Google memakai logo "G" resmi dari berkas Google (SVG lokal, inline, tidak diubah; di atas latar putih), sebagai pengecualian tunggal aturan "Dilarang" soal logo pihak ketiga. Garis tombol `neutral.600` (token terdekat ke #747775 di pedoman Google), teks `neutral.900`. Tidak bisa ikut pedoman sepenuhnya: huruf tombol tetap Plus Jakarta Sans (token font), bukan Google Sans.

## Aset

- Ikon: satu set saja, garis 1.5–2px (mis. Lucide). Jangan campur set.
- Ilustrasi: tidak ada di UI aplikasi. Gaya pixel/voxel hanya untuk poster.
