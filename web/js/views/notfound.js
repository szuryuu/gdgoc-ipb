import { brand, brandTape } from '../ui.js';

function band() {
  return `<div class="band" aria-hidden="true">${brandTape('band__tape', 5)}</div>`;
}

function requestedAddress(ctx) {
  if (location.hash) return location.hash.slice(1) || ctx.path || '/';
  return `${location.pathname || '/'}${location.search || ''}`;
}

export async function render(ctx, app) {
  const loggedIn = !!ctx.store.session;
  app.innerHTML = `${loggedIn ? '' : `<header class="not-found-topbar"><div class="not-found-topbar__in">${brand('#/masuk')}</div></header>`}
    <div class="not-found-page">
      ${band()}
      <div class="not-found-content">
        <section class="not-found-slip" aria-labelledby="not-found-title">
          <div class="not-found-slip__tape" aria-hidden="true"></div>
          <dl class="not-found-slip__rows">
            <dt>Tujuan</dt><dd data-not-found-destination></dd>
            <dt>Status</dt><dd>404</dd>
          </dl>
          <div class="not-found-barcode" aria-hidden="true"></div>
          <div class="not-found-stamp" aria-hidden="true">Alamat tidak<br>ditemukan</div>

          <h1 id="not-found-title">Halaman ini tidak ada.</h1>
          <p>Alamatnya mungkin salah ketik, atau halamannya sudah dipindah. Kasus dan riwayatmu tetap aman.</p>
          <div class="not-found-actions">
            ${loggedIn
              ? '<a class="btn pri" href="#/antrean">Kembali ke antrean</a><a class="btn" href="#/riwayat">Buka riwayat</a>'
              : '<a class="btn pri" href="#/masuk">Masuk</a>'}
          </div>
        </section>
      </div>
    </div>`;

  app.querySelector('[data-not-found-destination]').textContent = requestedAddress(ctx);
}
