import { $, esc, I, brand, timeLeft, modal, toast } from './ui.js';
import { store, needsDecision, needsAttention, urgentCases, setSession } from './store.js';
import { api } from './api.js';
import { install } from './install.js';
import { startOnboarding } from './onboarding.js';
import { PRODUCT_NAME } from './brand.js';

export function mountHeader() {
  $('#hdr').innerHTML = `<div class="in">
    ${brand()}
    <nav class="nav" aria-label="Menu utama">
      <a href="#/antrean" data-nav="q"><span class="long">Antrean retur</span><span class="short">Antrean</span> <span class="cnt" id="navCnt" hidden></span></a>
      <a href="#/unggah" data-nav="u"><span class="long">Unggah packing</span><span class="short">Unggah</span><span class="soon" id="navUplSoon" hidden>Segera</span></a>
      <a href="#/riwayat" data-nav="h">Riwayat<span class="soon" id="navHistSoon" hidden>Segera</span></a>
      <button type="button" class="navInst" id="navInst" aria-label="Pasang di HP" title="Pasang di HP">${I('phone')}<span class="long">Pasang di HP</span><span class="short">Pasang</span></button>
    </nav>
    <div class="right">
      <a class="tg" id="hTg" hidden></a>
      <div class="bell">
        <button type="button" class="bellBtn" id="bellBtn" aria-haspopup="menu" aria-expanded="false" aria-controls="bellPop" aria-label="Notifikasi">${I('bell')}<span class="bellCnt" id="bellCnt" hidden></span></button>
        <div class="bellPop" id="bellPop" role="menu" hidden>
          <div class="bpHead">Perlu keputusanmu</div>
          <div class="bpList" id="bpList"></div>
          <a class="bpAll" href="#/antrean" role="menuitem">Lihat semua di antrean</a>
        </div>
      </div>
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

  const bp = $('#bellPop'), bb = $('#bellBtn');
  const closeBell = () => { bp.hidden = true; bb.setAttribute('aria-expanded', 'false'); };
  bb.addEventListener('click', e => { e.stopPropagation(); bp.hidden = !bp.hidden; bb.setAttribute('aria-expanded', String(!bp.hidden)); if (!bp.hidden) drawBell(); });
  document.addEventListener('click', e => { if (!bp.hidden && !bp.contains(e.target)) closeBell(); });
  document.addEventListener('keydown', e => { if (e.key === 'Escape' && !bp.hidden) { closeBell(); bb.focus(); } });
  bp.addEventListener('click', e => { if (e.target.closest('a')) closeBell(); });

  $('#popGuide').addEventListener('click', () => { close(); startOnboarding({ reset: true }); });
  $('#navInst').addEventListener('click', () => install.prompt());
  $('#popOut').addEventListener('click', async () => {
    close();
    const ok = await modal({
      title: `Keluar dari ${PRODUCT_NAME}?`,
      body: '<p>Retur yang sedang diproses tetap berjalan di marketplace. Notifikasi Telegram tetap dikirim selama tokomu terhubung.</p>',
      actions: [{ label: 'Batal', value: false }, { label: 'Keluar', kind: 'pri', value: true }]
    });
    if (!ok) return;
    try { await api.logout(); } catch (e) { /* tetap keluar di sisi antarmuka */ }
    setSession(null);
    location.hash = '#/masuk';
    toast('Kamu sudah keluar.', 'info');
  });
}

function drawBell() {
  const cases = store.cases || [];
  const need = needsDecision(cases).sort((a, b) => Date.parse(a.deadline_at) - Date.parse(b.deadline_at));
  const checking = cases.filter(c => c.status === 'checking' && !c.quota_blocked).length;
  const quota = cases.filter(c => c.status === 'checking' && c.quota_blocked).length;
  const unchecked = cases.filter(c => c.status === 'not_checked').length;
  const failed = cases.filter(c => c.status === 'check_failed').length;
  const waiting = [
    checking && `${checking} retur sedang dicek.`,
    quota && `${quota} retur menunggu kuota.`,
    unchecked && `${unchecked} retur belum dicek.`,
    failed && `${failed} pemeriksaan gagal.`
  ].filter(Boolean).join(' ');
  const rows = need.slice(0, 5).map(c => {
    const t = timeLeft(c.deadline_at);
    return `<a class="bpRow" href="#/kasus/${esc(c.id)}" role="menuitem">
      <span class="bpThumb">${c.thumb ? `<img src="${esc(c.thumb)}" alt="">` : ''}</span>
      <span class="bpTxt"><span class="bpName">${esc(c.item.name)}</span><span class="bpSaran">${esc(c.suggestion ? c.suggestion.label : '')}</span></span>
      <span class="bpTime${t && t.level === 'kritis' ? ' kritis' : ''}">sisa ${t ? t.short : '—'}</span>
    </a>`;
  }).join('');
  $('#bpList').innerHTML = rows || `<div class="bpEmpty">Belum ada yang perlu kamu putuskan.${waiting ? ` ${waiting}` : ''}</div>`;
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

  const cases = store.cases;
  const need = needsDecision(cases);
  const n = needsAttention(cases).length;
  const cnt = $('#navCnt');
  cnt.hidden = !n;
  setText(cnt, n);
  cnt.setAttribute('aria-label', `${n} kasus perlu perhatian`);

  const urg = urgentCases(cases).length;
  const bc = $('#bellCnt');
  bc.hidden = !n;
  setText(bc, n);
  bc.className = 'bellCnt ' + (urg ? 'b-red' : 'b-blue');
  $('#bellBtn').setAttribute('aria-label', n ? `Notifikasi, ${n} perlu keputusan${urg ? `, ${urg} mendesak` : ''}` : 'Notifikasi');
  if (!$('#bellPop').hidden) drawBell();   // ticker 30 dtk ikut menyegarkan sisa waktu di panel
}
