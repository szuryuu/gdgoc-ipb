import { $, esc, I, rp, loadError, toast } from '../ui.js';
import { brand } from '../ui.js';
import { setSession } from '../store.js';

const FOR = {
  gratis: 'Untuk mencoba di toko sendiri',
  toko: 'Untuk toko yang rutin dapat retur',
  tumbuh: 'Untuk toko dengan retur harian'
};

const planByID = (plans, id) => plans.find(p => p.id === id) || { price: 0, checks_per_month: 0 };

function feature(feature, capabilities) {
  const soon = feature.capability && capabilities[feature.capability] === false;
  return `<li>${I('check')}<span>${esc(feature.label)}${soon ? ' <span class="price-chip">Segera</span>' : ''}</span></li>`;
}

function buttonClass(id) {
  return id === 'toko' ? 'btn btn--dark' : 'btn btn--line';
}

export async function render(ctx, app) {
  let data;
  try { data = await ctx.api.plans(); }
  catch (e) {
    if (!ctx.isCurrent() || ctx.handleError(e)) return;
    app.innerHTML = `<div class="content">${loadError(e)}</div>`;
    const retry = $('#retry');
    if (retry) retry.addEventListener('click', () => render(ctx, app));
    return;
  }
  if (!ctx.isCurrent()) return;
  ctx.netOk();

  const plans = data.plans || [];
  const capabilities = data.capabilities || ctx.store.caps || {};
  const gratis = planByID(plans, 'gratis');
  const toko = planByID(plans, 'toko');
  const tumbuh = planByID(plans, 'tumbuh');
  const publicTop = ctx.store.session ? '' : `<header class="pricing-topbar"><div class="pricing-wrap">${brand('#/')}<a class="pricing-login" href="#/masuk">Masuk</a></div></header>`;
  const current = data.current;
  const usage = current && current.limit ? `<p class="pricing-usage">${esc(String(current.used))} dari ${esc(String(current.limit))} pemeriksaan bulan ini terpakai</p>` : '';
  const plansHTML = plans.map(p => `<article class="pricing-plan${p.id === 'toko' ? ' pricing-plan--pick' : ''}">
    ${p.id === 'toko' ? '<span class="pricing-tape">Disarankan</span>' : ''}
    <h2>${esc(p.name)}</h2>
    <p class="pricing-for">${esc(FOR[p.id] || '')}</p>
    <div class="pricing-price"><strong>${esc(rp(p.price))}</strong><span>/bulan</span></div>
    <p class="pricing-quota">${esc(String(p.checks_per_month))} retur dicek per bulan</p>
    <ul class="pricing-feats">${(p.features || []).map(f => feature(f, capabilities)).join('')}</ul>
    <div class="pricing-cta"><button class="${buttonClass(p.id)}" data-demo>Coba toko contoh</button></div>
  </article>`).join('');
  const tokoShare = toko.price && tumbuh.price ? Math.round(toko.price / tumbuh.price * 100) : 0;
  const priceText = `Contoh dari toko contoh: lampu meja ${rp(tumbuh.price)} yang terlihat utuh di video packing, tapi pembeli bilang retak. Kalau retur itu diterima tanpa dicek, rugimu sama dengan tiga bulan paket Toko.`;

  app.innerHTML = `${publicTop}<div class="pricing-page"><div class="pricing-band" aria-hidden="true"><div class="pricing-band__tape"><div class="pricing-band__text"><span class="b">Clockwork</span><span class="l">cek dulu, baru jawab retur</span><span class="b">Clockwork</span><span class="l">cek dulu, baru jawab retur</span><span class="b">Clockwork</span><span class="l">cek dulu, baru jawab retur</span></div></div></div>
    <main class="pricing-wrap pricing-content">
      <div class="pricing-intro"><h1>Bayar sesuai jumlah retur yang kamu cek.</h1><p>Mulai gratis. Naik paket kalau retur di tokomu bertambah.</p>${usage}</div>
      <section class="pricing-plans" aria-label="Paket">${plansHTML}</section>
      <p class="pricing-note">Retur yang dicek tapi belum terpakai tidak dibawa ke bulan berikutnya.</p>
      <section class="pricing-why" aria-labelledby="pricing-why-title"><div><h2 id="pricing-why-title">Satu retur yang salah diterima sudah lebih mahal dari paketnya</h2><p>${esc(priceText)}</p></div><div class="pricing-bars" role="img" aria-label="Perbandingan rugi menerima satu retur dan paket Toko"><div class="pricing-bar"><span>Terima 1 retur lampu</span><div class="pricing-track"><div class="pricing-fill pricing-fill--loss" style="width:100%">${esc(rp(tumbuh.price))}</div></div></div><div class="pricing-bar"><span>Paket Toko, 1 bulan</span><div class="pricing-track"><div class="pricing-fill pricing-fill--plan" style="width:${tokoShare}%">${esc(rp(toko.price))}</div></div></div></div></section>
      <section class="pricing-faq" aria-labelledby="pricing-faq-title"><h2 id="pricing-faq-title">Pertanyaan</h2><details><summary>Apa yang dihitung sebagai satu retur dicek?</summary><p>Satu pengajuan retur yang buktinya diperiksa Clockwork. Membuka ulang kasus yang sama, atau memeriksa ulang bukti yang tidak berubah, tidak dihitung lagi.</p></details><details><summary>Kalau kuota bulan ini habis?</summary><p>Retur baru tetap masuk antrean dengan tenggatnya, tapi buktinya tidak diperiksa otomatis sampai bulan berikutnya atau sampai kamu naik paket. Kamu tetap bisa menjawab retur langsung di marketplace.</p></details><details><summary>Apakah ada biaya per transaksi atau potongan dari penjualan?</summary><p>Tidak. Yang kamu bayar hanya harga paket bulanan.</p></details><details><summary>Apakah Clockwork bisa mengirim jawaban tanpa persetujuanku?</summary><p>Tidak, di paket mana pun. Setiap jawaban ke marketplace butuh persetujuanmu, dan kode persetujuan hanya berlaku untuk isi yang kamu lihat.</p></details></section>
      <p class="pricing-disclaimer">Harga rencana untuk versi publik. Versi ini belum menerima pembayaran, dan semua toko di dalamnya adalah toko contoh.</p>
    </main></div>`;

  app.querySelectorAll('[data-demo]').forEach(button => button.addEventListener('click', async () => {
    button.disabled = true;
    button.textContent = 'Membuka toko contoh…';
    try {
      setSession(await ctx.api.demoLogin());
      ctx.go('/antrean');
    } catch (e) {
      button.disabled = false;
      button.textContent = 'Coba toko contoh';
      toast(e.message || 'Toko contoh belum bisa dibuka.', 'err');
    }
  }));
}
