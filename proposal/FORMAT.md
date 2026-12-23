# Format Proposal Teknis

Sumber: *Guidebook Software Development — Tech League GDGoC IPB 2026/27*, **hal. 16** (bagian `proposal_teknis.txt`). Nomor halaman di bawah mengacu pada nomor halaman yang tercetak di guidebook.

## Urutan dan isi

| Bagian | Ketentuan | Halaman guidebook |
| --- | --- | --- |
| A. Sampul | Wajib menggunakan template cover. | 16 |
| B. Latar Belakang Masalah | Masalah nyata pada sektor ekonomi digital, pengguna terdampak, bukti pendukung (data/fakta lapangan), serta batasan ruang lingkup. | 16 |
| C. Solusi yang Ditawarkan | Bentuk produk, 3–5 fitur utama, keunggulan terhadap solusi eksisting, serta pembagian peran agen AI dan kendali manusia. | 16 |
| D. Rancangan Teknis | Diagram arsitektur; alur pengguna dan agen; spesifikasi integrasi AI (model/framework dan alat/API); tech stack beserta versi serta dependency utama. | 16 |
| E. Rencana Pengerjaan | Pembagian peran teknis dan jadwal/tahapan pengembangan selama lomba. | 16 |
| F. Dampak dan Keberlanjutan | Tolok ukur/manfaat terukur, potensi implementasi nyata, dan rencana pengembangan setelah lomba. | 16 |
| G. Kesimpulan dan Saran | Ringkasan solusi, batasan teknis, serta saran penyempurnaan dan pengembangan lanjutan. | 16 |
| H. Daftar Pustaka | Maksimal 1 halaman; gaya IEEE. | 16 |
| I. Lampiran | Maksimal 5 halaman; wajib 3–6 tangkapan layar utama aplikasi berjalan, masing-masing berketerangan ringkas satu baris. Boleh memuat diagram teknis pendukung dan kode pendek; tidak boleh memuat narasi/analisis yang seharusnya berada di isi. | 16 |

## Tata letak

| Butir | Ketentuan | Halaman guidebook |
| --- | --- | --- |
| Kertas | A4, portrait. | 16 |
| Margin | kiri 4 cm; atas 3 cm; kanan 3 cm; bawah 3 cm. | 16 |
| Font | Times New Roman, 14 pt untuk judul dan 12 pt untuk isi. | 16 |
| Spasi dan perataan | 1,5; rata kiri-kanan (*justified*). | 16 |
| Blok kode | Maksimal 10 baris per blok; Courier New 10 pt; hanya di Lampiran. | 16 |
| Halaman isi | Maksimal 10 halaman untuk bagian B–G; tidak termasuk sampul, daftar pustaka, dan lampiran. | 16 |
| Daftar pustaka | Maksimal 1 halaman. | 16 |
| Lampiran | Maksimal 5 halaman. | 16 |
| Berkas | PDF, maksimal 10 MB. | 16 |
| Nama berkas | `SoftDev_Nama Tim_Nama Ketua Tim_Proposal.pdf` (guidebook menuliskan basename tanpa ekstensi). | 16 |

## Keputusan implementasi LaTeX

- Build akan memakai XeLaTeX dalam container `texlive/texlive`.
- Times New Roman dan Courier New tidak tersedia pada image `texlive/texlive:latest` yang dipakai. Build terverifikasi memakai TeX Gyre Termes untuk teks dan TeX Gyre Cursor untuk blok kode sebagai pengganti metriknya.
- Sampul tidak akan dibuat ulang: halaman sampul dari DOCX sumber dikonversi ke PDF melalui LibreOffice headless dalam Docker lalu digabungkan di depan isi.
- Guidebook tidak mengatur normalisasi spasi di dalam nama berkas. Sesuai nama DOCX sumber yang diberikan, implementasi mempertahankan spasi di dalam nilai nama dan memakai garis bawah hanya sebagai pemisah bidang.
