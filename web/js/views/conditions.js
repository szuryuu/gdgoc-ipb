// Daftar semua kondisi antarmuka, hanya di mode data contoh. Untuk penguji.
import { $, $$, esc, toast, modal } from '../ui.js';
import { setSession, setCases } from '../store.js';
import { startOnboarding } from '../onboarding.js';

const PAGES = [
  ['Antrean', [
    ['#/antrean', 'Antrean normal'],
    ['#/antrean', 'Antrean kosong', ['kosong']],
    ['#/antrean', 'Antrean kosong lalu retur baru masuk', ['kosong', 'retur-baru']],
    ['#/antrean', 'Retur baru masuk saat antrean terbuka', ['retur-baru']],
    ['#/antrean', 'Semua sudah dijawab', ['beres']],
    ['#/antrean', 'Belum ada yang perlu diputuskan, sebagian masih dicek', ['dicek']],
    ['#/antrean', 'Tidak ada yang mendesak', ['tenang']],
    ['#/antrean', 'Gagal memuat', ['gagal-muat']],
    ['#/antrean', 'Belum tersedia di server, 501', ['belum-tersedia']],
    ['#/antrean', 'Memuat (lambat)', ['lambat']]
  ]],
  ['Kasus', [
    ['#/kasus/R-01', 'Perlu keputusan, saran banding (R-01)'],
    ['#/kasus/R-03', 'Perlu keputusan, saran terima, tenggat kritis (R-03)'],
    ['#/kasus/R-04', 'Saran refund sebagian, nominal bisa diubah (R-04)'],
    ['#/kasus/R-06', 'Saran belum jelas, keyakinan rendah (R-06)'],
    ['#/kasus/R-07', 'Tidak ada video packing (R-07)'],
    ['#/kasus/R-02', 'Belum dicek, lakban abu-abu (R-02)', ['cek-belum']],
    ['#/kasus/R-02', 'Sedang dicek, langkah berjalan langsung (R-02)'],
    ['#/kasus/R-02', 'Pemeriksaan tertunda, dicoba lagi otomatis (R-02)', ['cek-tertunda']],
    ['#/kasus/R-02', 'Pemeriksaan gagal di tengah jalan (R-02)', ['cek-gagal']],
    ['#/kasus/R-05', 'Banding diproses, dengan simulasi hasil (R-05)'],
    ['#/kasus/R-08', 'Selesai, retur diterima (R-08)'],
    ['#/kasus/R-99', 'Kasus tidak ditemukan'],
    ['#/kasus/R-01', 'Gagal memuat kasus', ['gagal-muat']],
    ['#/kasus/R-01', 'Belum tersedia di server, 501 (R-01)', ['belum-tersedia']]
  ]],
  ['Panel persetujuan', [
    ['#/kasus/R-01', 'Persetujuan ditolak marketplace, lalu coba lagi', ['kirim-gagal']],
    ['#/kasus/R-01', 'Persetujuan kedaluwarsa', ['kedaluwarsa']],
    ['#/kasus/R-01', 'Kasus berubah sebelum dikirim', ['berubah']],
    ['#/kasus/R-04', 'Nominal tidak valid: kosongkan atau isi melebihi harga'],
    ['#/kasus/R-04', 'Tawaran terkirim, lalu pembeli minta nominal lain (G3)'],
    ['#/kasus/R-04', 'Putaran kedua langsung: tawaran terkirim, pembeli sudah minta nominal lain (G3)', [], 'r04-g3']
  ]],
  ['Unggah dan riwayat', [
    ['#/unggah', 'Unggah video packing'],
    ['#/unggah', 'Unggahan terputus', ['unggah-gagal']],
    ['#/unggah', 'Batas unggah harian tercapai', ['demo-upload-limit']],
    ['#/uji-kasus', 'Kasus uji: batas unggah harian tercapai', ['demo-upload-limit']],
    ['#/unggah?order=261210GL8Q1N4S', 'Unggah untuk pesanan tanpa video (dari R-07)'],
    ['#/riwayat', 'Riwayat keputusan'],
    ['#/riwayat', 'Riwayat kosong', ['riwayat-kosong']],
    ['#/riwayat?hasil=failed', 'Riwayat, saring yang gagal'],
    ['#/riwayat', 'Riwayat belum tersedia di server, 501', ['belum-tersedia']]
  ]],
  ['Masuk dan pengaturan', [
    ['#/masuk', 'Halaman masuk'],
    ['#/masuk?error=access_denied', 'Masuk dibatalkan di Google'],
    ['#/masuk?error=account_not_allowed', 'Akun Google tidak diizinkan'],
    ['#/masuk?error=server_error', 'Masuk gagal karena server'],
    ['#/masuk', 'Toko contoh gagal dibuka', ['login-gagal']],
    ['#/masuk', 'Toko contoh ditolak: batas per jam tercapai', ['login-dibatasi']],
    ['#/masuk?sesi=habis', 'Setelah sesi berakhir'],
    ['#/hubungkan', 'Toko belum terhubung', ['belum-terhubung']],
    ['#/hubungkan?status=denied', 'Izin toko ditolak', ['belum-terhubung']],
    ['#/hubungkan?status=expired', 'Halaman izin kedaluwarsa', ['belum-terhubung']],
    ['#/hubungkan?status=ok', 'Toko baru terhubung'],
    ['#/hubungkan', 'Pengaturan toko (sudah terhubung)'],
    ['#/telegram?awal=1', 'Hubungkan Telegram', [], 'tg-reset'],
    ['#/telegram', 'Kode Telegram kedaluwarsa', ['telegram-kedaluwarsa'], 'tg-reset'],
    ['#/telegram', 'Telegram sudah terhubung', [], 'tg-on']
  ]],
  ['Lainnya', [
    ['#/antrean', 'Onboarding (panduan sorotan)', [], 'onboarding'],
    ['#/halaman-yang-tidak-ada', 'Halaman tidak ditemukan (404)'],
    ['#/antrean', 'Koneksi putus', ['offline']],
    ['#/antrean', 'Sesi habis di tengah jalan', ['sesi-habis']]
  ]]
];

export async function render(ctx, app) {
  const dev = ctx.api.dev;
  const draw = () => {
    app.innerHTML = `<div class="qmax cond">
      <div class="qhead"><h1>Daftar kondisi antarmuka</h1>
      <p>Hanya ada di mode data contoh. Setiap tautan mengembalikan data contoh ke awal, menyalakan kondisi uji yang dibutuhkan, lalu membuka halamannya. Beberapa kondisi baru terlihat setelah kamu menekan tombol di halaman itu, misalnya tombol hijau di panel persetujuan. Kondisi yang bertanda "sekali" mati sendiri setelah terpicu.</p></div>
      <div class="cond-grid">
        <section><h2 class="grp">Halaman dan kondisi</h2>${PAGES.map(([g, items]) => `<h3 class="sec">${esc(g)}</h3><ul class="cond-list">${items.map((it, i) =>
          `<li><a href="${esc(it[0])}" data-flags="${esc((it[2] || []).join(','))}" data-extra="${esc(it[3] || '')}">${esc(it[1])}</a><span class="mono s">${esc(it[0])}</span></li>`).join('')}</ul>`).join('')}</section>
        <section><h2 class="grp">Kondisi uji yang aktif</h2>
          <ul class="flags">${Object.entries(dev.FLAGS).map(([k, label]) => `<li><label><input type="checkbox" data-flag="${esc(k)}" ${dev.flags.has(k) ? 'checked' : ''}> <span>${esc(label)}</span> <span class="mono s">${esc(k)}</span></label></li>`).join('')}</ul>
          <div class="acts"><button class="btn" id="clearFlags">Matikan semua kondisi</button><button class="btn no" id="resetAll">Reset data contoh</button></div>
        </section></div></div>`;

    $$('[data-flag]').forEach(cb => cb.addEventListener('change', () => dev.set(cb.dataset.flag, cb.checked)));
    $$('.cond-list a').forEach(a => a.addEventListener('click', async e => {
      e.preventDefault();
      if (a.dataset.extra === 'onboarding') {
        dev.reset();
        setCases(null);
        startOnboarding({ reset: true });
        return;
      }
      const net = document.getElementById('net'); if (net) net.hidden = true;
      dev.reset();
      const flags = a.dataset.flags ? a.dataset.flags.split(',') : [];
      flags.forEach(f => dev.set(f, true));
      if (a.dataset.extra === 'r04-g3') dev.offerThenCounter('R-04');
      if (a.dataset.extra === 'tg-reset') dev.telegramReset();
      if (a.dataset.extra === 'tg-on') dev.telegramConnect();
      try { setSession(await ctx.api.session()); } catch (err) { if (err.code === 'unauthenticated' && !flags.includes('sesi-habis')) setSession(null); }
      setCases(null);
      location.hash = a.getAttribute('href');
    }));
    $('#clearFlags').addEventListener('click', () => { [...dev.flags].forEach(f => dev.set(f, false)); draw(); toast('Semua kondisi uji dimatikan.', 'info'); });
    $('#resetAll').addEventListener('click', async () => {
      const ok = await modal({ title: 'Reset data contoh?', body: '<p>Semua keputusan yang sudah kamu coba akan hilang dan kasus kembali ke keadaan awal.</p>', actions: [{ label: 'Batal', value: false }, { label: 'Reset', kind: 'pri', value: true }] });
      if (!ok) return;
      dev.reset();
      try { setSession(await ctx.api.session()); } catch (err) { /* abaikan */ }
      setCases(null);
      draw();
      toast('Data contoh kembali ke keadaan awal.');
    });
  };
  draw();
}
