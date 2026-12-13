import { stateBlock, brand, mascot } from '../ui.js';
import { PRODUCT_NAME } from '../brand.js';

export async function render(ctx, app) {
  const loggedIn = !!ctx.store.session;
  const block = stateBlock({
    icon: 'search', title: 'Halaman tidak ditemukan',
    text: `Alamat ini tidak ada di ${PRODUCT_NAME}. Mungkin tautannya salah ketik atau halamannya sudah dipindah.`,
    actions: loggedIn ? '<a class="btn pri" href="#/antrean">Ke antrean retur</a><a class="btn" href="#/riwayat">Riwayat keputusan</a>' : '<a class="btn pri" href="#/masuk">Ke halaman masuk</a>',
    code: `#${ctx.path}`
  });
  const stack = `<div class="mascot-stack"><div class="mascot-box">${mascot('right', 176)}</div>${block}</div>`;
  app.innerHTML = loggedIn ? stack : `<div class="cx"><div class="top">${brand('#/masuk')}</div>${stack}</div>`;
}
