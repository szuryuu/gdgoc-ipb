import { $, esc, rp, I, timeLeft, fmtDate, STATUS, stateBlock, loadError, skeletonQueue, toast, brandTape } from '../ui.js';
import { setCases, store, byDeadline } from '../store.js';
import { install } from '../install.js';
import { PRODUCT_NAME } from '../brand.js';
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
  return `<a class="row" href="#/kasus/${esc(c.id)}">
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
  return `<h2 id="${id}">${title} <span class="count">${list.length}</span></h2>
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
  return `<section id="queueLead" class="queue-card queue-card--lead" aria-label="Daftar retur">
    ${filterControls(cases, active, pricing)}
    <p id="queueResultsSummary" class="summary" aria-live="polite"></p>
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
    update(next) {
      cases = next;
      chipGroup.innerHTML = chipButtons(cases, status);
      const intro = $('.intro p', app);
      if (intro) intro.innerHTML = introSummary(cases);
      draw();
    }
  };
}

function installCard() {
  if (install.dismissed) return '';
  return `<div class="inst" id="inst"><span class="ic">${I('phone')}</span>
    <div><b>Pasang ${PRODUCT_NAME} di HP</b><small>Buka antrean retur langsung dari layar utama, tanpa mencari tab browser.</small></div>
    <div class="acts"><button class="btn pri" id="instGo">Pasang</button><button class="btn" id="instNo">Nanti</button></div></div>`;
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

  if (!cases.length) {
    app.innerHTML = `${band()}<div class="content"><div class="intro"><h1>Antrean retur</h1>
      <p>Belum ada retur. Retur baru dari marketplace akan muncul di sini.</p></div>
      ${stateBlock({
        icon: 'inbox', title: 'Belum ada retur',
        text: 'Retur baru akan muncul di sini begitu pembeli mengajukannya, dan kamu juga dapat notifikasi di Telegram. Sambil menunggu, unggah video packing supaya buktinya siap kalau nanti dibutuhkan.',
        actions: '<a class="btn pri" href="#/unggah">Unggah video packing</a>'
      })}</div>`;
    return;
  }

  const summary = introSummary(cases);
  const active = normalizeQueueFilter(ctx.query.status);
  app.innerHTML = `${band()}<div class="content"><div class="intro"><h1>Antrean retur</h1><p>${summary}</p></div>
    <div id="queueResults">${queueCards(groupedCases(cases), cases, active, pricing)}</div>${installCard()}</div>`;
  const view = mountQueueFilters(ctx, app, cases, pricing);
  bindThumbFallback(app);
  bindInstall();
  ctx.onCleanup(stopWatching);   // tutup aliran saat pindah halaman
  watchChecking(ctx, view);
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
// Begitu kasus itu selesai, daftar diganti di tempat (tanpa render ulang halaman, kata kunci dan filter tetap)
// lalu aliran berpindah ke kasus checking berikutnya.
let unwatchQueue = null;
function stopWatching() {
  if (unwatchQueue) { unwatchQueue(); unwatchQueue = null; }
}
export function watchChecking(ctx, view) {
  stopWatching();
  const next = store.cases.filter(c => c.status === 'checking' && !c.quota_blocked).sort(byDeadline)[0];
  if (!next || !ctx.api.watchCase || ctx.api.mode !== 'http') return;
  const refresh = async () => {
    if (!ctx.isCurrent()) return;
    try {
      const fresh = await ctx.api.listCases();
      if (!ctx.isCurrent()) return;
      setCases(fresh);
      view.update(fresh);
      watchChecking(ctx, view);
    } catch (e) {
      if (ctx.isCurrent()) toast('Pembaruan otomatis terputus. Muat ulang halaman untuk hasil terbaru.', 'err');
    }
  };
  unwatchQueue = ctx.api.watchCase(next.id, {
    done: refresh,
    failed: refresh,
    error: () => { if (ctx.isCurrent()) toast('Pembaruan otomatis terputus. Muat ulang halaman untuk hasil terbaru.', 'err'); }
  });
}

function bindInstall() {
  const go = $('#instGo');
  if (!go) return;
  go.addEventListener('click', async () => { if (await install.prompt()) $('#inst').remove(); });
  $('#instNo').addEventListener('click', () => { install.dismiss(); $('#inst').remove(); });
}
