import { PRODUCT_NAME } from './brand.js';
import { ApiError } from './errors.js';
// Helper tampilan: escaping, format, ikon, toast, modal, blok status.

export const $ = (s, root = document) => root.querySelector(s);
export const $$ = (s, root = document) => [...root.querySelectorAll(s)];

// Semua teks dari server wajib lewat esc() sebelum masuk innerHTML.
export const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
export const rp = n => 'Rp' + Math.round(n || 0).toLocaleString('id-ID');

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
export function fmtDate(iso, withTime = true) {
  if (!iso) return '';
  const d = new Date(iso);
  const s = `${d.getDate()} ${MONTHS[d.getMonth()]}`;
  return withTime ? `${s}, ${String(d.getHours()).padStart(2, '0')}.${String(d.getMinutes()).padStart(2, '0')}` : s;
}

// Sisa waktu respons. kritis < 2 jam, dekat < 12 jam.
export function timeLeft(iso, now = Date.now()) {
  if (!iso) return null;
  const ms = Date.parse(iso) - now;
  if (ms <= 0) return { short: 'Habis', long: 'Waktu habis', level: 'kritis', over: true };
  const min = Math.floor(ms / 60000), h = Math.floor(min / 60), m = min % 60, d = Math.floor(h / 24);
  const level = ms < 2 * 3600e3 ? 'kritis' : ms < 12 * 3600e3 ? 'dekat' : 'normal';
  if (d >= 1) return h % 24 ? { short: `${d} h ${h % 24} j`, long: `${d} hari ${h % 24} jam`, level } : { short: `${d} hari`, long: `${d} hari`, level };
  if (h >= 1) return { short: `${h} j ${String(m).padStart(2, '0')} m`, long: `${h} jam ${m} menit`, level };
  return { short: `${m} m`, long: `${m} menit`, level };
}

export const mmss = s => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;

export function countdown(iso, now = Date.now()) {
  return mmss(Math.floor(Math.max(0, Date.parse(iso) - now) / 1000));
}

const ICONS = {
  check: '<path d="M20 6 9 17l-5-5"/>',
  x: '<path d="M18 6 6 18M6 6l12 12"/>',
  user: '<circle cx="12" cy="7" r="4"/><path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/>',
  minus: '<path d="M5 12h14"/>',
  back: '<path d="m12 19-7-7 7-7M19 12H5"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  video: '<path d="m16 13 5.2 3.5a.5.5 0 0 0 .8-.4V7.9a.5.5 0 0 0-.8-.4L16 11"/><rect x="2" y="6" width="14" height="12" rx="2"/>',
  videoOff: '<path d="M10.66 6H14a2 2 0 0 1 2 2v2.5l5.25-3.5a.5.5 0 0 1 .75.4v9.2"/><path d="M16 16a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h2"/><path d="m2 2 20 20"/>',
  alert: '<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3M12 9v4M12 17h.01"/>',
  info: '<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>',
  circleAlert: '<circle cx="12" cy="12" r="10"/><path d="M12 8v4M12 16h.01"/>',
  timer: '<circle cx="12" cy="13" r="8"/><path d="M12 9v4l2 2"/><path d="M9 2h6"/>',
  lock: '<rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
  refresh: '<path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/><path d="M3 21v-5h5"/>',
  wifiOff: '<path d="M12 20h.01"/><path d="M8.5 16.43a5 5 0 0 1 7 0"/><path d="M2 8.82a15 15 0 0 1 4.17-2.65"/><path d="M10.66 5c4.01-.36 8.14.9 11.34 3.76"/><path d="M16.85 11.25a10 10 0 0 1 2.22 1.68"/><path d="M5 13a10 10 0 0 1 5.24-2.76"/><path d="m2 2 20 20"/>',
  store: '<path d="M3 9l1.5-5h15L21 9"/><path d="M4 9v11h16V9"/><path d="M9 20v-6h6v6"/>',
  tag: '<path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.828 8.828a2 2 0 0 0 2.828 0l7.172-7.172a2 2 0 0 0 0-2.828V4a2 2 0 0 0-2-2z"/><path d="M7 7h.01"/>',
  phone: '<rect x="6" y="2" width="12" height="20" rx="2"/><path d="M11 18h2"/>',
  logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>',
  send: '<path d="M14.54 21.69a.5.5 0 0 0 .94-.03l6.5-19a.5.5 0 0 0-.64-.64l-19 6.5a.5.5 0 0 0-.03.94l7.93 3.18a2 2 0 0 1 1.11 1.11z"/><path d="m21.85 2.15-10.94 10.94"/>',
  history: '<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>',
  upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>',
  inbox: '<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>',
  search: '<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>',
  server: '<rect x="2" y="2" width="20" height="8" rx="2"/><rect x="2" y="14" width="20" height="8" rx="2"/><path d="M6 6h.01M6 18h.01"/>',
  bell: '<path d="M10.27 21a2 2 0 0 0 3.46 0"/><path d="M3.26 15.33A1 1 0 0 0 4 17h16a1 1 0 0 0 .74-1.67C19.41 13.96 18 12.5 18 8A6 6 0 0 0 6 8c0 4.5-1.41 5.96-2.74 7.33"/>',
  eye: '<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/>',
  loader: '<path d="M21 12a9 9 0 1 1-6.219-8.56"/>',
  external: '<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>'
};
export const I = (k, cls = '') => `<svg class="i ${cls}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[k] || ''}</svg>`;

// Logo jam (wordmark), sama persis dengan web/icon.svg dan example/antrean-example.html.
export const CLOCK = `<svg viewBox="0 0 32 32" aria-hidden="true"><rect width="32" height="32" rx="8" fill="#1C1B18"/><circle cx="16" cy="16" r="9" fill="none" stroke="#FFFFFF" stroke-width="2.2"/><path d="M16 10v6l4 2.5" fill="none" stroke="#FBBC04" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
export const TAPE_TAGLINE = 'cek dulu, baru jawab retur';
export const brandTape = (className, repeats = 5, animated = false) => {
  const pair = `<span class="brand-tape__brand">${PRODUCT_NAME}</span><span class="brand-tape__line">${TAPE_TAGLINE}</span>`;
  const text = animated ? pair.repeat(repeats) + pair.repeat(repeats) : pair.repeat(repeats);
  return `<div class="brand-tape ${className}" aria-hidden="true"><div class="brand-tape__run">${text}</div></div>`;
};
export const brand = (href = '#/antrean') => `<a class="brand" href="${href}" aria-label="${PRODUCT_NAME}, ke antrean retur">${CLOCK}<b>${PRODUCT_NAME}</b></a>`;

// Maskot dekoratif (web/assets/mascot/). name: "left" | "right"; size = lebar & tinggi tampil dalam px.
export const mascot = (name, size, eager = false) =>
  `<img class="mascot" src="/assets/mascot/mascot-${name}.webp" srcset="/assets/mascot/mascot-${name}-320.webp 320w, /assets/mascot/mascot-${name}.webp 640w" sizes="${size}px" width="${size}" height="${size}" alt=""${eager ? '' : ' loading="lazy"'}>`;

export const STATUS = {
  not_checked: ['Belum dicek', 'b-yel'],
  checking: ['Sedang dicek', 'b-blue'],
  check_failed: ['Pemeriksaan gagal', 'b-red'],
  needs_decision: ['Perlu keputusanmu', 'b-yel'],
  waiting_buyer: ['Menunggu balasan pembeli', 'b-yel'],
  awaiting_buyer: ['Menunggu balasan pembeli', 'b-yel'],
  appeal_in_progress: ['Banding diproses', 'b-blue'],
  done: ['Selesai', 'b-grn']
};
export const badge = status => {
  const s = STATUS[status] || [status, ''];
  return `<span class="badge ${s[1]}">${esc(s[0])}</span>`;
};

// ---------- blok status (kosong, gagal, tidak ditemukan) ----------
export function stateBlock({ icon = 'info', tone = '', title, text = '', actions = '', code = '' }) {
  return `<div class="state ${tone}" role="${tone === 'err' ? 'alert' : 'status'}">
    <span class="state-ic">${I(icon)}</span>
    <h2>${esc(title)}</h2>
    ${text ? `<p>${esc(text)}</p>` : ''}
    ${actions ? `<div class="acts">${actions}</div>` : ''}
    ${code ? `<p class="state-code mono">${esc(code)}</p>` : ''}
  </div>`;
}

export function errorText(err) {
  if (!err) return { title: 'Belum bisa dimuat', text: 'Coba lagi sebentar lagi.' };
  // Error bukan dari API (mis. TypeError JS): jangan bocorkan pesan teknis ke seller.
  if (!(err instanceof ApiError)) {
    console.error('Galat tak terduga:', err);
    return { title: 'Halaman ini belum bisa dimuat.', text: 'Coba muat ulang.' };
  }
  if (err.code === 'network') return { title: 'Koneksi terputus', text: `${PRODUCT_NAME} tidak bisa tersambung. Periksa internetmu, lalu coba lagi.` };
  if (err.code === 'rate_limited') return { title: 'Terlalu sering dicoba', text: err.message || 'Tunggu sebentar, lalu coba lagi.' };
  if (err.status === 501 || err.code === 'not_implemented') return { title: 'Bagian ini belum tersedia.', text: '' };
  if (err.status >= 500) return { title: 'Layanan sedang sibuk', text: 'Datamu tetap aman. Coba lagi dalam beberapa detik.' };
  return { title: 'Belum bisa dimuat', text: err.message || 'Coba lagi sebentar lagi.' };
}

export function loadError(err, retryId = 'retry') {
  const t = errorText(err);
  if (err && (err.status === 501 || err.code === 'not_implemented')) {
    // Belum dibuat di server: bukan galat sementara, jadi tanpa "Coba lagi".
    return stateBlock({
      icon: 'info', title: t.title, text: t.text,
      actions: '<a class="btn pri" href="#/antrean">Ke antrean retur</a>',
      code: `Kode: ${err.code || 'not_implemented'} (${err.status || 501})`
    });
  }
  return stateBlock({
    icon: err && err.code === 'network' ? 'wifiOff' : 'server', tone: 'err', title: t.title, text: t.text,
    actions: `<button class="btn pri" id="${retryId}">Coba lagi</button>`,
    code: err && err.code ? `Kode: ${err.code}${err.status ? ' (' + err.status + ')' : ''}` : ''
  });
}

// ---------- toast ----------
export function toast(message, tone = 'ok', ms = 4200) {
  const root = $('#toasts');
  if (!root) return;
  const el = document.createElement('div');
  el.className = `toast ${tone}`;
  el.innerHTML = `${I(tone === 'err' ? 'circleAlert' : tone === 'info' ? 'info' : 'check')}<span></span>`;
  el.querySelector('span').textContent = message;
  root.appendChild(el);
  setTimeout(() => { el.classList.add('out'); setTimeout(() => el.remove(), 250); }, ms);
}

// ---------- modal ----------
let modalClose = null;
export function modal({ title, body = '', actions = [], dismissable = true, tone = '' }) {
  closeModal();
  const root = $('#modal-root');
  const prev = document.activeElement;
  root.innerHTML = `<div class="modal-back" data-back></div>
    <div class="modal ${tone}" role="dialog" aria-modal="true" aria-labelledby="mTitle" aria-describedby="mBody">
      <h2 id="mTitle"></h2><div id="mBody" class="modal-body"></div>
      <div class="acts modal-acts"></div></div>`;
  $('#mTitle', root).textContent = title;
  $('#mBody', root).innerHTML = body;
  const acts = $('.modal-acts', root);
  return new Promise(resolve => {
    const done = v => { closeModal(); resolve(v); };
    actions.forEach(a => {
      const b = document.createElement('button');
      b.className = 'btn ' + (a.kind || '');
      b.textContent = a.label;
      b.addEventListener('click', () => done(a.value));
      acts.appendChild(b);
    });
    const onKey = e => {
      if (e.key === 'Escape' && dismissable) done(null);
      if (e.key === 'Tab') {
        const f = $$('button, a[href], input', $('.modal', root));
        if (!f.length) return;
        const first = f[0], last = f[f.length - 1];
        if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
        else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      }
    };
    document.addEventListener('keydown', onKey);
    $('[data-back]', root).addEventListener('click', () => dismissable && done(null));
    root.hidden = false;
    document.body.classList.add('modal-open');
    modalClose = () => {
      document.removeEventListener('keydown', onKey);
      root.hidden = true; root.innerHTML = '';
      document.body.classList.remove('modal-open');
      if (prev && prev.focus) prev.focus();
    };
    const firstBtn = $$('.modal-acts button', root);
    (firstBtn[firstBtn.length - 1] || $('.modal', root)).focus();
  });
}
export function closeModal() { if (modalClose) { const f = modalClose; modalClose = null; f(); } }

// ---------- kerangka saat memuat ----------
export const skeletonQueue = () => `<div class="qmax" aria-busy="true" aria-label="Memuat antrean">
  <div class="sk sk-h1"></div><div class="sk sk-line" style="width:40%"></div>
  <div class="sk sk-grp"></div><div class="sk sk-hero"></div>
  <div class="sk sk-grp"></div><div class="sk sk-rows"></div></div>`;
export const skeletonCase = () => `<div class="content" aria-busy="true" aria-label="Memuat kasus">
  <div class="sk sk-line" style="width:120px"></div><div class="sk sk-h1" style="width:55%"></div><div class="sk sk-line" style="width:70%"></div>
  <div class="grid" style="margin-top:8px"><div class="card"><div class="sk sk-desk"></div></div><div class="card" style="padding:20px"><div class="sk sk-verdict"></div><div class="sk sk-rows" style="margin-top:32px"></div></div></div></div>`;
