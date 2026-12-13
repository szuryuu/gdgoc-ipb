import { $, esc, I, brand, mascot } from '../ui.js';
import { GOOGLE_G } from '../google-g.js';
import { setSession } from '../store.js';
import { PRODUCT_NAME } from '../brand.js';

const ERRORS = {
  access_denied: { title: 'Masuk dibatalkan', text: 'Halaman Google ditutup sebelum selesai. Coba lagi, atau pakai toko contoh.' },
  account_not_allowed: { title: 'Akun ini belum bisa dipakai', text: `Akun Google ini belum diizinkan masuk ke ${PRODUCT_NAME}. Coba akun lain.` },
  server_error: { title: 'Masuk gagal', text: `Ada gangguan di ${PRODUCT_NAME}. Datamu tetap aman. Coba lagi nanti.` }
};

export async function render(ctx, app) {
  const q = ctx.query;
  const err = q.error ? (ERRORS[q.error] || { title: 'Masuk gagal', text: 'Ada yang tidak beres. Coba lagi dalam beberapa saat.' }) : null;
  const info = q.sesi === 'habis' ? 'Masuk lagi untuk melanjutkan.' : '';

  app.innerHTML = `<div class="auth-1"><div class="auth-row">
    <div class="lg-mascot">${mascot('right', 160, true)}</div>
    <div class="lg">
    <div class="lg-brand">${brand('#/masuk')}</div>
    <h1>Masuk</h1><p>Pakai akun Google yang kamu gunakan untuk mengurus toko.</p>
    <div id="loginMsg">${err ? banner('err', err.title, err.text) : info ? banner('info', 'Sesi berakhir', info) : ''}</div>
    <button class="btn gbtn" id="gIn" type="button">${GOOGLE_G}<span class="lbl">Masuk dengan Google</span></button>
    <div class="or">atau</div>
    <button class="btn" id="demoIn" type="button"><span class="lbl">Coba dengan toko contoh</span></button>
    <p class="hint">Tanpa akun. Berisi retur contoh yang bisa langsung kamu putuskan.</p>
    <p class="legal">Dengan masuk, kamu menyetujui <a href="#/masuk">Ketentuan layanan</a> dan <a href="#/masuk">Kebijakan privasi</a> ${PRODUCT_NAME}. Dari akun Google-mu, kami hanya membaca nama, email, dan foto profil.</p>
  </div></div></div>`;

  const gIn = $('#gIn'), demo = $('#demoIn');
  const busy = (b, label) => { b.setAttribute('aria-busy', 'true'); b.disabled = true; b.querySelector('.lbl').textContent = label; };
  const idle = (b, label) => { b.removeAttribute('aria-busy'); b.disabled = false; b.querySelector('.lbl').textContent = label; };

  gIn.addEventListener('click', () => {
    busy(gIn, 'Membuka Google…');
    demo.disabled = true;
    const url = ctx.api.googleLoginUrl();
    setTimeout(async () => {
      if (url.startsWith('#')) {
        // mode data contoh: tidak ada Google sungguhan
        try { setSession(await ctx.api.session()); } catch (e) { /* tetap lanjut ke tujuan */ }
        location.hash = url;
      } else {
        location.assign(url);
      }
    }, ctx.api.mode === 'fixture' ? 700 : 0);
  });

  demo.addEventListener('click', async () => {
    busy(demo, 'Membuka toko contoh…');
    gIn.disabled = true;
    try {
      setSession(await ctx.api.demoLogin());
      ctx.go('/antrean');
    } catch (e) {
      // Teks lokal supaya halaman ini bebas istilah teknis (errorText bersama dipakai halaman lain).
      const t = e && e.code === 'network'
        ? 'Koneksi terputus. Periksa internetmu, lalu coba lagi.'
        : `Ada gangguan di ${PRODUCT_NAME}. Datamu tetap aman. Coba lagi nanti.`;
      $('#loginMsg').innerHTML = banner('err', 'Toko contoh belum bisa dibuka', t);
      idle(demo, 'Coba dengan toko contoh');
      gIn.disabled = false;
      demo.focus();
    }
  });
}

function banner(tone, title, text) {
  return `<div class="callout ${tone === 'err' ? 'red' : 'blue'}" role="${tone === 'err' ? 'alert' : 'status'}">${I(tone === 'err' ? 'circleAlert' : 'info')}<div><b>${esc(title)}.</b> ${esc(text)}</div></div>`;
}
