import { $, esc, I, brand, timeLeft, modal, toast } from './ui.js';
import { store, needsDecision, mostUrgent, setSession } from './store.js';
import { api } from './api.js';
import { install } from './install.js';
import { PRODUCT_NAME } from './brand.js';

export function mountHeader() {
  $('#hdr').innerHTML = `<div class="in">
    ${brand()}
    <span class="store" id="hStore" hidden></span>
    <nav class="nav" aria-label="Menu utama">
      <a href="#/antrean" data-nav="q"><span class="long">Antrean retur</span><span class="short">Antrean</span> <span class="cnt" id="navCnt" hidden></span></a>
      <a href="#/unggah" data-nav="u"><span class="long">Unggah packing</span><span class="short">Unggah</span></a>
      <a href="#/riwayat" data-nav="h">Riwayat</a>
    </nav>
    <div class="right">
      <a class="alert" id="alert" hidden>${I('timer')}<span class="t"><b id="alertT"></b><small id="alertS"></small></span></a>
      <a class="tg" id="hTg" href="#/telegram" hidden></a>
      <div class="menu">
        <button class="me" id="meBtn" aria-haspopup="menu" aria-expanded="false" aria-controls="pop"></button>
        <div class="pop" id="pop" role="menu" hidden>
          <div class="who"><b id="popName"></b><small id="popMail"></small></div>
          <a href="#/hubungkan" role="menuitem">${I('store')}Toko terhubung<span class="sub" id="popShop"></span></a>
          <a href="#/telegram" role="menuitem">${I('bell')}Notifikasi Telegram<span class="sub" id="popTg"></span></a>
          <button type="button" id="popInst" role="menuitem">${I('phone')}Pasang di HP</button>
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
  $('#popInst').addEventListener('click', () => { close(); install.prompt(); });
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

export function updateHeader(path = '') {
  const s = store.session;
  const hStore = $('#hStore');
  if (!hStore) return;
  if (s) {
    hStore.hidden = false;
    hStore.innerHTML = `<i>${esc(s.shop.initials)}</i>${esc(s.shop.name)}${s.shop.demo ? '<span class="tag">Toko contoh</span>' : ''}`;
    $('#meBtn').textContent = s.user.initials;
    $('#meBtn').setAttribute('aria-label', `Akun ${s.user.name}`);
    $('#popName').textContent = s.user.name;
    $('#popMail').textContent = s.user.email;
    $('#popShop').textContent = s.shop.connected ? 'Shopee' : 'Belum';
    $('#popTg').textContent = s.telegram.connected ? 'Aktif' : 'Belum';
    const tg = $('#hTg');
    tg.hidden = false;
    tg.className = 'tg' + (s.telegram.connected ? '' : ' off');
    tg.innerHTML = s.telegram.connected ? '<span class="dot"></span>Notifikasi Telegram aktif' : `${I('bell')}Hubungkan Telegram`;
  }

  document.querySelectorAll('.nav a').forEach(a => a.removeAttribute('aria-current'));
  const key = path.startsWith('/kasus') || path === '/antrean' ? 'q' : path === '/unggah' ? 'u' : path === '/riwayat' ? 'h' : '';
  const cur = key && document.querySelector(`.nav a[data-nav="${key}"]`);
  if (cur) cur.setAttribute('aria-current', 'page');

  const cases = store.cases;
  const n = needsDecision(cases).length;
  const cnt = $('#navCnt');
  cnt.hidden = !n;
  cnt.textContent = n;
  cnt.setAttribute('aria-label', `${n} menunggu keputusan`);

  const a = $('#alert');
  const urg = mostUrgent(cases);
  const onIt = urg && (path === '/antrean' || path === `/kasus/${urg.id}`);
  a.hidden = !urg || onIt;
  if (urg && !onIt) {
    const t = timeLeft(urg.deadline_at);
    a.href = `#/kasus/${urg.id}`;
    $('#alertT').textContent = t.over ? 'Waktu menjawab sudah habis' : `Sisa ${t.long} untuk menjawab`;
    $('#alertS').textContent = `Retur ${urg.item.name}`;
    a.title = 'Kalau waktunya habis, retur otomatis disetujui dan uang kembali penuh ke pembeli.';
    a.setAttribute('aria-label', `${$('#alertT').textContent}, retur ${urg.item.name}. Buka kasus.`);
  }
}
