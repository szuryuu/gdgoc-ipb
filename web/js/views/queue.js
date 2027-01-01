import { $, esc, rp, I, timeLeft, fmtDate, STATUS, stateBlock, loadError, skeletonQueue, brandTape } from '../ui.js';
import { setCases, store, byDeadline } from '../store.js';
import { QUEUE_FILTERS, filterQueue, normalizeQueueFilter, queueHash } from '../queue-filter.js';

const PROCESSING = ['waiting_buyer', 'awaiting_buyer', 'appeal_in_progress'];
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
  needs_decision: 'dot--decide', waiting_buyer: 'dot--decide', awaiting_buyer: 'dot--decide',
  check_failed: 'dot--fail', done: 'dot--done'
};

function clockSub(c, t) {
  if (c.check_state === 'reevaluating') return 'memeriksa balasan pembeli';
  if (c.status === 'appeal_in_progress') return 'menunggu keputusan marketplace';
  if (c.status === 'waiting_buyer' || c.status === 'awaiting_buyer') return 'menunggu balasan pembeli';
  if (c.status === 'done') return c.outcome ? `${OUTCOME[c.outcome.type] || 'selesai'}, ${fmtDate(c.outcome.at, false)}` : 'selesai';
  if (!t) return '';
  if (t.over) return 'retur disetujui otomatis';
  return t.level === 'kritis' ? 'lewat ini, refund otomatis' : 'sisa waktu respons';
}

// Kolom tenggat: sisa waktu + catatan kecil. data-deadline dipakai ticker di main.js.
function due(c) {
  const t = timeLeft(c.deadline_at);
  const live = t && ['needs_decision', 'awaiting_buyer', 'checking', 'check_failed'].includes(c.status);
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
  const pendingReplyCheck = c.status === 'needs_decision' && c.check_state === 'reevaluating';
  const st = c.status === 'checking' && c.quota_blocked
    ? 'Menunggu kuota'
    : (STATUS[pendingReplyCheck ? 'checking' : c.status] || [c.status, ''])[0];
  return `<a class="row" data-case-id="${esc(c.id)}" href="#/kasus/${esc(c.id)}">
    ${thumb(c)}
    ${due(c)}
    <span class="case"><code>${esc(c.id)}</code><b>${esc(c.reason)}</b></span>
    <span class="item">${esc(c.item.name)}</span>
    <span class="value">${rp(c.item.price)}</span>
    <span class="status"><span class="dot ${DOTS[pendingReplyCheck ? 'checking' : c.status] || 'dot--checking'}" aria-hidden="true"></span>${esc(st)}</span>
  </a>`;
}

// Pita kraft + satu lakban hitam-kuning (tanpa animasi; isi sama dengan contoh).
function band() {
  return `<div class="band" aria-hidden="true">${brandTape('band__tape', 5)}</div>`;
}

function groupedCases(cases) {
  return QUEUE_GROUPS.map(([title, match]) => [title, cases.filter(match).sort(byDeadline)])
    .filter(([, list]) => list.length);
}

function groupBody([title, list], id) {
  const priority = title === 'Perlu keputusanmu';
  return `<h2 id="${id}"${priority ? ' class="qgroup--priority"' : ''}>${title} <span class="count">${list.length}</span></h2>
    ${priority ? `<p class="qgroup-hint">Jawab sebelum tenggat. Retur yang tidak dijawab otomatis disetujui.</p>` : ''}
    ${list.map(row).join('')}`;
}

function queueSection(group, i) {
  return `<section class="queue-card" aria-labelledby="qc-${i}">${groupBody(group, `qc-${i}`)}</section>`;
}

function chipButtons(cases, active) {
  const count = key => key === 'all' ? cases.length : filterQueue(cases, '', key).length;
  return QUEUE_FILTERS.map(([key, label]) => {
    const n = count(key);
    return n || key === 'all' || key === active
      ? `<button type="button" data-status="${key}" aria-pressed="${String(key === active)}">${label}${n ? ` <span>${n}</span>` : ''}</button>`
      : '';
  }).join('');
}

function filterControls(cases, active, pricing) {
  const current = pricing && pricing.current;
  const used = current ? Number(current.used || 0) : 0;
  const limit = current ? Number(current.limit || 0) : 0;
  const pct = limit ? Math.min(100, Math.max(0, used / limit * 100)) : 0;
  const quota = current && limit ? `<div class="quota" role="img" aria-label="${esc(`${used} dari ${limit} pemeriksaan bulan ini terpakai`)}">
    <div class="quota__bar"><span style="width:${pct}%"></span></div>
    <span><b>${esc(String(used))} dari ${esc(String(limit))}</b> pemeriksaan bulan ini</span>
  </div>` : '';
  return `<div class="toolbar">
    <div class="toolbar__top">
      <div class="search queue-search"><label for="queueSearch">Cari kasus</label><div class="search__box">${I('search')}<input id="queueSearch" type="search" autocomplete="off" placeholder="Barang, pesanan, atau no. kasus"></div></div>
      ${quota}
    </div>
    <div class="chips queue-filter-chips" role="group" aria-label="Filter status">${chipButtons(cases, active)}</div>
  </div>`;
}

function queueEmpty() {
  return '<div class="queue-empty"><p>Tidak ada kasus yang cocok.</p><button type="button" id="queueClear">Hapus filter</button></div>';
}

function queueCards(groups, cases, active, pricing) {
  const [lead, ...rest] = groups;
  const priority = lead && lead[0] === 'Perlu keputusanmu';
  return `<section id="queueLead" class="queue-card queue-card--lead${priority ? ' queue-card--priority' : ''}" aria-label="Daftar retur">
    ${filterControls(cases, active, pricing)}
    <p id="queueResultsSummary" class="summary" aria-live="polite"></p>
    <p id="queueAnnouncement" class="sr" aria-live="polite"></p>
    <div id="queueLeadBody">${groupBody(lead, 'queueLeadTitle')}</div>
  </section><div id="queueOtherCards">${rest.map((group, i) => queueSection(group, i + 1)).join('')}</div>`;
}

// Mengembalikan { update(cases) }: daftar diganti di tempat, kata kunci dan filter yang sedang aktif tetap.
export function mountQueueFilters(ctx, app, cases, pricing) {
  const search = $('#queueSearch', app);
  const leadBody = $('#queueLeadBody', app);
  const otherCards = $('#queueOtherCards', app);
  const summary = $('#queueResultsSummary', app);
  const chipGroup = $('.queue-filter-chips', app);
  const chips = () => [...chipGroup.querySelectorAll('[data-status]')];
  let status = normalizeQueueFilter(ctx.query.status);
  let timer = null;
  let serialized = JSON.stringify(cases);

  const draw = (query = search.value) => {
    const filtered = filterQueue(cases, query, status);
    const groups = groupedCases(filtered);
    summary.textContent = `Menampilkan ${filtered.length} dari ${cases.length} kasus.`;
    chips().forEach(chip => chip.setAttribute('aria-pressed', String(chip.dataset.status === status)));
    leadBody.innerHTML = groups.length ? groupBody(groups[0], 'queueLeadTitle') : queueEmpty();
    otherCards.innerHTML = groups.slice(1).map((group, i) => queueSection(group, i + 1)).join('');
    const clear = $('#queueClear', leadBody);
    if (clear) clear.addEventListener('click', () => {
      clearTimeout(timer);
      status = 'all';
      search.value = '';
      history.pushState(null, '', queueHash('', status));
      draw('');
      search.focus();
    });
    bindThumbFallback(app);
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
  chipGroup.addEventListener('click', e => {
    const chip = e.target.closest('[data-status]');
    if (!chip) return;
    clearTimeout(timer);
    status = normalizeQueueFilter(chip.dataset.status);
    updateHash(search.value, false);
    draw();
  });
  ctx.onCleanup(() => clearTimeout(timer));
  draw();
  return {
    update(next, newIDs = []) {
      const nextJSON = JSON.stringify(next);
      if (nextJSON === serialized && newIDs.length === 0) return false;
      const activeElement = globalThis.document?.activeElement;
      const focusedStatus = activeElement && chips().find(chip => chip === activeElement)?.dataset.status;
      const focusedCase = activeElement?.dataset?.caseId;
      const chipScroll = chipGroup.scrollLeft;
      cases = next;
      serialized = nextJSON;
      chipGroup.innerHTML = chipButtons(cases, status);
      chipGroup.scrollLeft = chipScroll;
      if (focusedStatus) (chips().find(chip => chip.dataset.status === focusedStatus) || chips().find(chip => chip.dataset.status === status))?.focus();
      const intro = $('.intro p', app);
      if (intro) intro.innerHTML = introSummary(cases);
      draw();
      if (focusedCase) [...app.querySelectorAll('.row[data-case-id]')].find(row => row.dataset.caseId === focusedCase)?.focus({ preventScroll: true });
      announceNewReturns(app, newIDs.length);
      highlightNewRows(app, newIDs);
      return true;
    }
  };
}

// Prioritaskan yang membutuhkan tindakan seller; kasus aktif tetap berada setelahnya.
function introSummary(cases) {
  const need = cases.filter(c => c.status === 'needs_decision');
  const failed = cases.filter(c => c.status === 'check_failed');
  const unchecked = cases.filter(c => c.status === 'not_checked');
  const quota = cases.filter(c => c.status === 'checking' && c.quota_blocked);
  const checking = cases.filter(c => c.status === 'checking' && !c.quota_blocked);
  const proc = cases.filter(c => PROCESSING.includes(c.status));
  return need.length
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
  app.classList.add('qpage');
  ctx.onCleanup(() => app.classList.remove('qpage'));

  let view = null;
  let displayed = cases;
  const mountList = (next, newIDs = []) => {
    app.innerHTML = `${band()}<div class="content"><div class="intro"><h1>Antrean retur</h1><p>${introSummary(next)}</p></div>
      <div id="queueResults">${queueCards(groupedCases(next), next, normalizeQueueFilter(ctx.query.status), pricing)}</div></div>`;
    view = mountQueueFilters(ctx, app, next, pricing);
    bindThumbFallback(app);
    announceNewReturns(app, newIDs.length);
    highlightNewRows(app, newIDs);
  };
  const mountEmpty = () => {
    app.innerHTML = `${band()}<div class="content"><div class="intro"><h1>Antrean retur</h1>
      <p>Belum ada retur. Retur baru dari marketplace akan muncul di sini.</p></div>
      <p id="queueAnnouncement" class="sr" aria-live="polite"></p>
      ${stateBlock({
        icon: 'inbox', title: 'Belum ada retur',
        text: `Retur baru akan muncul di sini begitu pembeli mengajukannya${ctx.store.session?.telegram?.connected ? ', dan kamu juga dapat notifikasi di Telegram' : ''}. Sambil menunggu, unggah video packing supaya buktinya siap kalau nanti dibutuhkan.`,
        actions: '<a class="btn pri" href="#/unggah">Unggah video packing</a>'
      })}</div>`;
  };
  if (cases.length) mountList(cases); else mountEmpty();

  const refresh = async () => {
    const fresh = await ctx.api.listCases();
    if (!ctx.isCurrent() || document.hidden) return;
    ctx.netOk();
    if (JSON.stringify(fresh) === JSON.stringify(displayed)) return;
    const oldIDs = new Set(displayed.map(c => c.id));
    const newIDs = fresh.filter(c => !oldIDs.has(c.id)).map(c => c.id);
    setCases(fresh);
    if (document.documentElement.classList.contains('ob-open')) return;
    if (!view && fresh.length) mountList(fresh, newIDs);
    else if (view) view.update(fresh, newIDs);
    displayed = fresh;
  };
  startQueueUpdates(ctx, refresh);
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

function announceNewReturns(app, count) {
  const live = $('#queueAnnouncement', app);
  if (live && count) live.textContent = `${count} retur baru masuk`;
}

function highlightNewRows(app, ids) {
  if (!ids.length) return;
  const wanted = new Set(ids);
  app.querySelectorAll('.row[data-case-id]').forEach(row => {
    if (!wanted.has(row.dataset.caseId)) return;
    row.classList.add('row--new');
    setTimeout(() => row.classList.remove('row--new'), 2000);
  });
}

// SSE and five-second polling share one serialized refresh path.
let unwatchQueue = null;
let watchedCaseID = '';
function stopWatching() {
  if (unwatchQueue) unwatchQueue();
  unwatchQueue = null;
  watchedCaseID = '';
}

export function watchChecking(ctx, refresh) {
  const next = store.cases.filter(c => c.status === 'checking' && !c.quota_blocked).sort(byDeadline)[0];
  const id = next && ctx.api.watchCase && ctx.api.mode === 'http' ? next.id : '';
  if (id === watchedCaseID) return;
  stopWatching();
  if (!id) return;
  watchedCaseID = id;
  unwatchQueue = ctx.api.watchCase(id, { done: refresh, failed: refresh, error: () => {} });
}

export function startQueueUpdates(ctx, refresh) {
  let interval = null;
  let busy = false;
  let queued = false;
  let stopped = false;
  const stop = () => {
    if (stopped) return;
    stopped = true;
    clearInterval(interval);
    interval = null;
    stopWatching();
    document.removeEventListener('visibilitychange', visibilityChanged);
  };
  const run = async () => {
    if (stopped || !ctx.isCurrent() || document.hidden) return;
    if (busy) { queued = true; return; }
    busy = true;
    do {
      queued = false;
      try {
        await refresh();
        if (!stopped && ctx.isCurrent() && !document.hidden) watchChecking(ctx, run);
      } catch (e) {
        if (ctx.isCurrent() && ctx.handleError(e)) stop();
      }
    } while (queued && !stopped && ctx.isCurrent() && !document.hidden);
    busy = false;
  };
  const visibilityChanged = () => {
    if (document.hidden) {
      clearInterval(interval);
      interval = null;
      stopWatching();
      return;
    }
    if (!stopped) {
      void run();
      if (interval === null) interval = setInterval(run, 5000);
    }
  };
  document.addEventListener('visibilitychange', visibilityChanged);
  if (!document.hidden) interval = setInterval(run, 5000);
  watchChecking(ctx, run);
  ctx.onCleanup(stop);
  return run;
}
