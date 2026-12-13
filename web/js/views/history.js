import { $, $$, esc, rp, I, fmtDate, stateBlock, loadError } from '../ui.js';
import { setCases } from '../store.js';
import { auditText } from '../plain.js';

const RESULT = {
  sent: ['Terkirim', 'b-grn'],
  failed: ['Gagal', 'b-red'],
  expired: ['Kedaluwarsa', 'b-neutral'],
  cancelled: ['Dibatalkan', 'b-neutral']
};
const FILTERS = [['all', 'Semua'], ['sent', 'Terkirim'], ['failed', 'Gagal'], ['expired', 'Kedaluwarsa'], ['cancelled', 'Dibatalkan']];

export async function render(ctx, app) {
  const headHTML = `<div class="qhead"><h1>Riwayat keputusan</h1>
    <p>Semua aksi ke marketplace yang pernah kamu setujui, termasuk yang gagal atau dibatalkan. Tidak ada aksi yang dikirim tanpa tercatat di sini.</p></div>`;
  app.innerHTML = `<div class="qmax">${headHTML}<div class="sk sk-rows" style="margin-top:24px"></div></div>`;
  let entries;
  try { entries = await ctx.api.audit(); }
  catch (e) {
    if (!ctx.isCurrent() || ctx.handleError(e)) return;
    app.innerHTML = `<div class="qmax">${headHTML}${loadError(e)}</div>`;
    const retry = $('#retry');
    if (retry) retry.addEventListener('click', () => render(ctx, app));
    return;
  }
  try { setCases(await ctx.api.listCases()); } catch (e) { /* jumlah di header diperbarui saat berikutnya */ }
  if (!ctx.isCurrent()) return;
  ctx.netOk();

  if (!entries.length) {
    app.innerHTML = `<div class="qmax">${headHTML}${stateBlock({
      icon: 'history', title: 'Belum ada keputusan',
      text: 'Setiap aksi yang kamu setujui, misalnya menerima retur atau mengajukan banding, akan tercatat di sini lengkap dengan waktu dan isinya.',
      actions: '<a class="btn pri" href="#/antrean">Lihat antrean retur</a>'
    })}</div>`;
    return;
  }

  // Putaran tempat entri ini terjadi: naik setiap kali ada aksi terkirim sebelumnya di kasus yang sama (tawaran lalu balasan pembeli).
  const roundOf = e => 1 + entries.filter(x => x.case_id === e.case_id && x.result === 'sent' && Date.parse(x.at) < Date.parse(e.at)).length;
  let filter = FILTERS.some(f => f[0] === ctx.query.hasil) ? ctx.query.hasil : 'all';
  const count = k => k === 'all' ? entries.length : entries.filter(e => e.result === k).length;

  function draw() {
    const list = filter === 'all' ? entries : entries.filter(e => e.result === filter);
    const rows = list.map(e => {
      const r = RESULT[e.result] || [e.result, ''];
      return `<tr>
        <td class="nowrap" data-label="Waktu">${esc(fmtDate(e.at))}<div class="by">oleh ${esc(e.approved_by)}</div></td>
        <td data-label="Kasus"><div><a href="#/kasus/${esc(e.case_id)}"><span class="mono">${esc(e.case_id)}</span></a><div class="s">${esc(e.item)}</div></div></td>
        <td data-label="Aksi">${esc(auditText(e))}</td>
        <td class="num" data-label="Nominal">${e.amount != null ? rp(e.amount) : '—'}</td>
        <td data-label="Hasil"><span><span class="badge ${r[1]}">${esc(r[0])}</span></span></td>
        <td class="code" data-label="Kode persetujuan" title="${esc(e.payload_hash)}">${esc(e.payload_hash.slice(0, 8))}</td>
        <td class="proses" data-label="Proses"><a href="#/kasus/${esc(e.case_id)}?tahap=5&amp;putaran=${roundOf(e)}">Lihat proses</a></td></tr>`;
    }).join('');
    $('#hist').innerHTML = list.length
      ? `<div class="tablewrap"><table class="tbl"><caption class="sr">Riwayat keputusan, ${list.length} baris</caption>
          <thead><tr><th scope="col">Waktu</th><th scope="col">Kasus</th><th scope="col">Aksi</th><th scope="col" class="num">Nominal</th><th scope="col">Hasil</th><th scope="col" title="Kode persetujuan" aria-label="Kode persetujuan">Kode</th><th scope="col"><span class="sr">Proses</span></th></tr></thead>
          <tbody>${rows}</tbody></table></div>`
      : stateBlock({ icon: 'search', title: 'Tidak ada aksi dengan status ini', actions: '<button class="btn" id="clearF">Tampilkan semua</button>' });
    $$('.chip').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.f === filter)));
    const cf = $('#clearF');
    if (cf) cf.addEventListener('click', () => { filter = 'all'; draw(); });
  }

  app.innerHTML = `<div class="qmax">${headHTML}
    <div class="chips" role="group" aria-label="Saring berdasarkan hasil">${FILTERS.map(([k, l]) =>
      `<button type="button" class="chip" data-f="${k}" aria-pressed="false">${esc(l)} <span>${count(k)}</span></button>`).join('')}</div>
    <div id="hist"></div>
    <p class="note">${I('lock')} Kode ini memastikan yang dikirim ke Shopee sama persis dengan yang kamu setujui.</p></div>`;
  $$('.chip').forEach(b => b.addEventListener('click', () => { filter = b.dataset.f; draw(); }));
  draw();
}
