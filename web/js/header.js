import { $, I, brand, modal, toast } from './ui.js';
import { store, needsAttention, setSession } from './store.js';
import { api } from './api.js';
import { install } from './install.js';
import { startOnboarding } from './onboarding.js';
import { PRODUCT_NAME } from './brand.js';

export function mountHeader() {
  $('#hdr').innerHTML = `<div class="in">
    ${brand()}
    <nav class="nav" aria-label="Menu utama">
      <a href="#/antrean" data-nav="q"><span class="nav-ic">${I('inbox')}</span><span class="long">Antrean retur</span><span class="short">Antrean</span> <span class="cnt" id="navCnt" hidden></span></a>
      <a href="#/unggah" data-nav="u"><span class="nav-ic">${I('upload')}</span><span class="long">Unggah packing</span><span class="short">Unggah</span><span class="soon" id="navUplSoon" hidden>Segera</span></a>
      <a href="#/riwayat" data-nav="h"><span class="nav-ic">${I('history')}</span>Riwayat<span class="soon" id="navHistSoon" hidden>Segera</span></a>
    </nav>
    <div class="right">
      <a class="tg" id="hTg" hidden></a>
      <button type="button" class="instBtn" id="navInst" aria-label="Pasang di HP" title="Pasang di HP">${I('phone')}<span class="instLbl">Pasang di HP</span></button>
      <div class="menu">
        <button class="me" id="meBtn" aria-haspopup="menu" aria-expanded="false" aria-controls="pop"></button>
        <div class="pop" id="pop" role="menu" hidden>
          <div class="who"><b id="popName"></b><small id="popMail"></small></div>
          <a href="#/hubungkan" role="menuitem">${I('store')}Toko terhubung<span class="sub" id="popShop"></span></a>
          <a href="#/harga" role="menuitem">${I('tag')}Lihat harga</a>
          <a href="#/telegram" id="popTgItem" role="menuitem">${I('send')}Notifikasi Telegram<span class="sub" id="popTg"></span></a>
          <a href="#/uji-kasus" id="popTestCase" role="menuitem" hidden>${I('upload')}Buat kasus uji</a>
          <button type="button" id="popGuide" role="menuitem">${I('eye')}Lihat panduan</button>
          <button type="button" id="popOut" role="menuitem">${I('logout')}Keluar</button>
        </div>
      </div>
    </div></div>`;

  const pop = $('#pop'), me = $('#meBtn');
  const close = () => { pop.hidden = true; me.setAttribute('aria-expanded', 'false'); };
  me.addEventListener('click', e => { e.stopPropagation(); pop.hidden = !pop.hidden; me.setAttribute('aria-expanded', String(!pop.hidden)); });
  document.addEventListener('click', e => { if (!pop.hidden && !pop.contains(e.target)) close(); });
  document.addEventListener('keydown', e => { if (e.key === 'Escape' && !pop.hidden) { close(); me.focus(); } });
  pop.addEventListener('click', e => { if (e.target.closest('a')) close(); });

  $('#popGuide').addEventListener('click', () => { close(); startOnboarding({ reset: true }); });
  $('#navInst').addEventListener('click', () => install.prompt());
  $('#popOut').addEventListener('click', async () => {
    close();
    const ok = await modal({
      title: `Keluar dari ${PRODUCT_NAME}?`,
      body: `<p>Retur yang sedang diproses tetap berjalan di marketplace. ${store.session?.telegram?.connected ? 'Notifikasi Telegram tetap dikirim selama tokomu terhubung.' : ''}</p>`,
      actions: [{ label: 'Batal', value: false }, { label: 'Keluar', kind: 'pri', value: true }]
    });
    if (!ok) return;
    try { await api.logout(); } catch (e) { /* tetap keluar di sisi antarmuka */ }
    setSession(null);
    location.hash = '#/masuk';
    toast('Kamu sudah keluar.', 'info');
  });
}

// updateHeader jalan tiap 30 detik dan tiap store berubah: tulis ke DOM hanya kalau isinya berubah.
const setText = (el, v) => { v = String(v); if (el.textContent !== v) el.textContent = v; };
const setHtml = (el, h) => { if (el._html !== h) { el.innerHTML = h; el._html = h; } };

export function updateHeader(path = '') {
  const s = store.session;
  if (!s) return;
  setText($('#meBtn'), s.user.initials);
  $('#meBtn').setAttribute('aria-label', `Akun ${s.user.name}`);
  setText($('#popName'), s.user.name);
  setText($('#popMail'), s.user.email);
  setText($('#popShop'), s.shop.connected ? 'Shopee' : 'Belum');
  const tg = $('#hTg');
  const tgDis = (store.caps || {}).telegram === false;
  if (tgDis) {
    // Telegram belum aktif: tampilkan item tapi tidak bisa diklik.
    tg.hidden = false;
    tg.removeAttribute('href');
    tg.setAttribute('aria-disabled', 'true');
    tg.className = 'tg off';
    setHtml(tg, `${I('send')}<span class="tg__label">Hubungkan Telegram</span><span class="soon">Segera</span>`);
  } else {
    tg.hidden = false;
    tg.setAttribute('href', '#/telegram');
    tg.removeAttribute('aria-disabled');
    tg.className = 'tg' + (s.telegram.connected ? '' : ' off');
    setHtml(tg, s.telegram.connected ? '<span class="dot"></span><span class="tg__label">Notifikasi Telegram aktif</span>' : `${I('send')}<span class="tg__label">Hubungkan Telegram</span>`);
  }

  // Telegram menu item
  const tgItem = $('#popTgItem');
  if (tgItem) {
    if (tgDis) {
      tgItem.setAttribute('aria-disabled', 'true');
      setText($('#popTg'), 'Segera');
    } else {
      tgItem.removeAttribute('aria-disabled');
      setText($('#popTg'), s.telegram.connected ? 'Aktif' : 'Belum');
    }
  }

  const testCase = $('#popTestCase');
  if (testCase) testCase.hidden = (store.caps || {}).test_cases !== true;

  // Nav items: upload & history
  const uplDis = (store.caps || {}).upload === false;
  const histDis = (store.caps || {}).history === false;
  const setNavDis = (sel, disabled) => {
    const el = document.querySelector(sel);
    if (!el) return;
    if (disabled) { el.setAttribute('aria-disabled', 'true'); el.setAttribute('tabindex', '-1'); }
    else { el.removeAttribute('aria-disabled'); el.removeAttribute('tabindex'); }
  };
  setNavDis('.nav a[data-nav="u"]', uplDis);
  setNavDis('.nav a[data-nav="h"]', histDis);
  const navUplSoon = $('#navUplSoon');
  const navHistSoon = $('#navHistSoon');
  if (navUplSoon) navUplSoon.hidden = !uplDis;
  if (navHistSoon) navHistSoon.hidden = !histDis;

  document.querySelectorAll('.nav a').forEach(a => a.removeAttribute('aria-current'));
  const key = path.startsWith('/kasus') || path === '/antrean' ? 'q' : path === '/unggah' ? 'u' : path === '/riwayat' ? 'h' : '';
  const cur = key && document.querySelector(`.nav a[data-nav="${key}"]`);
  if (cur) cur.setAttribute('aria-current', 'page');

  // Di HP, halaman kasus memakai bagian bawah layar untuk persetujuan, jadi navigasi bawah disembunyikan.
  document.body.classList.toggle('no-tabs', path.startsWith('/kasus'));

  const cases = store.cases;
  const n = needsAttention(cases).length;
  const cnt = $('#navCnt');
  cnt.hidden = !n;
  setText(cnt, n);
  cnt.setAttribute('aria-label', `${n} kasus perlu perhatian`);
}
