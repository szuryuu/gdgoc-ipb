import { $, esc, I, brand, countdown, errorText, toast, mascot } from '../ui.js';
import { setSession } from '../store.js';
import { PRODUCT_NAME } from '../brand.js';

export async function render(ctx, app) {
  const onboarding = ctx.query.awal === '1';
  let poll = null, ttl = null;
  ctx.onCleanup(() => { clearInterval(poll); clearInterval(ttl); });

  const frame = inner => `<div class="cx">
    <div class="top">${brand('#/antrean')}<span class="step">${onboarding ? 'Langkah 3 dari 3' : 'Pengaturan notifikasi'}</span></div>
    <h1>Notifikasi Telegram</h1>
    <p>${PRODUCT_NAME} mengirim pesan ke Telegram-mu saat ada retur baru dan saat tenggat tinggal 2 jam. Keputusan tetap kamu ambil di aplikasi, bukan di Telegram.</p>
    ${onboarding ? `<div class="mascot-box">${mascot('left', 160)}</div>` : ''}
    ${inner}
    <div class="tgprev" aria-label="Contoh pesan notifikasi"><div class="k">Contoh pesan</div>
      <div class="bubble"><b>Retur baru: Lampu meja LED</b><br>Pembeli bilang kap lampunya retak. Saran: terima retur.<br>Sisa 1 j 35 m untuk menjawab.<br><span class="lnk">Buka kasus di ${PRODUCT_NAME}</span></div></div>
    <div class="acts end">${onboarding ? '<a class="btn" href="#/antrean">Lewati</a>' : '<a class="btn" href="#/antrean">Kembali ke antrean</a>'}</div></div>`;

  const connectedCard = () => `<div class="mk"><div class="okbox"><span class="c">${I('check')}</span><div><b>Telegram terhubung</b>
    <small>Notifikasi retur baru dan tenggat akan dikirim ke Telegram-mu.</small></div><a class="btn pri" href="#/antrean">Lihat antrean</a></div></div>`;

  if (ctx.store.session.telegram.connected) { app.innerHTML = frame(connectedCard()); return; }

  async function start() {
    clearInterval(poll); clearInterval(ttl);
    app.innerHTML = frame(`<div class="mk"><div class="tgbox"><div class="sk sk-line" style="width:40%"></div><div class="sk sk-h1" style="width:30%"></div></div></div>`);
    let link;
    try { link = await ctx.api.telegramLink(); }
    catch (e) {
      if (ctx.handleError(e)) return;
      const t = errorText(e);
      app.innerHTML = frame(`<div class="callout red" role="alert">${I('circleAlert')}<div><b>${esc(t.title.replace(/\.$/, ''))}.</b> ${esc(t.text)}</div></div>
        ${e.status === 501 ? '' : `<div class="acts"><button class="btn pri" id="tgRetry">Coba lagi</button></div>`}`);
      const retry = $('#tgRetry');
      if (retry) retry.addEventListener('click', start);
      return;
    }
    if (!ctx.isCurrent()) return;
    app.innerHTML = frame(`<div class="mk"><div class="tgbox">
      <ol class="steps-num"><li>Buka bot <b>@${PRODUCT_NAME}Bot</b> di Telegram.</li><li>Kirim kode ini, atau tekan tombol di bawah supaya terkirim otomatis.</li></ol>
      <div class="code mono" aria-label="Kode ${esc(link.code.split('').join(' '))}">${esc(link.code)}</div>
      <div class="acts"><a class="btn pri" href="${esc(link.deep_link)}" target="_blank" rel="noopener">${I('external')}Buka Telegram</a>
        ${ctx.api.dev ? '<button class="btn" id="devTg">Simulasi: kode diterima bot</button>' : ''}</div>
      <p class="wait" id="tgWait" aria-live="polite"><span class="spin" aria-hidden="true"></span>Menunggu pesan dari Telegram. Kode berlaku <span class="mono" id="tgTtl"></span>.</p>
    </div></div>`);

    const exp = () => {
      const left = Date.parse(link.expires_at) - Date.now();
      const el = $('#tgTtl');
      if (el) el.textContent = countdown(link.expires_at);
      if (left <= 0) {
        clearInterval(poll); clearInterval(ttl);
        $('.tgbox').innerHTML = `<div class="callout yel" role="alert">${I('timer')}<div><b>Kodenya kedaluwarsa.</b> Kode hanya berlaku 15 menit supaya tidak bisa dipakai orang lain. Buat kode baru untuk mencoba lagi.</div></div>
          <div class="acts"><button class="btn pri" id="tgNew">Buat kode baru</button></div>`;
        $('#tgNew').addEventListener('click', start);
      }
    };
    exp();
    ttl = setInterval(exp, 1000);
    poll = setInterval(async () => {
      try {
        const st = await ctx.api.telegramStatus();
        if (st.connected) {
          clearInterval(poll); clearInterval(ttl);
          setSession(await ctx.api.session());
          if (ctx.isCurrent()) app.innerHTML = frame(connectedCard());   // jangan menimpa halaman lain kalau sudah pindah
          toast('Telegram terhubung.');
        }
      } catch (e) { if (ctx.handleError(e)) { clearInterval(poll); clearInterval(ttl); } }
    }, 3000);
    const dev = $('#devTg');
    if (dev) dev.addEventListener('click', () => { ctx.api.dev.telegramConnect(); dev.disabled = true; dev.textContent = 'Menunggu pengecekan…'; });
  }
  start();
}
