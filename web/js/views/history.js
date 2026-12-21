import { $, $$, esc, rp, fmtDate, stateBlock, loadError } from '../ui.js';
import { setCases } from '../store.js';
import { auditText } from '../plain.js';

const RESULT = {
  sent: ['Terkirim', 'badge--ok'],
  failed: ['Gagal terkirim', 'badge--bad'],
  expired: ['Kedaluwarsa', 'badge--muted'],
  cancelled: ['Dibatalkan', 'badge--muted']
};
const FILTERS = [['all', 'Semua'], ['sent', 'Terkirim'], ['failed', 'Gagal'], ['expired', 'Kedaluwarsa'], ['cancelled', 'Dibatalkan']];

// Judul hari dalam zona waktu lokal: "Hari ini, 21 Des", "Kemarin, 20 Des", lalu "19 Des" (+ tahun kalau beda tahun).
function dayLabel(d, now) {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const day = new Date(d.getFullYear(), d.getMonth(), d.getDate());
  const diff = Math.round((today - day) / 864e5);
  const base = fmtDate(d.toISOString(), false) + (d.getFullYear() !== now.getFullYear() ? ` ${d.getFullYear()}` : '');
  if (diff === 0) return `Hari ini, ${base}`;
  if (diff === 1) return `Kemarin, ${base}`;
  return base;
}

// Satu entri = satu tautan ke proses kasus (tidak ada tautan lain di dalamnya).
function entryHTML(e, roundOf) {
  const r = RESULT[e.result] || [e.result, ''];
  const d = new Date(e.at);
  const hm = `${String(d.getHours()).padStart(2, '0')}.${String(d.getMinutes()).padStart(2, '0')}`;
  return `<a class="entry" href="#/kasus/${esc(e.case_id)}?tahap=5&amp;putaran=${roundOf(e)}">
    <time>${hm}</time>
    <span class="entry__main"><b>${esc(e.action || auditText(e))}</b><small><span class="mono">${esc(e.case_id)}</span> · ${esc(e.item)} · oleh ${esc(e.approved_by)} · kode <span class="mono" title="${esc(e.payload_hash)}">${esc(String(e.payload_hash || '').slice(0, 8))}</span></small></span>
    <span class="entry__amount">${e.amount != null ? rp(e.amount) : '—'}</span>
    <span class="entry__result"><span class="badge ${r[1]}">${esc(r[0])}</span><span class="entry__more">Lihat proses</span></span>
  </a>`;
}

// Linimasa per hari, terbaru di atas (zona waktu lokal browser).
function timelineHTML(list, roundOf) {
  const now = new Date();
  const key = d => `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
  const days = [];
  for (const e of [...list].sort((a, b) => Date.parse(b.at) - Date.parse(a.at))) {
    const d = new Date(e.at);
    let day = days.find(x => x.key === key(d));
    if (!day) { day = { key: key(d), label: dayLabel(d, now), entries: [] }; days.push(day); }
    day.entries.push(e);
  }
  return `<div class="timeline">${days.map(day => `<section class="day" aria-labelledby="d-${day.key}">
    <h2 id="d-${day.key}">${esc(day.label)}</h2>${day.entries.map(e => entryHTML(e, roundOf)).join('')}</section>`).join('')}</div>`;
}

export async function render(ctx, app) {
  app.classList.add('hpage');
  ctx.onCleanup(() => app.classList.remove('hpage'));
  const head = chips => `<div class="head"><div><h1>Riwayat keputusan</h1>
    <p>Semua aksi yang kamu setujui dan hasilnya di marketplace.</p></div>${chips || ''}</div>`;
  app.innerHTML = `<div class="content">${head()}<div class="sk sk-rows"></div></div>`;
  let entries;
  try { entries = await ctx.api.audit(); }
  catch (e) {
    if (!ctx.isCurrent() || ctx.handleError(e)) return;
    app.innerHTML = `<div class="content">${head()}${loadError(e)}</div>`;
    const retry = $('#retry');
    if (retry) retry.addEventListener('click', () => render(ctx, app));
    return;
  }
  try { setCases(await ctx.api.listCases()); } catch (e) { /* jumlah di header diperbarui saat berikutnya */ }
  if (!ctx.isCurrent()) return;
  ctx.netOk();

  if (!entries.length) {
    app.innerHTML = `<div class="content">${head()}${stateBlock({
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
  const chips = `<div class="chips" role="group" aria-label="Saring berdasarkan hasil">${FILTERS.map(([k, l]) =>
    `<button type="button" class="chip" data-f="${k}" aria-pressed="false">${esc(l)} <span>${count(k)}</span></button>`).join('')}</div>`;

  function draw() {
    const list = filter === 'all' ? entries : entries.filter(e => e.result === filter);
    $('#tl').innerHTML = list.length
      ? timelineHTML(list, roundOf)
      : stateBlock({ icon: 'search', title: 'Tidak ada aksi dengan status ini', actions: '<button class="btn" id="clearF">Tampilkan semua</button>' });
    $$('.chip').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.f === filter)));
    const cf = $('#clearF');
    if (cf) cf.addEventListener('click', () => { filter = 'all'; draw(); });
  }

  app.innerHTML = `<div class="content">${head(chips)}
    <div id="tl"></div>
    <p class="foot">Kode memastikan yang dikirim ke marketplace sama persis dengan yang kamu setujui.</p></div>`;
  $$('.chip').forEach(b => b.addEventListener('click', () => { filter = b.dataset.f; draw(); }));
  draw();
}
