import { stateBlock, brand } from '../ui.js';
import { PRODUCT_NAME } from '../brand.js';

export async function render(ctx, app) {
  const loggedIn = !!ctx.store.session;
  const block = stateBlock({
    icon: 'search', title: 'Halaman tidak ditemukan',
    text: `Alamat ini tidak ada di ${PRODUCT_NAME}. Mungkin tautannya salah ketik atau halamannya sudah dipindah.`,
    actions: loggedIn ? '<a class="btn pri" href="#/antrean">Ke antrean retur</a><a class="btn" href="#/riwayat">Riwayat keputusan</a>' : '<a class="btn pri" href="#/masuk">Ke halaman masuk</a>',
    code: `#${ctx.path}`
  });
  app.innerHTML = loggedIn ? block : `<div class="cx"><div class="top">${brand('#/masuk')}</div>${block}</div>`;
}
