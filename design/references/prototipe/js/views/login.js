import { $, esc, I, brand, errorText } from '../ui.js';
import { mediaUrl } from '../media.js';
import { setSession } from '../store.js';

const ERRORS = {
  access_denied: { title: 'Masuk dibatalkan', text: 'Halaman Google ditutup sebelum selesai. Coba lagi, atau pakai toko contoh.' },
  account_not_allowed: { title: 'Akun ini belum bisa dipakai', text: 'Akun Google tersebut belum diizinkan masuk ke Clockwork. Coba akun lain.' },
  server_error: { title: 'Masuk gagal', text: 'Ada gangguan di server Clockwork. Coba lagi beberapa saat lagi.' }
};

export async function render(ctx, app) {
  const q = ctx.query;
  const err = q.error ? (ERRORS[q.error] || { title: 'Masuk gagal', text: 'Coba lagi beberapa saat lagi.' }) : null;
  const info = q.sesi === 'habis' ? 'Sesi kamu berakhir. Masuk lagi untuk melanjutkan.' : '';

  app.innerHTML = `<div class="auth-g">
  <section class="auth-l" aria-hidden="true">
    ${brand('#/masuk')}
    <div><h2>Pembeli bilang tutupnya tidak ada.<span>Video packing-mu bilang lain.</span></h2>
      <div class="demo"><div class="pr">
        <div><div class="im"><img src="${mediaUrl('bottle')}" alt=""></div><div class="cap">Foto dari pembeli</div></div>
        <span class="vs-pill">Tidak cocok</span>
        <div><div class="im ref"><img src="${mediaUrl('boxcap')}" alt=""></div><div class="cap">Video packing, detik 0:14</div></div></div>
        <div class="sug"><div><small class="muted">Saran Clockwork</small><b>Ajukan banding</b></div><span class="btn go sm">Ajukan banding</span></div></div></div>
    <p class="foot">Clockwork menyiapkan jawaban retur dan buktinya. Tidak ada yang dikirim ke marketplace sebelum kamu menekan tombolnya.</p>
  </section>
  <section class="auth-r"><div class="lg">
    <div class="lg-brand">${brand('#/masuk')}</div>
    <h1>Masuk</h1><p>Pakai akun Google yang kamu gunakan untuk mengurus toko.</p>
    <div id="loginMsg">${err ? banner('err', err.title, err.text) : info ? banner('info', 'Sesi berakhir', info) : ''}</div>
    <button class="btn gbtn" id="gIn" type="button"><span class="gi" title="Logo resmi Google dipasang di sini" aria-hidden="true"></span><span class="lbl">Masuk dengan Google</span></button>
    <div class="or">atau</div>
    <button class="btn" id="demoIn" type="button"><span class="lbl">Coba dengan toko contoh</span></button>
    <p class="hint">Tanpa akun. Berisi retur contoh yang bisa langsung kamu putuskan.</p>
    <p class="legal">Dengan masuk, kamu menyetujui <a href="#/masuk">Ketentuan layanan</a> dan <a href="#/masuk">Kebijakan privasi</a> Clockwork. Dari akun Google-mu, kami hanya membaca nama, email, dan foto profil.</p>
  </div></section></div>`;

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
      const t = errorText(e);
      $('#loginMsg').innerHTML = banner('err', 'Toko contoh belum bisa dibuka', t.text);
      idle(demo, 'Coba dengan toko contoh');
      gIn.disabled = false;
      demo.focus();
    }
  });
}

function banner(tone, title, text) {
  return `<div class="callout ${tone === 'err' ? 'red' : 'blue'}" role="${tone === 'err' ? 'alert' : 'status'}">${I(tone === 'err' ? 'circleAlert' : 'info')}<div><b>${esc(title)}.</b> ${esc(text)}</div></div>`;
}
