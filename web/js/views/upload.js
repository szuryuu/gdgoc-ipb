import { $, $$, esc, I, errorText } from '../ui.js';

const MAX = 100 * 1024 * 1024;
const TYPES = ['video/mp4', 'video/quicktime'];

export async function render(ctx, app) {
  let file = null;
  let selected = null;
  let orders = [];
  let activeIndex = -1;
  let searchTimer = null;
  let requestNo = 0;
  let duration = null;
  let durationRequest = 0;
  const order0 = String(ctx.query.order || '').trim().toUpperCase();

  app.innerHTML = `<div class="up"><h1>Unggah video packing</h1>
    <p>Rekam dari barang terlihat sampai kardus tersegel, lalu sambungkan ke nomor pesanan. Kalau nanti ada retur, video ini langsung jadi bukti.</p>
    <form id="upForm" novalidate>
      <div class="fld"><label for="ord">Pesanan</label>
        <div class="order-combobox">
          <input type="text" id="ord" value="${esc(order0)}" autocomplete="off" autocapitalize="characters" spellcheck="false"
            placeholder="Cari nomor pesanan atau nama barang" role="combobox" aria-autocomplete="list" aria-controls="orderList"
            aria-expanded="false" aria-activedescendant="" aria-describedby="ordMsg orderState">
          <div id="orderList" class="order-list" role="listbox" aria-label="Pilihan pesanan" hidden></div>
        </div>
        <small id="ordMsg" class="fmsg"></small>
        <div id="orderState" aria-live="polite"></div>
      </div>
      <div class="fld"><span id="fileLbl">Video packing</span>
        <div class="drop-wrap">
          <label class="drop" for="file" id="drop"><span class="drop-icon">${I('video')}</span><b id="fname">Pilih atau rekam video</b><span class="drop-meta" id="dropMeta">MP4 atau MOV, maksimal 100 MB</span>
            <input type="file" accept="video/mp4,video/quicktime" capture="environment" id="file" aria-labelledby="fileLbl" aria-describedby="fileMsg"></label>
          <button type="button" class="linkbtn drop-change" id="dropChange" hidden>Ganti</button>
        </div>
        <small id="fileMsg" class="fmsg"></small>
        ${ctx.api.dev ? '<button type="button" class="linkbtn" id="devFile">Pakai video contoh (simulasi)</button>' : ''}
      </div>
      <div class="prog" id="prog" hidden><div class="bar"><i id="progBar"></i></div><span id="progTxt" aria-live="polite"></span></div>
      <button class="btn pri" id="save" type="submit">Simpan video</button>
    </form>
    <div id="res" aria-live="polite"></div></div>`;

  const ord = $('#ord'), orderList = $('#orderList'), fileIn = $('#file'), drop = $('#drop'), dropChange = $('#dropChange'), save = $('#save');

  function setMsg(id, text) {
    const el = $('#' + id);
    el.textContent = text || '';
    el.className = 'fmsg' + (text ? ' err' : '');
    const input = id === 'ordMsg' ? ord : fileIn;
    input.setAttribute('aria-invalid', String(!!text));
    if (id === 'fileMsg') drop.classList.toggle('bad', !!text);
  }

  function formatShipTime(iso) {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return '';
    return date.toLocaleDateString('id-ID', { day: 'numeric', month: 'short', year: 'numeric' });
  }

  function setActive(index) {
    const options = $$('[role="option"]', orderList);
    activeIndex = Math.max(-1, Math.min(index, options.length - 1));
    options.forEach((option, i) => option.setAttribute('aria-selected', String(i === activeIndex)));
    ord.setAttribute('aria-activedescendant', activeIndex >= 0 ? options[activeIndex].id : '');
    if (activeIndex >= 0) options[activeIndex].scrollIntoView({ block: 'nearest' });
  }

  function openList() {
    orderList.hidden = false;
    ord.setAttribute('aria-expanded', 'true');
  }

  function closeList() {
    orderList.hidden = true;
    ord.setAttribute('aria-expanded', 'false');
    setActive(-1);
  }

  function updateSelectionState() {
    const notices = [];
    if (selected && selected.case_id) {
      notices.push(`<div class="order-notice info">${I('alert')}<span>Pesanan ini punya kasus <span class="mono">${esc(selected.case_id)}</span>. Setelah disimpan, kasus itu diperiksa ulang dan memakai 1 pemeriksaan.</span></div>`);
    }
    if (selected && selected.decision_sent) {
      notices.push(`<div class="order-notice blocked">${I('circleAlert')}<span>Keputusan untuk pesanan ini sudah dikirim ke marketplace.</span></div>`);
    }
    $('#orderState').innerHTML = notices.join('');
    save.disabled = !!(selected && selected.decision_sent);
    save.textContent = selected && selected.has_packing ? 'Ganti video' : 'Simpan video';
  }

  function renderOptions(open = true) {
    if (!orders.length) {
      orderList.innerHTML = '<div class="order-empty" role="status">Tidak ada pesanan yang cocok.</div>';
    } else {
      orderList.innerHTML = orders.map((order, i) => `<div id="order-option-${i}" class="order-option" role="option" aria-selected="false" data-order-index="${i}">
        <span class="order-option-main"><span class="order-option-sn mono">${esc(order.order_sn)}</span><span class="order-option-name">${esc(order.item_name)}</span></span>
        <span class="order-option-meta">${esc(formatShipTime(order.ship_time))}</span>
        ${order.has_packing ? '<span class="badge b-blue order-option-badge">Ada video</span>' : ''}
      </div>`).join('');
    }
    if (open) openList();
    setActive(-1);
  }

  function choose(order) {
    selected = order;
    ord.value = order.order_sn;
    setMsg('ordMsg', '');
    closeList();
    updateSelectionState();
    setTimeout(() => { if (selected === order) closeList(); }, 0);
  }

  async function searchOrders(query, open = true, limit = 20) {
    const current = ++requestNo;
    orderList.setAttribute('aria-busy', 'true');
    try {
      const result = await ctx.api.listOrders(query, limit);
      if (current !== requestNo) return;
      orders = result || [];
      renderOptions(open);
      if (!query && order0 && !selected) {
        const prefill = orders.find(order => order.order_sn.toUpperCase() === order0);
        if (prefill) choose(prefill);
        else setMsg('ordMsg', 'Pesanan dari halaman kasus tidak ditemukan di tokomu.');
      }
    } catch (err) {
      if (current !== requestNo) return;
      if (ctx.handleError(err)) return;
      orderList.hidden = true;
      setMsg('ordMsg', errorText(err).text);
    } finally {
      if (current === requestNo) orderList.removeAttribute('aria-busy');
    }
  }

  function scheduleSearch() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => searchOrders(ord.value.trim()), 150);
  }

  function formatDuration(seconds) {
    const total = Math.max(1, Math.round(seconds));
    return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
  }

  function renderDrop() {
    const valid = !!file && !$('#fileMsg').textContent;
    $('#fname').textContent = valid ? 'Video dipilih' : 'Pilih atau rekam video';
    $('#dropMeta').textContent = valid ? (duration ? `Durasi ${formatDuration(duration)}` : 'Durasi belum terbaca') : 'MP4 atau MOV, maksimal 100 MB';
    drop.classList.toggle('has', valid);
    dropChange.hidden = !valid;
  }

  function readDuration(f) {
    const request = ++durationRequest;
    const video = document.createElement('video');
    const url = URL.createObjectURL(f);
    video.preload = 'metadata';
    video.onloadedmetadata = () => {
      if (request !== durationRequest || file !== f) { URL.revokeObjectURL(url); return; }
      duration = Number.isFinite(video.duration) && video.duration > 0 ? video.duration : null;
      URL.revokeObjectURL(url);
      renderDrop();
    };
    video.onerror = () => { URL.revokeObjectURL(url); if (request === durationRequest) renderDrop(); };
    video.src = url;
  }

  function pick(f) {
    file = f || null;
    duration = null;
    ++durationRequest;
    if (!file) {
      setMsg('fileMsg', '');
      renderDrop();
      return;
    }
    if (!TYPES.includes(file.type)) setMsg('fileMsg', 'Format video harus MP4 atau MOV.');
    else if (file.size > MAX) setMsg('fileMsg', `Ukuran video ${(file.size / 1048576).toFixed(0)} MB. Maksimal 100 MB, coba rekam lebih pendek.`);
    else setMsg('fileMsg', '');
    renderDrop();
    if (!$('#fileMsg').textContent) readDuration(file);
  }

  fileIn.addEventListener('change', e => pick(e.target.files[0]));
  ['dragover', 'dragenter'].forEach(ev => drop.addEventListener(ev, e => { e.preventDefault(); drop.classList.add('over'); }));
  ['dragleave', 'drop'].forEach(ev => drop.addEventListener(ev, e => { e.preventDefault(); drop.classList.remove('over'); }));
  drop.addEventListener('drop', e => pick(e.dataTransfer.files[0]));
  ord.addEventListener('mousedown', () => { if (orders.length && orderList.hidden) renderOptions(true); });
  ord.addEventListener('input', () => {
    selected = null;
    updateSelectionState();
    setMsg('ordMsg', '');
    scheduleSearch();
  });
  ord.addEventListener('keydown', e => {
    const options = $$('[role="option"]', orderList);
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (orderList.hidden) openList();
      setActive(activeIndex < options.length - 1 ? activeIndex + 1 : 0);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (orderList.hidden) openList();
      setActive(activeIndex > 0 ? activeIndex - 1 : options.length - 1);
    } else if (e.key === 'Enter' && !orderList.hidden && activeIndex >= 0) {
      e.preventDefault();
      choose(orders[activeIndex]);
    } else if (e.key === 'Escape') {
      closeList();
    }
  });
  orderList.addEventListener('mousedown', e => e.preventDefault());
  orderList.addEventListener('click', e => {
    e.preventDefault();
    e.stopPropagation();
    const option = e.target.closest('[role="option"]');
    if (option) choose(orders[Number(option.dataset.orderIndex)]);
  });
  const onDocumentClick = e => { if (!app.contains(e.target)) closeList(); };
  document.addEventListener('click', onDocumentClick);
  ctx.onCleanup(() => { clearTimeout(searchTimer); document.removeEventListener('click', onDocumentClick); });

  dropChange.addEventListener('click', () => { fileIn.value = ''; fileIn.click(); });
  const devFile = $('#devFile');
  if (devFile) devFile.addEventListener('click', () => pick(new File([new Uint8Array(2048)], 'packing-contoh.mp4', { type: 'video/mp4' })));

  $('#upForm').addEventListener('submit', async e => {
    e.preventDefault();
    let bad = false;
    if (!selected) { setMsg('ordMsg', 'Pilih pesanan dari daftar.'); bad = true; }
    else if (selected.decision_sent) bad = true;
    else setMsg('ordMsg', '');
    if (!file) { setMsg('fileMsg', 'Pilih video packing dulu.'); bad = true; }
    else if ($('#fileMsg').textContent) bad = true;
    if (bad) { (ord.getAttribute('aria-invalid') === 'true' ? ord : fileIn).focus(); return; }

    save.disabled = true; save.setAttribute('aria-busy', 'true'); save.textContent = 'Mengunggah…';
    ord.disabled = true; fileIn.disabled = true;
    $('#prog').hidden = false; $('#res').innerHTML = '';
    const setP = p => { $('#progBar').style.width = Math.round(p * 100) + '%'; $('#progTxt').textContent = `${Math.round(p * 100)}% terunggah`; };
    setP(0);
    try {
      const r = await ctx.api.upload({ order_sn: selected.order_sn, file }, setP);
      ctx.netOk();
      $('#prog').hidden = true;
      $('#res').innerHTML = r.matched
        ? `<div class="res ok">${I('check')}<div><b>Tersimpan.</b> Video tersambung ke pesanan <span class="mono">${esc(r.order_sn)}</span>.
            ${r.case_id ? `Kasus <span class="mono">${esc(r.case_id)}</span> akan diperiksa ulang dengan video ini. <a href="#/kasus/${esc(r.case_id)}">Buka kasus</a>` : 'Kalau nanti ada retur, video ini langsung dipakai sebagai bukti.'}</div></div>`
        : `<div class="res info">${I('info')}<div><b>Tersimpan, tapi pesanannya belum ditemukan.</b> Nomor <span class="mono">${esc(r.order_sn)}</span> belum ada di data tokomu. Video akan disambungkan otomatis begitu pesanannya muncul. Kalau nomornya salah ketik, unggah ulang dengan nomor yang benar.</div></div>`;
      pick(null); fileIn.value = ''; selected = null; ord.value = ''; orders = []; updateSelectionState(); closeList();
    } catch (err) {
      if (ctx.handleError(err)) return;
      $('#prog').hidden = true;
      if (err.code === 'file_too_large' || err.code === 'unsupported_media') setMsg('fileMsg', err.message);
      else if (err.code === 'invalid_input') setMsg(err.field === 'file' ? 'fileMsg' : 'ordMsg', err.message);
      else {
        const t = errorText(err);
        $('#res').innerHTML = `<div class="res err" role="alert">${I('circleAlert')}<div><b>Video belum tersimpan.</b> ${esc(t.text)}</div></div>`;
      }
    } finally {
      if (ctx.isCurrent()) {
        save.removeAttribute('aria-busy');
        ord.disabled = false; fileIn.disabled = false;
        updateSelectionState();
      }
    }
  });

  await searchOrders('', false, order0 ? 100 : 20);
}
