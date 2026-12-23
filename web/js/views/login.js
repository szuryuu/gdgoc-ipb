import { $, esc, I } from '../ui.js';
import { GOOGLE_G } from '../google-g.js';
import { setSession } from '../store.js';
import { PRODUCT_NAME } from '../brand.js';

const ERRORS = {
  access_denied: { title: 'Masuk dibatalkan', text: 'Halaman Google ditutup sebelum selesai. Coba lagi, atau pakai toko contoh.' },
  account_not_allowed: { title: 'Akun ini belum bisa dipakai', text: `Akun Google ini belum diizinkan masuk ke ${PRODUCT_NAME}. Coba akun lain.` },
  server_error: { title: 'Masuk gagal', text: `Ada gangguan di ${PRODUCT_NAME}. Datamu tetap aman. Coba lagi nanti.` }
};

const TAGLINE = 'cek dulu, baru jawab retur';

// Ikon jam (wordmark), sama persis dengan web/icon.svg.
const CLOCK = `<svg viewBox="0 0 32 32" aria-hidden="true">
  <rect width="32" height="32" rx="8" fill="#1C1B18"/>
  <circle cx="16" cy="16" r="9" fill="none" stroke="#FFFFFF" stroke-width="2.2"/>
  <path d="M16 10v6l4 2.5" fill="none" stroke="#FBBC04" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
</svg>`;

// Isi lakban: N pasang, digandakan sekali supaya translateX(-50%) = satu putaran mulus.
const tapeRun = () => {
  const pair = `<span class="brand">${PRODUCT_NAME}</span><span class="line">${TAGLINE}</span>`;
  return pair.repeat(6) + pair.repeat(6);
};

export async function render(ctx, app) {
  const q = ctx.query;
  const err = q.error ? (ERRORS[q.error] || { title: 'Masuk gagal', text: 'Ada yang tidak beres. Coba lagi dalam beberapa saat.' }) : null;
  const info = q.sesi === 'habis' ? 'Masuk lagi untuk melanjutkan.' : '';

  // Google OAuth belum ada: kemampuan dari /api/capabilities. Gagal dimuat = anggap belum ada.
  const gOff = (ctx.store.caps || {}).google_login !== true;

  app.innerHTML = `<div class="login" id="login">
    <section class="kraft">
      <div class="kraft__grain" aria-hidden="true"></div>
      <div class="tape tape--dark" aria-hidden="true"><div class="tape__run">${tapeRun()}</div></div>
      <div class="tape tape--light" aria-hidden="true"><div class="tape__run">${tapeRun()}</div></div>
      <div class="wordmark">${CLOCK}<span>${PRODUCT_NAME}</span></div>
      <button type="button" class="pause" id="pause" aria-label="Jeda animasi">
        <svg class="icon-pause" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/></svg>
        <svg class="icon-play" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M7 4.5v15a1 1 0 0 0 1.5.86l12-7.5a1 1 0 0 0 0-1.72l-12-7.5A1 1 0 0 0 7 4.5z"/></svg>
      </button>
    </section>

    <section class="auth">
      <div aria-hidden="true"></div>

      <div class="auth__body">
        <h1>Cek dulu, baru jawab retur.</h1>
        <p class="lead">Masuk untuk melihat retur yang perlu kamu putuskan.</p>
        <div id="loginMsg">${err ? banner('err', err.title, err.text) : info ? banner('info', 'Sesi berakhir', info) : ''}</div>
        <button type="button" class="btn btn--google" id="gIn" ${gOff ? 'disabled aria-disabled="true"' : ''}>
          ${GOOGLE_G}<span class="lbl">Masuk dengan Google</span>${gOff ? '<span class="soon">Segera</span>' : ''}
        </button>
        <button type="button" class="btn btn--demo" id="demoIn"><span class="lbl">Coba dengan toko contoh</span></button>
        <p class="hint">Toko contoh tidak butuh akun. Isinya retur contoh yang bisa langsung kamu putuskan.</p>
      </div>

      <p class="legal">Dengan masuk, kamu menyetujui <a href="#">Ketentuan layanan</a> dan <a href="#">Kebijakan privasi</a>.</p>
      <a class="pricing-login-link" href="#/harga">Lihat harga</a>
    </section>
  </div>`;

  const gIn = $('#gIn'), demo = $('#demoIn');
  const busy = (b, label) => { b.setAttribute('aria-busy', 'true'); b.disabled = true; b.querySelector('.lbl').textContent = label; };
  const idle = (b, label) => { b.removeAttribute('aria-busy'); b.disabled = false; b.querySelector('.lbl').textContent = label; };

  if (!gOff) gIn.addEventListener('click', () => {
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
      gIn.disabled = gOff;
      demo.focus();
    }
  });

  // Lakban: tombol jeda + berhenti saat tab tidak terlihat (lanjut lagi kecuali pengguna menjeda).
  const root = $('#login');
  const pause = $('#pause');
  let userPaused = false;
  const sync = () => {
    root.classList.toggle('is-paused', userPaused);
    pause.setAttribute('aria-label', userPaused ? 'Putar animasi' : 'Jeda animasi');
  };
  const onPause = () => { userPaused = !userPaused; sync(); };
  const onVisibility = () => root.classList.toggle('is-hidden', document.hidden);
  pause.addEventListener('click', onPause);
  document.addEventListener('visibilitychange', onVisibility);
  sync();

  ctx.onCleanup(() => {
    pause.removeEventListener('click', onPause);
    document.removeEventListener('visibilitychange', onVisibility);
  });
}

function banner(tone, title, text) {
  return `<div class="callout ${tone === 'err' ? 'red' : 'blue'}" role="${tone === 'err' ? 'alert' : 'status'}">${I(tone === 'err' ? 'circleAlert' : 'info')}<div><b>${esc(title)}.</b> ${esc(text)}</div></div>`;
}
