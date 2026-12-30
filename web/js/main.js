import { api } from './api.js';
import { $, $$, timeLeft, modal, toast, closeModal, loadError, stateBlock } from './ui.js';
import { store, setSession, setCaps, subscribe } from './store.js';
import { mountHeader, updateHeader } from './header.js';
import * as queueView from './views/queue.js';
import * as caseView from './views/case.js';
import * as uploadView from './views/upload.js';
import * as testCaseView from './views/test-case.js';
import * as historyView from './views/history.js';
import * as loginView from './views/login.js';
import * as landingView from './views/landing.js';
import * as connectView from './views/connect.js';
import * as telegramView from './views/telegram.js';
import * as notFoundView from './views/notfound.js';
import * as pricingView from './views/pricing.js';
import { PRODUCT_NAME } from './brand.js';
import { autoStartIfNeeded } from './onboarding.js';

// Daftar kondisi uji hanya ada di mode fixture; produksi tidak mengunduhnya.
const conditionsView = api.mode === 'fixture' ? await import('./views/conditions.js') : null;

// layout: app = header + footer, focus = tanpa header (onboarding), auth = halaman masuk
// capability: nama fitur di store.caps; kalau false, tampilkan halaman "Segera hadir".
const ROUTES = [
  { re: /^\/$/, view: landingView, layout: 'landing', title: 'Pemeriksaan bukti retur otomatis dengan AI', public: true },
  { re: /^\/antrean$/, view: queueView, layout: 'app', title: 'Antrean retur' },
  { re: /^\/kasus\/([A-Za-z0-9-]+)$/, view: caseView, layout: 'app', title: 'Kasus' },
  { re: /^\/unggah$/, view: uploadView, layout: 'app', title: 'Unggah video packing', capability: 'upload' },
  { re: /^\/uji-kasus$/, view: testCaseView, layout: 'app', title: 'Buat kasus uji', capability: 'test_cases' },
  { re: /^\/riwayat$/, view: historyView, layout: 'app', title: 'Riwayat keputusan', capability: 'history' },
  { re: /^\/masuk$/, view: loginView, layout: 'auth', title: 'Masuk', public: true },
  { re: /^\/harga$/, view: pricingView, layout: 'app', title: 'Harga', public: true },
  { re: /^\/hubungkan$/, view: connectView, layout: 'focus', title: 'Hubungkan toko', allowUnconnected: true },
  { re: /^\/telegram$/, view: telegramView, layout: 'focus', title: 'Notifikasi Telegram', capability: 'telegram' },
  { re: /^\/kondisi$/, view: conditionsView, layout: 'app', title: 'Daftar kondisi antarmuka', public: true, fixtureOnly: true }
];

let cleanup = null;
let renderSeq = 0;
let sessionError = null;
let sessionModalOpen = false;

export function parseHash(hash = location.hash) {
  const source = hash || (location.pathname !== '/' ? location.pathname + location.search : '');
  let h = source.replace(/^#/, '');
  // alamat hash lama: #antrean, #kasus-r-01, #unggah
  if (h && !h.startsWith('/')) {
    const m = h.match(/^kasus-(.+)$/i);
    h = m ? `/kasus/${m[1].toUpperCase()}` : `/${h}`;
  }
  const [path, qs = ''] = h.split('?');
  return { path: path || '', query: Object.fromEntries(new URLSearchParams(qs)) };
}

function currentNavPath() {
  return !location.hash && location.pathname !== '/' ? '' : parseHash().path;
}

export const go = (path, replace = false) => {
  const target = '#' + path;
  if (replace) history.replaceState(null, '', target); else location.hash = target;
  if (replace || location.hash === target) route();
};

// Error yang ditangani di tingkat aplikasi. Mengembalikan true kalau tampilan tidak perlu menanganinya lagi.
export function handleError(err) {
  if (!err) return false;
  if (err.code === 'unauthenticated') { sessionExpired(); return true; }
  if (err.code === 'network') showNet(true);
  return false;
}

async function sessionExpired() {
  if (sessionModalOpen) return;
  sessionModalOpen = true;
  await modal({
    title: 'Sesi kamu berakhir',
    body: '<p>Demi keamanan, kamu perlu masuk lagi. Tidak ada aksi yang dikirim ke marketplace tanpa persetujuanmu.</p>',
    actions: [{ label: 'Masuk lagi', kind: 'pri', value: true }],
    dismissable: false
  });
  sessionModalOpen = false;
  setSession(null);
  go('/masuk?sesi=habis');
}

function showNet(on) {
  const n = $('#net');
  if (!n) return;
  n.hidden = !on;
  // Header lengket berhenti di bawah NetBanner: --net-h dipakai oleh .bar (top) dan scroll-padding-top.
  document.documentElement.style.setProperty('--net-h', on ? n.offsetHeight + 'px' : '0px');
}

async function loadSession() {
  sessionError = null;
  try { setSession(await api.session()); }
  catch (e) {
    setSession(null);
    if (e.code !== 'unauthenticated') { sessionError = e; handleError(e); }
  }
}

async function loadCaps() {
  try { setCaps(await api.capabilities()); }
  catch (e) { setCaps({}); }  // gagal: anggap semua fitur belum aktif
}

export async function route() {
  const seq = ++renderSeq;
  const appDiv = $('#app');
  if (cleanup) { try { cleanup(); } catch (e) { /* abaikan */ } cleanup = null; }
  appDiv.classList.remove('not-found-host');
  closeModal();

  const { path: rawPath, query } = parseHash();
  const path = rawPath || '/';

  // Client routes live in the hash; a direct server path is the not-found address even if it resembles a client route.
  const directPath = !location.hash && location.pathname !== '/';
  let r = directPath ? null : ROUTES.find(x => x.re.test(path));
  if (r && r.fixtureOnly && api.mode !== 'fixture') r = null;
  const params = r ? (path.match(r.re) || []).slice(1) : [];

  if (r && !r.public && !store.session) {
    if (sessionError) {
      setLayout('focus');
      $('#app').innerHTML = `<div class="cx">${loadError(sessionError, 'bootRetry')}</div>`;
      const boot = $('#bootRetry');
      if (boot) boot.addEventListener('click', async () => { await loadSession(); route(); });
      return;
    }
    return go('/masuk', true);
  }
  if (r && r.layout === 'app' && !r.public && store.session && !store.session.shop.connected) return go('/hubungkan', true);

  // Fitur belum aktif: tampilkan "Segera hadir" daripada halaman yang akan error.
  const caps = store.caps || {};
  if (r && r.capability && caps[r.capability] === false) {
    setLayout(store.session ? 'app' : 'focus');
    document.title = `Segera hadir · ${PRODUCT_NAME}`;
    updateHeader(path);
    appDiv.removeAttribute('aria-busy');
    appDiv.innerHTML = `<div class="cx">${stateBlock({
      icon: 'info',
      title: 'Segera hadir',
      actions: '<a class="btn pri" href="#/antrean">Kembali ke antrean</a>'
    })}</div>`;
    return;
  }

  const view = r ? r.view : notFoundView;
  appDiv.classList.toggle('not-found-host', !r);
  setLayout(r ? r.layout : (store.session ? 'app' : 'focus'));
  document.title = `${r ? r.title : 'Halaman tidak ditemukan'} · ${PRODUCT_NAME}`;
  updateHeader(r ? path : '');

  const ctx = {
    path, query, params, api, store, go, handleError, netOk: () => showNet(false),
    isCurrent: () => seq === renderSeq,
    onCleanup: fn => { const prev = cleanup; cleanup = () => { if (prev) prev(); fn(); }; }
  };
  try { scrollTo(0, 0); } catch (e) { /* jsdom */ }
  appDiv.removeAttribute('aria-busy');
  try {
    await view.render(ctx, appDiv);
  } catch (e) {
    if (seq !== renderSeq) return;
    if (handleError(e)) return;
    console.error(e);
    appDiv.innerHTML = `<div class="cx">${loadError(e, 'viewRetry')}</div>`;
    const retry = $('#viewRetry');
    if (retry) retry.addEventListener('click', route);
  }
  if (seq === renderSeq) {
    if (path === '/antrean') autoStartIfNeeded();
    const h1 = appDiv.querySelector('h1');
    if (h1 && document.activeElement === document.body) { h1.setAttribute('tabindex', '-1'); }
  }
}

function setLayout(layout) {
  document.body.dataset.layout = layout;
  $('#hdr').hidden = layout !== 'app' || !store.session;
}

function tick() {
  const now = Date.now();
  $$('[data-deadline]').forEach(el => {
    const t = timeLeft(el.dataset.deadline, now);
    if (!t) return;
    const v = el.querySelector('.v') || el;
    v.textContent = t.short;
    el.classList.remove('lv-kritis', 'lv-dekat', 'lv-normal');
    el.classList.add('lv-' + t.level);
  });
  updateHeader(currentNavPath());
}

async function boot() {
  mountHeader();
  subscribe(() => updateHeader(currentNavPath()));
  // Pemisah header muncul hanya saat halaman sudah digulir (sentinel, tanpa listener scroll).
  const tw = $('#topwatch');
  if (tw && 'IntersectionObserver' in window) {
    new IntersectionObserver(([e]) => $('#hdr').classList.toggle('scrolled', !e.isIntersecting)).observe(tw);
  }
  // Tinggi NetBanner bisa berubah (teks melipat), ikuti supaya header dan target gulir tidak tertutup.
  if ('ResizeObserver' in window) {
    new ResizeObserver(() => {
      const n = $('#net');
      if (n && !n.hidden) document.documentElement.style.setProperty('--net-h', n.offsetHeight + 'px');
    }).observe($('#net'));
  }
  $('#netRetry').addEventListener('click', () => { showNet(false); route(); });
  addEventListener('offline', () => showNet(true));
  addEventListener('online', () => { showNet(false); toast('Koneksi kembali.', 'info'); });
  if (!navigator.onLine) showNet(true);

  const foot = $('#footDev');
  if (foot && api.mode === 'fixture') foot.hidden = false;

  await Promise.all([loadSession(), loadCaps()]);
  addEventListener('hashchange', route);
  addEventListener('popstate', route);
  await route();
  setInterval(tick, 30000);

  if ('serviceWorker' in navigator && /^https?:$/.test(location.protocol) && api.mode !== 'fixture') {
    navigator.serviceWorker.register('/sw.js').catch(() => { /* pemasangan tetap opsional */ });
  }
}

boot();
