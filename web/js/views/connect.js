import { $, esc, I, brand, modal, toast, errorText } from '../ui.js';
import { setSession, setCases, needsDecision, mostUrgent } from '../store.js';
import { PRODUCT_NAME } from '../brand.js';

const CAN = ['Melihat daftar dan detail retur', 'Mengirim jawaban retur, hanya setelah kamu menekan setuju', 'Mengunggah bukti saat kamu mengajukan banding'];
const CANNOT = ['Mengubah harga, stok, atau produk', 'Menarik atau memindahkan saldo', 'Membalas chat pembeli'];

const STATUS_MSG = {
  denied: { title: 'Izin belum diberikan', text: `Kamu menolak izin di halaman Shopee, jadi ${PRODUCT_NAME} belum bisa membaca retur tokomu. Kamu bisa mencoba lagi kapan saja.` },
  expired: { title: 'Halaman izin kedaluwarsa', text: 'Halaman izin di Shopee terlalu lama dibiarkan terbuka. Coba hubungkan lagi.' }
};

export async function render(ctx, app) {
  const s = ctx.store.session;
  const status = ctx.query.status;
  const connected = s.shop.connected;
  const onboarding = !connected || status === 'ok';

  const perm = `<div class="perm"><div class="ok"><h4>Yang bisa dilakukan ${PRODUCT_NAME}</h4><ul>${CAN.map(t => `<li>${I('check')}<span>${esc(t)}</span></li>`).join('')}</ul></div>
    <div class="nope"><h4>Yang tidak bisa</h4><ul>${CANNOT.map(t => `<li>${I('x')}<span>${esc(t)}</span></li>`).join('')}</ul></div></div>`;

  const msg = STATUS_MSG[status];
  app.innerHTML = `<div class="cx">
    <div class="top">${brand(connected ? '#/antrean' : '#/hubungkan')}<span class="step">${onboarding ? 'Langkah 2 dari 3' : 'Pengaturan toko'}</span></div>
    <h1>${connected && status !== 'ok' ? 'Toko terhubung' : 'Hubungkan tokomu'}</h1>
    <p>${PRODUCT_NAME} membaca retur yang masuk ke tokomu dan menyiapkan jawabannya. Jawaban baru dikirim ke marketplace setelah kamu menyetujuinya.</p>
    <div id="cMsg">${msg ? `<div class="callout red" role="alert">${I('circleAlert')}<div><b>${esc(msg.title)}.</b> ${esc(msg.text)}</div></div>` : ''}</div>
    <div class="mk"><div class="hd"><span class="lo" aria-hidden="true">Logo</span>
      <div><b>Shopee</b><small id="mkSt">${connected ? `${esc(s.shop.name)} terhubung` : 'Belum terhubung'}</small><small class="sim">Simulasi: data rekaan mengikuti alur Shopee</small></div>
      <span id="mkAct">${connected && status !== 'ok' ? '<a class="btn" href="#/antrean">Kembali ke antrean</a>' : connected ? '' : '<button class="btn pri" id="mkGo">Hubungkan</button>'}</span></div>
      <div id="mkBody">${perm}</div>
      <div class="ft">${connected && status !== 'ok'
        ? 'Kamu bisa memutus koneksi kapan saja. Retur yang sedang diproses tetap tercatat di marketplace. <button type="button" class="linkbtn danger" id="mkOff">Putus koneksi</button>'
        : 'Simulasi: tokomu langsung terhubung tanpa membuka halaman Shopee.'}</div></div></div>`;

  if (status === 'ok') await success();

  const go = $('#mkGo');
  if (go) go.addEventListener('click', async () => {
    go.setAttribute('aria-busy', 'true'); go.disabled = true;
    go.innerHTML = '<span class="spin" aria-hidden="true"></span><span class="lbl">Menghubungkan…</span>';
    $('#cMsg').innerHTML = '';
    try {
      const r = await ctx.api.connectShop();
      if (r.authorize_url.startsWith('#')) {
        try { setSession(await ctx.api.session()); } catch (e) { /* abaikan */ }
        location.hash = r.authorize_url;
      } else location.assign(r.authorize_url);
    } catch (e) {
      if (ctx.handleError(e)) return;
      const t = errorText(e);
      $('#cMsg').innerHTML = `<div class="callout red" role="alert">${I('circleAlert')}<div><b>${esc(t.title.replace(/\.$/, ''))}.</b> ${esc(t.text)}</div></div>`;
      go.removeAttribute('aria-busy'); go.disabled = false; go.textContent = 'Hubungkan';
    }
  });

  const off = $('#mkOff');
  if (off) off.addEventListener('click', async () => {
    const ok = await modal({
      title: `Putus koneksi ${s.shop.name}?`, tone: 'danger',
      body: `<p>${PRODUCT_NAME} berhenti membaca retur baru dan tidak bisa mengirim jawaban apa pun. Retur yang sedang diproses tetap berjalan di marketplace, tapi tenggatnya tidak lagi dipantau.</p>`,
      actions: [{ label: 'Batal', value: false }, { label: 'Putus koneksi', kind: 'danger', value: true }]
    });
    if (!ok) return;
    try {
      await ctx.api.disconnectShop();
      setSession(await ctx.api.session());
      setCases(null);
      toast('Koneksi toko diputus.', 'info');
      ctx.go('/hubungkan');
    } catch (e) { if (!ctx.handleError(e)) toast(errorText(e).text, 'err'); }
  });

  async function success() {
    let line = '';
    try {
      const cases = await ctx.api.listCases();
      setCases(cases);
      const n = needsDecision(cases).length;
      const urg = mostUrgent(cases);
      line = `${n} di antaranya menunggu keputusanmu${urg ? ', 1 tinggal kurang dari 2 jam' : ''}.`;
      $('#mkBody').innerHTML = `<div class="okbox"><span class="c">${I('check')}</span><div><b>${cases.length} retur ditemukan</b><small>${esc(line)}</small></div></div>`;
    } catch (e) {
      $('#mkBody').innerHTML = `<div class="okbox"><span class="c">${I('check')}</span><div><b>Toko terhubung</b><small>Retur akan muncul di antrean dalam beberapa menit.</small></div></div>`;
    }
    $('#mkAct').innerHTML = '';
    const tgReady = (ctx.store.caps || {}).telegram !== false;
    $('.mk .ft').innerHTML = tgReady
      ? `<div class="next"><span>Supaya tidak ada tenggat yang terlewat, sambungkan notifikasi Telegram.</span>
      <span class="acts"><a class="btn" href="#/antrean">Lewati</a><a class="btn pri" href="#/telegram?awal=1">Lanjut: notifikasi Telegram</a></span></div>`
      : `<div class="next"><span>Retur dari tokomu sudah mulai masuk.</span>
      <span class="acts"><a class="btn pri" href="#/antrean">Lihat antrean</a></span></div>`;
  }
}
