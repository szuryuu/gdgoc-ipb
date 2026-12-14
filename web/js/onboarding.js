// Panduan sorotan (onboarding): scrim gelap berlubang + kartu penjelasan.
// Tampil sekali setelah masuk ke #/antrean, bisa diputar ulang dari menu akun.
// Hanya menggeser tampilan: tidak membuka panel, tidak mengubah data, tidak mengirim apa pun.
import { $, $$, mascot } from './ui.js';
import { api } from './api.js';
import { store, needsDecision, setCases } from './store.js';
import { PRODUCT_NAME } from './brand.js';

const LS = 'onboarding:v1:';
const PAD = 8;      // ruang ekstra di sekeliling lubang sorotan
const GAP = 12;     // jarak kartu ke lubang
const MARGIN = 16;  // jarak minimum kartu ke tepi layar
const WAIT = 4000;  // batas menunggu elemen muncul (ms)

const sleep = ms => new Promise(r => setTimeout(r, ms));
// Ulangi predikat sampai menghasilkan true/false (bukan null/undefined) atau waktu habis → null.
async function until(fn, ms = WAIT) {
  const t0 = performance.now();
  for (;;) {
    const v = fn();
    if (v !== null && v !== undefined) return v;
    if (performance.now() - t0 >= ms) return null;
    await sleep(80);
  }
}

const userKey = () => (store.session && store.session.user ? LS + store.session.user.email : '');
function seen() {
  const k = userKey();
  try { return !!(k && localStorage.getItem(k)); } catch (e) { return false; }
}
function markSeen() {
  const k = userKey();
  try { if (k) localStorage.setItem(k, '1'); } catch (e) { /* penyimpanan tidak tersedia: panduan tampil lagi lain kali */ }
}

// Maskot dekoratif dari ui.js (assets/mascot/): hanya di kartu pembuka/penutup, tidak berbicara.
const MASCOT_SIZE = 320;

// Tanda hubung U+2011 (non-breaking): "packing-mu" tidak boleh patah baris di tanda hubungnya,
// dan teks tetap bisa disalin apa adanya.
const NBH = '\u2011';

const byDeadline = (a, b) => Date.parse(a.deadline_at || '9999') - Date.parse(b.deadline_at || '9999');
const MOBILE = () => matchMedia('(max-width:640px)').matches;
const clamp = (v, min, max) => Math.min(Math.max(v, min), max);
// Antrean selesai dirender (bukan kerangka memuat atau halaman lain yang memakai .qmax, mis. kondisi).
const queueReady = () => !!$('#app .hero, #app .rows, #app .calm, #app .state');

// ---- langkah ----
// before: navigasi dan menunggu halaman (false = lewati langkah). target: elemen yang disorot;
// beberapa elemen digabung jadi satu lubang. Tanpa target = kartu besar di tengah layar.
const STEPS = [
  {
    title: 'Retur dicek, kamu yang memutuskan.',
    body: `${PRODUCT_NAME} membandingkan bukti pembeli dengan video packing${NBH}mu, lalu menyiapkan saran. Tidak ada yang dikirim ke Shopee sebelum kamu setuju.`,
    mascot: 'left',
    before: async () => {
      if (!/^#\/antrean/.test(location.hash)) location.hash = '#/antrean';
      await until(() => (queueReady() ? true : null), 8000);
      return true;
    }
  },
  {
    title: 'Yang perlu kamu putuskan',
    body: 'Retur diurutkan dari batas waktu terdekat. Jawab sebelum waktunya habis, karena retur yang tidak dijawab otomatis disetujui.',
    target: () => {
      const app = $('#app');
      const hero = $('.hero', app);
      const grp = $$('.grp', app).find(g => g.textContent.includes('Perlu keputusanmu'));
      const rows = grp && grp.nextElementSibling && grp.nextElementSibling.classList.contains('rows') ? grp.nextElementSibling : null;
      const els = [hero, rows].filter(Boolean);
      if (els.length) return els;
      return $$('#app .calm, #app .state').filter(el => el.isConnected).slice(0, 1);
    }
  },
  {
    title: 'Yang mendesak ada di sini',
    body: 'Angka merah artinya ada retur yang batas waktunya kurang dari 2 jam.',
    target: () => [$('#bellBtn')].filter(Boolean)
  },
  {
    title: 'Bukti dan saran',
    needsCase: true,
    body: 'Lihat temuan dari video packing, lengkap dengan detiknya, dan rugi tiap pilihan dalam rupiah.',
    before: async () => {
      let cases = store.cases;
      try { cases = await api.listCases(); setCases(cases); } catch (e) { /* pakai ringkasan yang ada */ }
      const need = needsDecision(cases).sort(byDeadline);
      if (!need.length) return false;   // tidak ada yang menunggu keputusan: langkah 4–6 dilewati
      location.hash = `#/kasus/${need[0].id}`;
      return await until(() => {
        if ($('#app .g-bukti')) return true;
        if ($('#app .state')) return false;   // halaman kasus gagal dimuat
        return null;
      }, 6000);
    },
    target: () => {
      const els = $$('#app .g-bukti, #app .g-putusan').filter(el => el.isConnected);
      return els.length ? els : null;
    }
  },
  {
    title: 'Semua langkahnya tercatat',
    needsCase: true,
    body: 'Kamu bisa membuka setiap langkah untuk melihat apa yang diperiksa dan dikirim.',
    target: () => [$('#prosesMount .proses')].filter(Boolean)
  },
  {
    title: 'Keputusan tetap di tanganmu',
    needsCase: true,
    dock: true,
    body: 'Periksa ringkasannya, lalu setujui atau batalkan. Persetujuan berlaku 30 menit.',
    target: () => until(() => {
      const d = $('#dock');
      if (d && !d.classList.contains('hide')) {
        const box = $('#dockBox');
        if (box && box.querySelector('.btn')) return box;
        return null;   // panel tampil tapi tombol belum siap (masih menyiapkan)
      }
      if (!$('#app .g-bukti')) return false;   // bukan halaman kasus: panel tidak akan muncul
      return null;
    })
  },
  {
    title: 'Rekam video packing',
    capability: 'upload',   // lewati kalau fitur upload belum aktif
    body: 'Sambungkan video packing ke nomor pesanan. Kalau nanti ada retur, video ini jadi bukti.',
    before: async () => {
      location.hash = '#/antrean';
      await until(() => (queueReady() ? true : null), 8000);
      return true;
    },
    target: () => [document.querySelector('.nav a[data-nav="u"]')].filter(Boolean)
  },
  {
    title: 'Siap.',
    body: 'Kamu bisa membuka panduan ini lagi dari menu akun.',
    mascot: 'right'
  }
];

// ---- keadaan ----
let running = false, busy = false;
let overlay = null, maskEl = null, cardEl = null, liveEl = null, scrimEl = null;
let plan = [], i = 0, currentEls = [];
let prevFocus = null, onKey = null, onResize = null, onScroll = null, onTouchMove = null, raf = 0;
let startScrollY = 0, startHash = '';

function headerOffset() {
  let h = 0;
  const hdr = $('#hdr');
  if (hdr && !hdr.hidden) h = hdr.offsetHeight;
  const net = $('#net');
  if (net && !net.hidden) h += net.offsetHeight;
  return h;
}

// Satu lubang = kotak gabungan semua target + PAD. Tidak dipangkas ke layar: svg yang memotong.
function holesFrom(rects) {
  if (!rects.length) return [];
  const h = {
    left: Math.min(...rects.map(r => r.left)) - PAD,
    top: Math.min(...rects.map(r => r.top)) - PAD,
    right: Math.max(...rects.map(r => r.right)) + PAD,
    bottom: Math.max(...rects.map(r => r.bottom)) + PAD
  };
  h.width = h.right - h.left;
  h.height = h.bottom - h.top;
  return h.width > 0 && h.height > 0 ? [h] : [];
}

function drawHoles(rects) {
  maskEl.innerHTML = `<rect fill="#fff" width="${innerWidth}" height="${innerHeight}"/>` +
    holesFrom(rects).map(h =>
      `<rect x="${h.left}" y="${h.top}" width="${h.width}" height="${h.height}" rx="8" fill="#000"/>`).join('');
}

function setPos(x, y) {
  cardEl.style.left = x + 'px';
  cardEl.style.top = y + 'px';
  cardEl.style.right = '';
  cardEl.style.bottom = '';
}

// Tutup panel lonceng, menu akun, dan dropdown lain; onboarding memakai fokus penuh.
function closePopovers() {
  $$('[role="menu"]').forEach(m => { m.hidden = true; });
  $$('[aria-haspopup="menu"]').forEach(b => b.setAttribute('aria-expanded', 'false'));
}

// Panel persetujuan tampil hanya di langkah Keputusan; dropdown ditutup di tiap langkah.
function syncChrome(st) {
  closePopovers();
  document.documentElement.classList.toggle('ob-dock', !!st.dock);
}

function placeCard(rects) {
  const cw = cardEl.offsetWidth, ch = cardEl.offsetHeight;
  const vw = innerWidth, vh = innerHeight;
  const cx = x => clamp(x, MARGIN, Math.max(MARGIN, vw - cw - MARGIN));
  const cy = y => clamp(y, MARGIN, Math.max(MARGIN, vh - ch - MARGIN));
  const sheet = MOBILE();

  if (!rects.length) {   // kartu besar di tengah (pembuka/penutup)
    cardEl.classList.toggle('ob-sheet', false);
    setPos(cx((vw - cw) / 2), cy((vh - ch) / 2));
    return;
  }
  const h = holesFrom(rects)[0];
  if (sheet) {
    cardEl.classList.toggle('ob-sheet', true);
    cardEl.style.left = '12px';
    cardEl.style.right = '12px';
    const sheetTop = vh - ch - 12;
    if (h.bottom > sheetTop - GAP && h.height < sheetTop - MARGIN) {
      // Lubang kecil yang ketutup lembar bawah: kartu di atas lubang supaya sorotan tetap terlihat.
      cardEl.style.bottom = 'auto';
      cardEl.style.top = cy(h.top - ch - GAP) + 'px';
    } else {
      cardEl.style.top = 'auto';
      cardEl.style.bottom = '12px';
    }
    return;
  }
  cardEl.classList.toggle('ob-sheet', false);
  const cand = [
    [h.right + GAP, h.top],          // kanan
    [h.left - cw - GAP, h.top],      // kiri
    [h.left, h.bottom + GAP],        // bawah
    [h.left, h.top - ch - GAP]       // atas
  ].map(([x, y]) => {
    x = cx(x); y = cy(y);
    const ox = Math.max(0, Math.min(x + cw, h.right) - Math.max(x, h.left));
    const oy = Math.max(0, Math.min(y + ch, h.bottom) - Math.max(y, h.top));
    return { x, y, ov: ox * oy };
  });
  const best = cand.reduce((a, b) => (b.ov < a.ov ? b : a));
  // Lubang raksasa (mis. dua kolom bukti+saran): semua sisi menutup target, kartu di tengah.
  const giant = h.height > vh * 0.8;
  setPos(giant ? cx((vw - cw) / 2) : best.x, giant ? cy((vh - ch) / 2) : best.y);
}

function reposition() {
  if (!running) return;
  const els = currentEls.filter(el => el.isConnected);
  const rects = els.map(el => el.getBoundingClientRect());
  drawHoles(rects);
  placeCard(rects);
}

// Kunci gulir pengguna; onboarding sendiri tetap bisa menggulir secara terprogram (window.scrollTo).
function lockScroll() {
  const de = document.documentElement;
  const sbw = innerWidth - de.clientWidth;   // kompensasi scrollbar yang hilang
  if (sbw > 0) de.style.paddingRight = sbw + 'px';
  de.classList.add('ob-open');
}
function unlockScroll() {
  const de = document.documentElement;
  de.classList.remove('ob-open');
  de.style.paddingRight = '';
}

// Gulir target ke tampilan dengan memperhitungkan header lengket (dan lembar bawah di HP).
// Selalu behavior instant: posisi final langsung dipakai menghitung lubang, dan tidak ada
// animasi gulir untuk yang memilih prefers-reduced-motion.
function reveal(els) {
  if (!els.length) return;
  if (els.every(el => getComputedStyle(el).position === 'fixed')) return;   // panel menempel (mis. persetujuan)
  const rects = els.map(el => el.getBoundingClientRect());
  const top = Math.min(...rects.map(r => r.top));
  const bottom = Math.max(...rects.map(r => r.bottom));
  const off = headerOffset() + 12;
  const scrollTo = y => window.scrollTo(0, Math.max(0, y));
  if (top >= off && bottom <= innerHeight - 12) return;   // sudah terlihat semua

  if (MOBILE() && bottom - top <= innerHeight - off - 12) {
    // Sejajarkan dasar lubang di atas lembar bawah supaya sorotan tidak ketutup kartu.
    const sheetTop = innerHeight - cardEl.offsetHeight - 12;
    if (bottom > sheetTop - GAP) { scrollTo(bottom + window.scrollY - sheetTop + GAP); return; }
  }
  scrollTo(top + window.scrollY - off);   // sejajarkan puncak lubang di bawah header
}

function skip() { finish(); }
// Satu transisi per waktu: tombol/panah yang ditekan saat navigasi berjalan diabaikan.
async function step(delta) {
  if (busy) return;
  busy = true;
  try {
    if (delta > 0) { if (i + 1 >= plan.length) return finish(); i++; }
    else if (i > 0) i--;
    else return;
    await show();
  } finally { busy = false; }
}
const next = () => step(1);
const back = () => step(-1);

function finish() {
  markSeen();
  teardown();
}

async function drawCard(st) {
  const media = st.mascot;
  cardEl.classList.toggle('ob-big', !!media);
  cardEl.innerHTML = `${media ? `<div class="ob-media">${mascot(st.mascot, MASCOT_SIZE, true)}</div>` : ''}
    <div class="ob-scroll"><p class="ob-step" id="obStep"></p>
    <h2 id="obTitle"></h2>
    <p class="ob-body" id="obBody"></p></div>
    <div class="ob-acts">
      <button type="button" class="btn sm" id="obSkip">Lewati</button>
      <span class="ob-nav">
        <button type="button" class="btn sm" id="obBack">Kembali</button>
        <button type="button" class="btn pri sm" id="obNext">Lanjut</button>
      </span>
    </div>`;
  $('#obStep', cardEl).textContent = `${i + 1} dari ${plan.length}`;
  $('#obTitle', cardEl).textContent = st.title;
  $('#obBody', cardEl).textContent = st.body;
  $('#obBack', cardEl).hidden = i === 0;
  $('#obNext', cardEl).textContent = i === plan.length - 1 ? 'Mulai' : 'Lanjut';
  $('#obSkip', cardEl).addEventListener('click', skip);
  $('#obBack', cardEl).addEventListener('click', back);
  $('#obNext', cardEl).addEventListener('click', next);
}

async function show() {
  if (!running) return;
  if (i >= plan.length) return finish();
  const st = plan[i];
  await drawCard(st);   // kartu langsung tampil; lubang menyusul begitu target siap
  if (st.before) {
    const ok = await st.before();
    if (!running) return;
    if (ok === false) { plan.splice(i, 1); return show(); }
  }
  syncChrome(st);
  let els = [];
  if (st.target) {
    const res = await st.target();
    if (!running) return;
    els = (Array.isArray(res) ? res : res ? [res] : []).filter(el => el && el.isConnected);
    if (!els.length) { plan.splice(i, 1); return show(); }
  }
  currentEls = els;
  reveal(els);
  reposition();
  liveEl.textContent = `Langkah ${i + 1} dari ${plan.length}: ${st.title}`;
  const nxt = $('#obNext', cardEl);
  if (nxt) nxt.focus();
}

function teardown() {
  if (!running) return;
  running = false;
  document.removeEventListener('keydown', onKey);
  removeEventListener('resize', onResize);
  removeEventListener('scroll', onScroll);
  if (scrimEl) scrimEl.removeEventListener('touchmove', onTouchMove);
  if (raf) { cancelAnimationFrame(raf); raf = 0; }
  if (overlay) overlay.remove();
  overlay = null;
  unlockScroll();
  document.documentElement.classList.remove('ob-dock');
  // Kembalikan posisi gulir; kalau onboarding berpindah halaman, halaman barunya mulai dari atas.
  window.scrollTo(0, location.hash === startHash ? startScrollY : 0);
  if (prevFocus && prevFocus.focus) prevFocus.focus();
}

// Ada kasus yang menunggu keputusan? Dipakai untuk menghitung penanda langkah sejak awal.
async function hasCaseToDecide() {
  try {
    const cases = await api.listCases();
    setCases(cases);
    return needsDecision(cases).length > 0;
  } catch (e) {
    return needsDecision(store.cases || []).length > 0;
  }
}

export async function startOnboarding({ reset = false } = {}) {
  if (running) return;
  if (!reset && seen()) return;
  const uid = userKey();
  if (!uid) return;   // belum masuk
  running = true;
  plan = STEPS.slice();
  // Buang langkah yang fiturnya belum aktif.
  const caps = store.caps || {};
  plan = plan.filter(s => !s.capability || caps[s.capability] !== false);
  i = 0;
  currentEls = [];
  prevFocus = document.activeElement;
  startScrollY = window.scrollY;
  startHash = location.hash;
  closePopovers();
  lockScroll();
  // Kalau tidak ada yang menunggu keputusan, langkah kasus (4–6) tidak pernah tampil:
  // buang sejak awal supaya penanda langkah benar dari langkah pertama.
  if (!(await hasCaseToDecide())) plan = plan.filter(s => !s.needsCase);
  if (!running) return;

  overlay = document.createElement('div');
  overlay.className = 'ob';
  overlay.innerHTML = `<div class="ob-scrim" aria-hidden="true"><svg>
      <defs><mask id="obMask" maskUnits="userSpaceOnUse"><rect fill="#fff"/></mask></defs>
      <rect width="100%" height="100%" mask="url(#obMask)"/>
    </svg></div>
    <div class="ob-card" role="dialog" aria-modal="true" aria-labelledby="obTitle" aria-describedby="obBody"></div>
    <div class="sr" aria-live="polite" id="obLive"></div>`;
  document.body.appendChild(overlay);
  maskEl = overlay.querySelector('#obMask');
  cardEl = $('.ob-card', overlay);
  liveEl = $('#obLive', overlay);
  scrimEl = $('.ob-scrim', overlay);

  onKey = e => {
    if (e.key === 'Escape') { e.preventDefault(); finish(); return; }
    if (e.key === 'Tab') {
      const f = $$('button:not([hidden])', cardEl);
      if (!f.length) return;
      const first = f[0], last = f[f.length - 1];
      if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
      else if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
      else if (!cardEl.contains(document.activeElement)) { e.preventDefault(); first.focus(); }
      return;
    }
    if (e.key === 'ArrowRight') { e.preventDefault(); next(); return; }
    if (e.key === 'ArrowLeft') { e.preventDefault(); back(); return; }
    // Tombol penggulir halaman tidak boleh menggulir apa pun selama panduan terbuka.
    if (['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End'].includes(e.key)) { e.preventDefault(); return; }
    if (e.key === ' ' && (!(e.target instanceof Element) || !e.target.closest('button, input, select, textarea, a'))) {
      e.preventDefault();   // spasi di luar tombol = penggulir halaman
    }
  };
  onResize = () => reposition();
  onScroll = () => {
    if (!raf) raf = requestAnimationFrame(() => { raf = 0; reposition(); });
  };
  // Sentuhan di scrim tidak boleh menggulir halaman (iOS Safari mengabaikan overflow:hidden di html).
  onTouchMove = e => e.preventDefault();
  scrimEl.addEventListener('touchmove', onTouchMove, { passive: false });
  document.addEventListener('keydown', onKey);
  addEventListener('resize', onResize);
  addEventListener('scroll', onScroll, { passive: true });

  busy = true;
  try { await show(); } finally { busy = false; }
}

export function autoStartIfNeeded() {
  if (running || seen()) return;
  startOnboarding();
}
