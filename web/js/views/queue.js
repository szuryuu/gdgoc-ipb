import { $, esc, rp, I, timeLeft, fmtDate, STATUS, stateBlock, loadError, skeletonQueue, toast } from '../ui.js';
import { setCases, store } from '../store.js';
import { install } from '../install.js';
import { PRODUCT_NAME } from '../brand.js';
import { QUEUE_FILTERS, filterQueue, normalizeQueueFilter, queueHash } from '../queue-filter.js';

const PROCESSING = ['waiting_buyer', 'appeal_in_progress'];
const byDeadline = (a, b) => (Date.parse(a.deadline_at || '9999') - Date.parse(b.deadline_at || '9999'));
const QUEUE_GROUPS = [
  ['Perlu keputusanmu', c => c.status === 'needs_decision'],
  ['Pemeriksaan gagal', c => c.status === 'check_failed'],
  ['Belum dicek', c => c.status === 'not_checked'],
  ['Menunggu kuota', c => c.status === 'checking' && c.quota_blocked],
  ['Sedang dicek', c => c.status === 'checking' && !c.quota_blocked],
  ['Sedang diproses', c => PROCESSING.includes(c.status)],
  ['Selesai', c => c.status === 'done']
];

const OUTCOME = {
  accepted: 'retur diterima', partial_refund: 'refund sebagian', appeal_won: 'banding dikabulkan',
  appeal_lost: 'banding ditolak', auto_accepted: 'disetujui otomatis'
};

// Titik status per baris: kuning = perlu keputusanmu, biru = sedang dicek, hijau = selesai, merah = gagal.
const DOTS = {
  checking: 'dot--checking', appeal_in_progress: 'dot--checking',
  needs_decision: 'dot--decide', waiting_buyer: 'dot--decide',
  check_failed: 'dot--fail', done: 'dot--done'
};

function clockSub(c, t) {
  if (c.status === 'appeal_in_progress') return 'menunggu keputusan marketplace';
  if (c.status === 'waiting_buyer') return 'menunggu balasan pembeli';
  if (c.status === 'done') return c.outcome ? `${OUTCOME[c.outcome.type] || 'selesai'}, ${fmtDate(c.outcome.at, false)}` : 'selesai';
  if (!t) return '';
  if (t.over) return 'retur disetujui otomatis';
  return t.level === 'kritis' ? 'lewat ini, refund otomatis' : 'sisa waktu respons';
}

// Kolom tenggat: sisa waktu + catatan kecil. data-deadline dipakai ticker di main.js.
function due(c) {
  const t = timeLeft(c.deadline_at);
  const live = t && ['needs_decision', 'checking', 'check_failed'].includes(c.status);
  const lvl = live && t.level === 'kritis' ? 'due--late' : live && t.level === 'dekat' ? 'due--soon' : 'due--ok';
  return `<span class="due ${lvl}" ${live ? `data-deadline="${esc(c.deadline_at)}"` : ''}>
    <strong class="v">${live ? esc(t.short) : '—'}</strong><small>${esc(clockSub(c, live ? t : null))}</small></span>`;
}

// Foto tidak ada → .thumb--empty sejak awal; gagal dimuat → diganti saat event error (bindThumbFallback).
function thumb(c) {
  return c.thumb
    ? `<img class="thumb" src="${esc(c.thumb)}" alt="">`
    : '<span class="thumb thumb--empty" aria-hidden="true"></span>';
}

function row(c) {
  const st = c.status === 'checking' && c.quota_blocked
    ? 'Menunggu kuota'
    : (STATUS[c.status] || [c.status, ''])[0];
  return `<a class="row" href="#/kasus/${esc(c.id)}">
    ${thumb(c)}
    ${due(c)}
    <span class="case"><code>${esc(c.id)}</code><b>${esc(c.reason)}</b></span>
    <span class="item">${esc(c.item.name)}</span>
    <span class="value">${rp(c.item.price)}</span>
    <span class="status"><span class="dot ${DOTS[c.status] || 'dot--checking'}" aria-hidden="true"></span>${esc(st)}</span>
  </a>`;
}

// Pita kraft + satu lakban hitam-kuning (tanpa animasi; isi sama dengan contoh).
function band() {
  const pair = `<span class="b">${PRODUCT_NAME}</span><span class="l">cek dulu, baru jawab retur</span>`;
  return `<div class="band" aria-hidden="true"><div class="band__tape"><div class="band__text">${pair.repeat(5)}</div></div></div>`;
}

function groupedCases(cases) {
  return QUEUE_GROUPS.map(([title, match]) => [title, cases.filter(match).sort(byDeadline)])
    .filter(([, list]) => list.length);
}

function queueCards(groups) {
  return groups.map(([title, list], i) => `<section class="queue-card${i === 0 ? ' queue-card--lead' : ''}" aria-labelledby="qc-${i}">
    <h2 id="qc-${i}">${title} <span class="count">${list.length}</span></h2>
    ${list.map(row).join('')}</section>`).join('');
}

function filterControls(cases, active) {
  const count = key => key === 'all' ? cases.length : cases.filter(c => c.status === key).length;
  return `<div class="queue-filters">
    <label class="fld queue-search"><span>Cari kasus</span><input id="queueSearch" type="search" autocomplete="off" placeholder="Nama barang, nomor pesanan, atau nomor kasus"></label>
    <div class="queue-filter-chips" role="group" aria-label="Saring berdasarkan status">${QUEUE_FILTERS.map(([key, label]) => {
      const n = count(key);
      return n || key === 'all' || key === active
        ? `<button type="button" class="chip" data-status="${key}" aria-pressed="${String(key === active)}">${label}${n ? ` <span>${n}</span>` : ''}</button>`
        : '';
    }).join('')}</div>
    <p id="queueResultsSummary" class="sr" aria-live="polite"></p>
  </div>`;
}

function mountQueueFilters(ctx, app, cases) {
  const search = $('#queueSearch', app);
  const results = $('#queueResults', app);
  const summary = $('#queueResultsSummary', app);
  const chips = () => [...app.querySelectorAll('[data-status]')];
  let status = normalizeQueueFilter(ctx.query.status);
  let timer = null;

  const draw = (query = search.value) => {
    const filtered = filterQueue(cases, query, status);
    summary.textContent = `Menampilkan ${filtered.length} dari ${cases.length} kasus.`;
    chips().forEach(chip => chip.setAttribute('aria-pressed', String(chip.dataset.status === status)));
    results.innerHTML = filtered.length
      ? queueCards(groupedCases(filtered))
      : stateBlock({ icon: 'search', title: 'Tidak ada kasus yang cocok.', actions: '<button class="btn" id="queueClear">Hapus filter</button>' });
    const clear = $('#queueClear', results);
    if (clear) clear.addEventListener('click', () => {
      clearTimeout(timer);
      status = 'all';
      search.value = '';
      history.pushState(null, '', queueHash('', status));
      draw('');
      search.focus();
    });
  };

  const updateHash = (query, replace) => {
    history[replace ? 'replaceState' : 'pushState'](null, '', queueHash(query, status));
  };
  search.value = ctx.query.q || '';
  search.addEventListener('input', () => {
    clearTimeout(timer);
    timer = setTimeout(() => {
      updateHash(search.value, true);
      draw();
    }, 150);
  });
  chips().forEach(chip => chip.addEventListener('click', () => {
    clearTimeout(timer);
    status = normalizeQueueFilter(chip.dataset.status);
    updateHash(search.value, false);
    draw();
  }));
  ctx.onCleanup(() => clearTimeout(timer));
  draw();
}

function installCard() {
  if (install.dismissed) return '';
  return `<div class="inst" id="inst"><span class="ic">${I('phone')}</span>
    <div><b>Pasang ${PRODUCT_NAME} di HP</b><small>Buka antrean retur langsung dari layar utama, tanpa mencari tab browser.</small></div>
    <div class="acts"><button class="btn pri" id="instGo">Pasang</button><button class="btn" id="instNo">Nanti</button></div></div>`;
}

export async function render(ctx, app) {
  app.innerHTML = skeletonQueue();
  let cases, pricing;
  try {
    [cases, pricing] = await Promise.all([ctx.api.listCases(), ctx.api.plans ? ctx.api.plans() : Promise.resolve(null)]);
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
  const quotaLine = pricing && pricing.current
    ? `<small class="queue-quota">${esc(String(pricing.current.used))} dari ${esc(String(pricing.current.limit))} pemeriksaan bulan ini terpakai</small>`
    : '';
  app.classList.add('qpage');
  ctx.onCleanup(() => app.classList.remove('qpage'));

  if (!cases.length) {
    app.innerHTML = `${band()}<div class="content"><div class="intro"><h1>Antrean retur</h1>
      <p>Belum ada retur. Retur baru dari marketplace akan muncul di sini.</p>${quotaLine}</div>
      ${stateBlock({
        icon: 'inbox', title: 'Belum ada retur',
        text: 'Retur baru akan muncul di sini begitu pembeli mengajukannya, dan kamu juga dapat notifikasi di Telegram. Sambil menunggu, unggah video packing supaya buktinya siap kalau nanti dibutuhkan.',
        actions: '<a class="btn pri" href="#/unggah">Unggah video packing</a>'
      })}</div>`;
    return;
  }

  const need = cases.filter(c => c.status === 'needs_decision').sort(byDeadline);
  const failed = cases.filter(c => c.status === 'check_failed').sort(byDeadline);
  const unchecked = cases.filter(c => c.status === 'not_checked').sort(byDeadline);
  const quota = cases.filter(c => c.status === 'checking' && c.quota_blocked).sort(byDeadline);
  const checking = cases.filter(c => c.status === 'checking' && !c.quota_blocked).sort(byDeadline);
  const proc = cases.filter(c => PROCESSING.includes(c.status)).sort(byDeadline);
  const done = cases.filter(c => c.status === 'done');

  // Prioritaskan yang membutuhkan tindakan seller; kasus aktif tetap berada setelahnya.
  const summary = need.length
    ? `${need.length} retur perlu keputusanmu.`
    : failed.length
      ? `${failed.length} pemeriksaan gagal. Periksa ulang untuk mendapatkan saran.`
      : unchecked.length
        ? `${unchecked.length} retur belum dicek. Mulai pemeriksaan saat kamu siap.`
        : quota.length
          ? `${quota.length} retur menunggu kuota pemeriksaan bulan depan.`
          : checking.length || proc.length
            ? `Belum ada yang perlu kamu putuskan. ${checking.length + proc.length} retur sedang diproses.<span class="intro__more"> Kamu akan diberi tahu saat ada yang butuh keputusanmu.</span>`
            : 'Semua retur sudah kamu jawab.';

  const active = normalizeQueueFilter(ctx.query.status);
  app.innerHTML = `${band()}<div class="content"><div class="intro"><h1>Antrean retur</h1><p>${summary}</p>${quotaLine}</div>
    ${filterControls(cases, active)}<div id="queueResults"></div>${installCard()}</div>`;
  mountQueueFilters(ctx, app, cases);
  bindThumbFallback(app);
  bindInstall();
  watchChecking(ctx, app);
}

// Foto gagal dimuat (event error) → ganti dengan placeholder, bukan ikon gambar rusak.
function bindThumbFallback(app) {
  app.querySelectorAll('img.thumb').forEach(img => {
    const fallback = () => {
      const ph = document.createElement('span');
      ph.className = 'thumb thumb--empty';
      ph.setAttribute('aria-hidden', 'true');
      img.replaceWith(ph);
    };
    if (img.complete && img.naturalWidth === 0) return fallback();
    img.addEventListener('error', fallback, { once: true });
  });
}

// Antrean ikut terbarui langsung: satu aliran SSE ke kasus checking paling dekat tenggatnya.
// Begitu kasus itu selesai, antrean dirender ulang dan mengawasi kasus berikutnya (tanpa reload).
let unwatchQueue = null;
function watchChecking(ctx, app) {
  if (unwatchQueue) { unwatchQueue(); unwatchQueue = null; }
  const next = store.cases.filter(c => c.status === 'checking' && !c.quota_blocked).sort(byDeadline)[0];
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
