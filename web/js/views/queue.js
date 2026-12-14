import { $, esc, rp, I, timeLeft, fmtDate, STATUS, stateBlock, loadError, skeletonQueue, mascot, toast } from '../ui.js';
import { setCases, store } from '../store.js';
import { install } from '../install.js';
import { PRODUCT_NAME } from '../brand.js';

const PROCESSING = ['checking', 'check_failed', 'waiting_buyer', 'appeal_in_progress'];
const byDeadline = (a, b) => (Date.parse(a.deadline_at || '9999') - Date.parse(b.deadline_at || '9999'));

const OUTCOME = {
  accepted: 'retur diterima', partial_refund: 'refund sebagian', appeal_won: 'banding dikabulkan',
  appeal_lost: 'banding ditolak', auto_accepted: 'disetujui otomatis'
};

function clockSub(c, t) {
  if (c.status === 'appeal_in_progress') return 'menunggu keputusan marketplace';
  if (c.status === 'waiting_buyer') return 'menunggu balasan pembeli';
  if (c.status === 'done') return c.outcome ? `${OUTCOME[c.outcome.type] || 'selesai'}, ${fmtDate(c.outcome.at, false)}` : 'selesai';
  if (!t) return '';
  if (t.over) return 'retur disetujui otomatis';
  return t.level === 'kritis' ? 'lewat ini, refund otomatis' : 'sisa waktu respons';
}

function clock(c, cls = '') {
  const t = timeLeft(c.deadline_at);
  const live = t && ['needs_decision', 'checking', 'check_failed'].includes(c.status);
  return `<div class="clk ${cls} ${live ? 'lv-' + t.level : ''}" ${live ? `data-deadline="${esc(c.deadline_at)}"` : ''}>
    <span class="v">${live ? esc(t.short) : '—'}</span><small>${esc(clockSub(c, live ? t : null))}</small></div>`;
}

// Kolom terakhir mengikuti pola kolom lain: label kecil di atas, isi di bawah.
// Di kelompok "Perlu keputusanmu" statusnya sudah jelas dari judul kelompok, jadi yang ditampilkan sarannya.
function lastCol(c) {
  if (c.status === 'needs_decision' && c.suggestion) return `<div><div class="s">Saran</div><div class="sv">${esc(c.suggestion.label)}</div></div>`;
  const st = STATUS[c.status] || [c.status, ''];
  return `<div><div class="s">Status</div><div class="sv st"><span class="dot ${st[1]}" aria-hidden="true"></span>${esc(st[0])}</div></div>`;
}

function row(c) {
  return `<a class="row" href="#/kasus/${esc(c.id)}">
    <div class="th">${c.thumb ? `<img src="${esc(c.thumb)}" alt="">` : ''}</div>
    ${clock(c, 'sm')}
    <div><div class="s mono">${esc(c.id)}</div><div class="t">${esc(c.reason)}</div></div>
    <div class="hide"><div class="s">Barang</div>${esc(c.item.name)}</div>
    <div class="hide num"><div class="s">Nilai</div><div class="v">${rp(c.item.price)}</div></div>
    ${lastCol(c)}</a>`;
}

function hero(c) {
  return `<div class="grp">Paling mendesak</div>
  <a class="hero" href="#/kasus/${esc(c.id)}">
    <div class="th">${c.thumb ? `<img src="${esc(c.thumb)}" alt="">` : ''}</div>
    <div><span class="mono muted">${esc(c.id)}</span><h3>${esc(c.title)}</h3>
      <div class="muted sm">${esc(c.item.name)}, ${rp(c.item.price)}</div>
      ${c.suggestion ? `<div class="rec">Saran: <b>${esc(c.suggestion.label)}</b>. ${esc(c.suggestion.reason)}.</div>` : ''}</div>
    <div class="hero-side">${clock(c)}<span class="btn pri">Buka kasus</span></div></a>`;
}

function installCard() {
  if (install.dismissed) return '';
  return `<div class="inst" id="inst"><span class="ic">${I('phone')}</span>
    <div><b>Pasang ${PRODUCT_NAME} di HP</b><small>Buka antrean retur langsung dari layar utama, tanpa mencari tab browser.</small></div>
    <div class="acts"><button class="btn pri" id="instGo">Pasang</button><button class="btn" id="instNo">Nanti</button></div></div>`;
}

export async function render(ctx, app) {
  app.innerHTML = skeletonQueue();
  let cases;
  try {
    cases = await ctx.api.listCases();
  } catch (e) {
    if (!ctx.isCurrent() || ctx.handleError(e)) return;
    app.innerHTML = `<div class="qmax"><div class="qhead"><h1>Antrean retur</h1></div>${loadError(e)}</div>`;
    const retry = $('#retry');
    if (retry) retry.addEventListener('click', () => render(ctx, app));
    return;
  }
  if (!ctx.isCurrent()) return;
  ctx.netOk();
  setCases(cases);

  if (!cases.length) {
    app.innerHTML = `<div class="qmax"><div class="qhead"><h1>Antrean retur</h1></div>
      ${stateBlock({
        icon: 'inbox', title: 'Belum ada retur',
        text: 'Retur baru akan muncul di sini begitu pembeli mengajukannya, dan kamu juga dapat notifikasi di Telegram. Sambil menunggu, unggah video packing supaya buktinya siap kalau nanti dibutuhkan.',
        actions: '<a class="btn pri" href="#/unggah">Unggah video packing</a>'
      })}</div>`;
    return;
  }

  const need = cases.filter(c => c.status === 'needs_decision').sort(byDeadline);
  const proc = cases.filter(c => PROCESSING.includes(c.status)).sort(byDeadline);
  const done = cases.filter(c => c.status === 'done');
  const checking = cases.filter(c => c.status === 'checking').length;
  const urgent = need.filter(c => { const t = timeLeft(c.deadline_at); return t && t.level === 'kritis'; }).length;

  let h = `<div class="qmax"><div class="qhead"><h1>Antrean retur</h1><p>${need.length
    ? `${need.length} retur menunggu keputusanmu${urgent ? `, ${urgent} di antaranya tinggal kurang dari 2 jam` : ''}.`
    : 'Tidak ada retur yang menunggu keputusanmu.'}</p></div>`;

  if (need.length) {
    h += hero(need[0]);
    const rest = need.slice(1);
    if (rest.length) h += `<div class="grp">Perlu keputusanmu (${rest.length})</div><div class="rows">${rest.map(row).join('')}</div>`;
  } else if (checking) {
    // Belum ada yang perlu diputuskan, tapi bukan berarti beres: sebagian masih diperiksa.
    h += `<div class="mascot-box">${mascot('left', 176)}</div><div class="calm wait">${I('timer')}<div><b>Belum ada yang perlu kamu putuskan.</b> <span>${checking} retur sedang dicek.</span></div></div>`;
  } else {
    h += `<div class="mascot-box">${mascot('left', 176)}</div><div class="calm">${I('check')}<div><b>Semua retur sudah kamu jawab.</b><span>Retur baru akan muncul di sini dan dikirim ke Telegram-mu.</span></div></div>`;
  }
  if (proc.length) h += `<div class="grp">Sedang diproses (${proc.length})</div><div class="rows">${proc.map(row).join('')}</div>`;
  if (done.length) h += `<div class="grp">Selesai (${done.length})</div><div class="rows">${done.map(row).join('')}</div>`;
  app.innerHTML = h + installCard() + '</div>';
  bindInstall();
  watchChecking(ctx, app);
}

// Antrean ikut terbarui langsung: satu aliran SSE ke kasus checking paling dekat tenggatnya.
// Begitu kasus itu selesai, antrean dirender ulang dan mengawasi kasus berikutnya (tanpa reload).
let unwatchQueue = null;
function watchChecking(ctx, app) {
  if (unwatchQueue) { unwatchQueue(); unwatchQueue = null; }
  const next = store.cases.filter(c => c.status === 'checking').sort(byDeadline)[0];
  if (!next || !ctx.api.watchCase || ctx.api.mode !== 'http') return;
  const rerender = () => { if (!ctx.isCurrent()) return; render(ctx, app); };
  unwatchQueue = ctx.api.watchCase(next.id, {
    done: rerender,
    failed: rerender,
    error: () => { if (ctx.isCurrent()) toast('Pembaruan otomatis terputus. Muat ulang halaman untuk hasil terbaru.', 'err'); }
  });
}

function bindInstall() {
  const go = $('#instGo');
  if (!go) return;
  go.addEventListener('click', async () => { if (await install.prompt()) $('#inst').remove(); });
  $('#instNo').addEventListener('click', () => { install.dismiss(); $('#inst').remove(); });
}
