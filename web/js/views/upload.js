import { $, esc, I, errorText } from '../ui.js';

const MAX = 100 * 1024 * 1024;
const TYPES = ['video/mp4', 'video/quicktime'];
const ORDER_RE = /^[0-9A-Z]{10,20}$/;

export async function render(ctx, app) {
  let file = null;
  const order0 = (ctx.query.order || '').toUpperCase();

  app.innerHTML = `<div class="up"><h1>Unggah video packing</h1>
    <p>Rekam dari barang terlihat sampai kardus tersegel, lalu sambungkan ke nomor pesanan. Kalau nanti ada retur, video ini langsung jadi bukti.</p>
    <form id="upForm" novalidate>
      <label class="fld" for="ord"><span>Nomor pesanan</span>
        <input type="text" id="ord" value="${esc(order0)}" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="contoh: 261211KQ8M3T2B" aria-describedby="ordMsg">
        <small id="ordMsg" class="fmsg"></small></label>
      <div class="fld"><span id="fileLbl">Video packing</span>
        <label class="drop" for="file" id="drop">${I('video')}<b id="fname">Pilih atau rekam video</b><span>MP4 atau MOV, maksimal 100 MB</span>
          <input type="file" accept="video/mp4,video/quicktime" capture="environment" id="file" aria-labelledby="fileLbl" aria-describedby="fileMsg"></label>
        <small id="fileMsg" class="fmsg"></small>
        ${ctx.api.dev ? '<button type="button" class="linkbtn" id="devFile">Pakai video contoh (simulasi)</button>' : ''}
      </div>
      <div class="prog" id="prog" hidden><div class="bar"><i id="progBar"></i></div><span id="progTxt" aria-live="polite"></span></div>
      <button class="btn pri" id="save" type="submit">Simpan video</button>
    </form>
    <div id="res" aria-live="polite"></div></div>`;

  const ord = $('#ord'), fileIn = $('#file'), drop = $('#drop');

  function setMsg(id, text) {
    const el = $('#' + id);
    el.textContent = text || '';
    el.className = 'fmsg' + (text ? ' err' : '');
    const input = id === 'ordMsg' ? ord : fileIn;
    input.setAttribute('aria-invalid', String(!!text));
    if (id === 'fileMsg') drop.classList.toggle('bad', !!text);
  }

  function pick(f) {
    file = f || null;
    $('#fname').textContent = file ? file.name : 'Pilih atau rekam video';
    drop.classList.toggle('has', !!file);
    if (!file) return;
    if (!TYPES.includes(file.type)) setMsg('fileMsg', 'Format video harus MP4 atau MOV.');
    else if (file.size > MAX) setMsg('fileMsg', `Ukuran video ${(file.size / 1048576).toFixed(0)} MB. Maksimal 100 MB, coba rekam lebih pendek.`);
    else setMsg('fileMsg', '');
  }

  fileIn.addEventListener('change', e => pick(e.target.files[0]));
  ['dragover', 'dragenter'].forEach(ev => drop.addEventListener(ev, e => { e.preventDefault(); drop.classList.add('over'); }));
  ['dragleave', 'drop'].forEach(ev => drop.addEventListener(ev, e => { e.preventDefault(); drop.classList.remove('over'); }));
  drop.addEventListener('drop', e => pick(e.dataTransfer.files[0]));
  ord.addEventListener('input', () => { ord.value = ord.value.toUpperCase().replace(/\s/g, ''); if (ord.getAttribute('aria-invalid') === 'true') setMsg('ordMsg', ''); });
  const devFile = $('#devFile');
  if (devFile) devFile.addEventListener('click', () => pick(new File([new Uint8Array(2048)], 'packing-contoh.mp4', { type: 'video/mp4' })));

  $('#upForm').addEventListener('submit', async e => {
    e.preventDefault();
    const o = ord.value.trim();
    let bad = false;
    if (!o) { setMsg('ordMsg', 'Isi nomor pesanan dulu.'); bad = true; }
    else if (!ORDER_RE.test(o)) { setMsg('ordMsg', 'Nomor pesanan berisi 10–20 huruf besar dan angka, tanpa spasi.'); bad = true; }
    else setMsg('ordMsg', '');
    if (!file) { setMsg('fileMsg', 'Pilih video packing dulu.'); bad = true; }
    else if ($('#fileMsg').textContent) bad = true;
    if (bad) { (ord.getAttribute('aria-invalid') === 'true' ? ord : fileIn).focus(); return; }

    const save = $('#save'), prog = $('#prog');
    save.disabled = true; save.setAttribute('aria-busy', 'true'); save.lastChild.textContent = 'Mengunggah…';
    ord.disabled = true; fileIn.disabled = true;
    prog.hidden = false; $('#res').innerHTML = '';
    const setP = p => { $('#progBar').style.width = Math.round(p * 100) + '%'; $('#progTxt').textContent = `${Math.round(p * 100)}% terunggah`; };
    setP(0);
    try {
      const r = await ctx.api.upload({ order_sn: o, file }, setP);
      ctx.netOk();
      prog.hidden = true;
      $('#res').innerHTML = r.matched
        ? `<div class="res ok">${I('check')}<div><b>Tersimpan.</b> Video tersambung ke pesanan <span class="mono">${esc(r.order_sn)}</span>.
            ${r.case_id ? `Kasus <span class="mono">${esc(r.case_id)}</span> akan diperiksa ulang dengan video ini. <a href="#/kasus/${esc(r.case_id)}">Buka kasus</a>` : 'Kalau nanti ada retur, video ini langsung dipakai sebagai bukti.'}</div></div>`
        : `<div class="res info">${I('info')}<div><b>Tersimpan, tapi pesanannya belum ditemukan.</b> Nomor <span class="mono">${esc(r.order_sn)}</span> belum ada di data tokomu. Video akan disambungkan otomatis begitu pesanannya muncul. Kalau nomornya salah ketik, unggah ulang dengan nomor yang benar.</div></div>`;
      pick(null); fileIn.value = ''; ord.value = '';
    } catch (err) {
      if (ctx.handleError(err)) return;
      prog.hidden = true;
      if (err.code === 'file_too_large' || err.code === 'unsupported_media') setMsg('fileMsg', err.message);
      else if (err.code === 'invalid_input') setMsg(err.field === 'file' ? 'fileMsg' : 'ordMsg', err.message);
      else {
        const t = errorText(err);
        $('#res').innerHTML = `<div class="res err" role="alert">${I('circleAlert')}<div><b>Video belum tersimpan.</b> ${esc(t.text)}</div></div>`;
      }
    } finally {
      if (ctx.isCurrent()) {
        save.disabled = false; save.removeAttribute('aria-busy'); save.lastChild.textContent = 'Simpan video';
        ord.disabled = false; fileIn.disabled = false;
      }
    }
  });
}
