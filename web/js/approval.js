// Panel persetujuan (gerbang G1, G2, G3) yang menempel di bawah layar.
// Tidak ada aksi ke marketplace tanpa melewati panel ini: tombol hijau mengirim payload_hash
// yang dikunci server; kalau isinya berubah atau lewat 30 menit, server menolak.
import { $, $$, esc, rp, I, countdown, errorText, toast } from './ui.js';
import { planLines } from './plain.js';

// Satu kalimat seller per aksi (tanpa nama method, return_sn, nama berkas, atau kode hash).
const plan = (a, fallback) => `<ul class="plan">${planLines(a, fallback).map(t => `<li>${esc(t)}</li>`).join('')}</ul>`;

// Temuan yang dikutip untuk gerbang G2: temuan video dengan frame yang bisa dikonfirmasi.
// Bentuk murni (tanpa DOM) supaya bisa diuji dengan node --test.
export function citedFrames(c) {
  const frames = (c.evidence && c.evidence.frames) || [];
  const byMoment = new Map();
  return (c.findings || [])
    .filter(f => f.at && (f.video === 'seller' || f.video === 'buyer'))
    .map(f => ({ at: f.at, video: f.video, text: f.text, source: f.source, media: null }))
    .filter(f => {
      const m = frames.find(x => x.t === f.at && x.source === f.video);
      if (m) f.media = m.media;
      return !!m; // hanya temuan yang framenya benar-benar ada di bukti kasus
    })
    // Dua temuan di detik yang sama memakai satu frame, jadi cukup satu kartu dan satu centang.
    .filter(f => {
      const first = byMoment.get(`${f.at}|${f.video}`);
      if (!first) { byMoment.set(`${f.at}|${f.video}`, f); return true; }
      if (!first.text.includes(f.text)) first.text += ` ${f.text}`;
      return false;
    });
}

// Tombol siapkan banding hanya aktif bila SEMUA temuan yang dikutip sudah diperiksa.
export function disputeReady(checked, total) {
  return total > 0 && checked === total;
}

export function createDock(ctx, hooks) {
  const dock = $('#dock');
  const box = $('#dockBox');
  let st = null;          // { c, option, amount, approval, phase, error }
  let ttlTimer = null, amtTimer = null;
  let ro = null;

  function pad() {
    const hidden = dock.classList.contains('hide');
    document.body.style.paddingBottom = hidden ? '' : (dock.offsetHeight + 24) + 'px';
  }
  if ('ResizeObserver' in window) { ro = new ResizeObserver(pad); ro.observe(dock); }
  window.addEventListener('resize', pad);

  function show() { dock.classList.remove('hide'); dock.removeAttribute('inert'); pad(); }
  function hide() {
    dock.classList.add('hide'); dock.setAttribute('inert', '');
    clearInterval(ttlTimer); clearTimeout(amtTimer); pad();
  }

  async function prepare(focus) {
    const { c, option } = st;
    st.phase = 'loading'; st.error = null; draw();
    try {
      const body = { option, revision: c.revision };
      if (option === 'partial') body.amount = st.amount;
      if (option === 'dispute') body.frames = st.frames.map(f => ({ at: f.at, source: f.video }));
      st.approval = await ctx.api.createApproval(c.id, body);
      st.phase = 'ready';
      hooks.onApproval && hooks.onApproval(st.approval, option);
    } catch (e) {
      if (ctx.handleError(e)) return hide();
      st.error = e;
      st.phase = e.code === 'deadline_passed' ? 'deadline' : e.code === 'invalid_input' ? 'invalid' : 'prep-error';
      hooks.onApproval && hooks.onApproval(null);
    }
    draw();
    if (focus) { const h = $('#gTitle'); if (h) { h.setAttribute('tabindex', '-1'); h.focus(); } }
  }

  async function send() {
    if (!st.approval) return;
    st.phase = 'sending'; draw();
    try {
      const res = await ctx.api.approve(st.approval.id, st.approval.payload_hash);
      ctx.netOk();
      clearInterval(ttlTimer);
      st.phase = 'sent';
      hooks.onSent(res, st.option);
    } catch (e) {
      if (ctx.handleError(e)) return hide();
      st.error = e;
      st.phase = e.code === 'deadline_passed' ? 'deadline'
        : e.code === 'approval_expired' ? 'expired'
        : e.code === 'case_changed' || e.code === 'approval_used' ? 'changed' : 'send-error';
      draw();
      hooks.onApproval && hooks.onApproval(null);
      hooks.onTrace && hooks.onTrace();
    }
  }

  function cancel() {
    // coming_soon tidak punya approval untuk dibatalkan; skip API call.
    if (st && st.approval && st.phase !== 'sent' && st.phase !== 'coming_soon')
      ctx.api.cancelApproval(st.approval.id).catch(() => {});
    hide();
    hooks.onCancel && hooks.onCancel();
    toast('Dibatalkan. Tidak ada yang dikirim ke marketplace.', 'info');
  }

  function startTtl() {
    clearInterval(ttlTimer);
    const el = $('#gTtl');
    if (!el || !st.approval) return;
    const update = () => {
      if (!st || !st.approval) return clearInterval(ttlTimer);
      const left = Date.parse(st.approval.expires_at) - Date.now();
      if (left <= 0 && st.phase === 'ready') { st.phase = 'expired'; st.error = null; clearInterval(ttlTimer); draw(); hooks.onApproval && hooks.onApproval(null); return; }
      const e2 = $('#gTtl'); if (e2) e2.textContent = countdown(st.approval.expires_at);
    };
    update();
    ttlTimer = setInterval(update, 1000);
  }

  function amountField() {
    if (st.option !== 'partial') return '';
    const price = st.c.item.price;
    const pct = st.amount ? Math.round(st.amount / price * 100) : 0;
    const invalid = st.phase === 'invalid';
    const msg = invalid ? (st.error && st.error.message) || `Nominal harus antara Rp1 dan ${rp(price - 1)}.` : `${pct}% dari nilai barang`;
    return `<div class="amt"><label for="amtIn">Nominal tawaran</label>
      <span class="amt-in"><span>Rp</span><input id="amtIn" inputmode="numeric" autocomplete="off" value="${esc((st.amount || '').toLocaleString('id-ID'))}" aria-invalid="${invalid}" aria-describedby="amtMsg"></span>
      <span id="amtMsg" class="${invalid ? 'err' : 'muted'}">${esc(msg)}</span></div>`;
  }

  // Nominal cadangan bila server tidak mengisi amount: terima retur = nilai barang, terima tawaran balik = permintaan pembeli.
  function fallbackAmount() {
    if (st.option === 'accept') return st.c.item.price;
    if (st.option === 'accept_offer') return st.c.offer && st.c.offer.counter ? st.c.offer.counter.amount : null;
    return st.amount;
  }

  function draw() {
    if (!st) return;
    const p = st.phase;
    const a = st.approval;
    let tone = 'gate', h = '', body = '', side = '', acts = '';

    if (p === 'loading') {
      h = `${I('alert')}<span id="gTitle">Menyiapkan yang akan dikirim…</span>`;
      body = `<div class="k">Yang akan dikirim</div><div class="sk sk-line"></div><div class="sk sk-line" style="width:60%"></div>`;
      side = `<div class="k">Setelah ini</div><div class="sk sk-line"></div>${amountField()}`;
      acts = `<button class="btn go" disabled>Menyiapkan…</button><button class="btn no" id="gNo">Batal</button>`;
    } else if (p === 'checklist') {
      tone = 'gate gate--frames';
      // G2: seller memeriksa frame yang dikutip sebelum banding bisa disiapkan. Konfirmasi ini
      // juga diperiksa server saat approval dibuat (422 kalau frame kosong atau bukan dari kasus).
      const rows = st.frames.map(f => {
        const checked = st.checked.has(`${f.at}|${f.video}`);
        const thumb = f.media ? `<img class="g2thumb" src="${esc(f.media)}" alt="">` : `<span class="g2thumb ph">${I('video')}</span>`;
        return `<li class="g2row"><label class="g2chk"><input type="checkbox" data-k="${esc(f.at)}|${esc(f.video)}" ${checked ? 'checked' : ''}><span class="sr">Sudah saya periksa: ${esc(f.source)} detik ${esc(f.at)}</span></label>
          ${thumb}<div class="g2txt"><div>${esc(f.text)}</div><div class="g2src">Dari ${esc(f.source)}
          <button type="button" class="g2seek" data-seek="${esc(f.at)}" data-video="${esc(f.video)}">detik ${esc(f.at)}</button></div></div></li>`;
      }).join('');
      const ok = disputeReady(st.checked.size, st.frames.length);
      h = `${I('alert')}<span id="gTitle">Periksa frame yang dikutip</span>`;
      body = `<div class="k">Centang setiap frame setelah kamu lihat. Semuanya masuk ke paket bukti.</div><ul class="g2list">${rows}</ul>`;
      side = `<div class="eff">${esc(st.checked.size)} dari ${esc(st.frames.length)} frame sudah kamu periksa</div>`;
      acts = `<button class="btn go" id="gPrep" ${ok ? '' : 'disabled'}>Siapkan banding</button><button class="btn no" id="gNo">Batal</button>`;
    } else if (p === 'ready' || p === 'sending' || p === 'invalid') {
      const sending = p === 'sending';
      h = `${I('alert')}<span id="gTitle">${esc(a ? a.title : 'Periksa nominal tawaran')}</span>`;
      const proofLink = a && a.proof_url
        ? `<div class="lockln"><a class="linkbtn" href="${esc(a.proof_url)}" target="_blank" rel="noopener">Lihat paket bukti (PDF)</a><a class="linkbtn" href="${esc(a.proof_url + (a.proof_url.startsWith('data:') ? '' : '?download=1'))}" download>Unduh</a></div>` : '';
      body = `<div class="k">Yang akan dikirim</div>${a ? plan(a, fallbackAmount()) : ''}
        ${a ? `<div class="lockln"><span>${I('lock')}<span>Berlaku</span><span id="gTtl" class="ttl"></span></span><button type="button" class="linkbtn" id="gDetail">Lihat detail</button></div>` : ''}${proofLink}`;
      side = `<div class="k">Setelah ini</div><div class="eff">${esc(a ? a.effect : '')}</div>${amountField()}
        ${a && a.irreversible ? `<div class="irr">${I('circleAlert')}Tidak bisa ditarik kembali</div>` : ''}`;
      const goLabel = sending ? 'Mengirim…' : goText();
      acts = `<button class="btn go" id="gGo" ${sending || p === 'invalid' ? 'disabled' : ''} ${sending ? 'aria-busy="true"' : ''}>${esc(goLabel)}</button>
        ${st.option === 'accept_offer' && !sending ? '<button class="btn" id="gAlt">Ajukan banding</button>' : ''}
        <button class="btn no" id="gNo" ${sending ? 'disabled' : ''}>Batal</button>`;
    } else if (p === 'send-error') {
      tone = 'gate err';
      const t = st.error.code === 'marketplace_error'
        ? { title: 'Belum terkirim. Marketplace tidak menjawab.', text: st.error.message }
        : errorText(st.error);
      h = `${I('circleAlert')}<span id="gTitle" role="alert">${esc(t.title)}</span>`;
      body = `<p class="gtext">${esc(t.text)} Tidak ada yang berubah di marketplace, dan percobaan ini tercatat di riwayat keputusan.</p>`;
      side = `<div class="k">Yang akan dikirim ulang</div>${a ? plan(a, fallbackAmount()) : ''}`;
      acts = `<button class="btn pri" id="gRetry">Coba lagi</button><button class="btn no" id="gNo">Batal</button>`;
    } else if (p === 'deadline') {
      tone = 'gate muted';
      h = `${I('timer')}<span id="gTitle" role="alert">Waktu habis</span>`;
      body = `<p class="gtext">Batas waktu respons sudah lewat. Retur ini akan disetujui otomatis oleh marketplace. Muat ulang untuk melihat hasil terbaru.</p>`;
      acts = `<button class="btn pri" id="gReload">Muat ulang kasus</button>`;
    } else if (p === 'expired') {
      tone = 'gate muted';
      h = `${I('timer')}<span id="gTitle" role="alert">Persetujuan kedaluwarsa</span>`;
      body = `<p class="gtext">Persetujuan hanya berlaku 30 menit setelah disiapkan, supaya yang dikirim selalu sesuai data terbaru. Tidak ada yang dikirim ke marketplace.</p>`;
      side = '';
      acts = `<button class="btn pri" id="gRedo">Siapkan ulang</button><button class="btn no" id="gNo">Batal</button>`;
    } else if (p === 'changed') {
      tone = 'gate muted';
      h = `${I('info')}<span id="gTitle" role="alert">Kasusnya berubah sejak saran ini dibuat</span>`;
      body = `<p class="gtext">Ada data baru di kasus ini, jadi persetujuan tadi dibatalkan dan tidak ada yang dikirim. Muat ulang untuk melihat saran dengan data terbaru.</p>`;
      acts = `<button class="btn pri" id="gReload">Muat ulang kasus</button>`;
    } else if (p === 'coming_soon') {
      // Opsi belum didukung: netral, tanpa panggilan API, ringkasan tetap tampil.
      tone = 'gate muted';
      const opt = st.opt || {};
      const lossStr = (opt.loss != null && opt.loss > 0) ? rp(opt.loss) : (opt.loss === 0 ? 'Rp0 (kalau menang)' : '—');
      h = `${I('info')}<span id="gTitle">${esc(opt.title || 'Fitur belum tersedia')}</span>`;
      body = `<div class="k">Yang akan dikirim</div><p class="gtext">Fitur ini belum tersedia di versi ini. Pilihan lain di atas tetap bisa dipakai.</p>`;
      side = `<div class="k">Rugi estimasi</div><div class="eff">${esc(lossStr)}</div>`;
      acts = `<button class="btn" disabled aria-disabled="true">Segera</button><button class="btn no" id="gNo">Batal</button>`;
    } else if (p === 'prep-error') {
      // 501 not_implemented tidak seharusnya terjadi lagi (ditangkap coming_soon),
      // tapi kalau terjadi, tampilkan netral bukan merah.
      tone = st.error && st.error.status === 501 ? 'gate muted' : 'gate err';
      const t = errorText(st.error);
      const icon = st.error && st.error.status === 501 ? I('info') : I('circleAlert');
      h = `${icon}<span id="gTitle" role="alert">${esc(t.title)}</span>`;
      body = `<p class="gtext">${esc(t.text)}</p>`;
      acts = `${st.error && st.error.status === 501 ? '<button class="btn" disabled aria-disabled="true">Segera</button>' : `<button class="btn pri" id="gRedo">Coba lagi</button>`}<button class="btn no" id="gNo">Batal</button>`;
    }

    const wasOpen = box.classList.contains('open');
    box.className = tone;
    const more = ['ready', 'sending', 'invalid', 'loading'].includes(p) ? `<button type="button" class="gmore" id="gMore" aria-expanded="false">Lihat yang akan dikirim ${I('down')}</button>` : '';
    box.innerHTML = `<div><h4>${h}</h4>${more}${body}</div><div>${side}</div><div class="acts">${acts}</div>`;
    if (wasOpen && more) { box.classList.add('open'); const m = $('#gMore'); if (m) { m.setAttribute('aria-expanded', 'true'); m.firstChild.textContent = 'Sembunyikan '; } }
    show();
    bind();
    if (p === 'ready') startTtl(); else clearInterval(ttlTimer);
  }

  function goText() {
    const a = st.approval;
    if (st.option === 'dispute') return 'Ajukan banding';
    if (st.option === 'accept') return 'Terima retur';
    if (st.option === 'accept_offer') return `Setujui ${rp(a ? a.amount : 0)}`;
    return `Kirim tawaran ${rp(st.amount)}`;
  }

  function bind() {
    const on = (id, fn) => { const el = $('#' + id); if (el) el.addEventListener('click', fn); };
    on('gMore', () => { const o = box.classList.toggle('open'); const m = $('#gMore'); if (m) { m.setAttribute('aria-expanded', String(o)); m.firstChild.textContent = o ? 'Sembunyikan ' : 'Lihat yang akan dikirim '; } });
    on('gGo', send);
    on('gNo', cancel);
    on('gRetry', send);
    on('gRedo', () => prepare(true));
    on('gPrep', () => prepare(true));
    on('gReload', () => { hide(); hooks.onReload(); });
    on('gAlt', () => open(st.c, 'dispute', { focus: true }));
    on('gDetail', () => hooks.onDetail && hooks.onDetail());
    $$('.g2row input[type=checkbox]').forEach(cb => cb.addEventListener('change', () => {
      if (cb.checked) st.checked.add(cb.dataset.k); else st.checked.delete(cb.dataset.k);
      const top = $('.g2list').scrollTop;
      draw();
      $('.g2list').scrollTop = top;
      const same = $$('.g2row input').find(x => x.dataset.k === cb.dataset.k);
      if (same) same.focus({ preventScroll: true });
    }));
    $$('.g2seek').forEach(b => b.addEventListener('click', () => {
      const video = document.querySelector(`video[data-evidence="${b.dataset.video}"]`);
      if (!video) { toast('Video untuk temuan ini tidak tersedia.', 'err'); return; }
      const parts = (b.dataset.seek || '').split(':').map(Number);
      if (parts.length !== 2 || parts.some(Number.isNaN)) return;
      video.currentTime = parts[0] * 60 + parts[1];
      video.play().catch(() => {});
      video.focus();
    }));
    const amt = $('#amtIn');
    if (amt) amt.addEventListener('input', e => {
      const caret = e.target.selectionStart;
      const v = parseInt(e.target.value.replace(/\D/g, ''), 10) || 0;
      st.amount = v;
      clearTimeout(amtTimer);
      const price = st.c.item.price;
      const msg = $('#amtMsg');
      const ok = v >= 1 && v < price;
      e.target.setAttribute('aria-invalid', String(!ok));
      msg.className = ok ? 'muted' : 'err';
      msg.textContent = ok ? `${Math.round(v / price * 100)}% dari nilai barang` : `Nominal harus antara Rp1 dan ${rp(price - 1)}.`;
      const go = $('#gGo');
      if (go) { go.disabled = true; go.textContent = ok ? 'Memperbarui…' : goText(); }
      if (!ok) { st.phase = 'invalid'; st.approval = null; hooks.onApproval && hooks.onApproval(null); return; }
      amtTimer = setTimeout(async () => {
        try {
          st.approval = await ctx.api.createApproval(st.c.id, { option: 'partial', amount: v, revision: st.c.revision });
          st.phase = 'ready'; st.error = null;
          hooks.onApproval && hooks.onApproval(st.approval, 'partial');
        } catch (err) {
          if (ctx.handleError(err)) return hide();
          st.error = err; st.phase = err.code === 'invalid_input' ? 'invalid' : 'prep-error';
        }
        const keep = $('#amtIn') && $('#amtIn').value;
        draw();
        const inp = $('#amtIn');
        if (inp) { inp.value = keep; inp.focus(); try { inp.setSelectionRange(caret, caret); } catch (x) { /* abaikan */ } }
      }, 450);
    });
  }

  // Opsi yang belum didukung di slice ini: jangan panggil API sama sekali.
  const COMING_SOON = new Set(['accept_offer']);

  function open(c, option, { amount, focus = false } = {}) {
    clearInterval(ttlTimer);
    const opt = (c.options || []).find(o => o.key === option);
    if (COMING_SOON.has(option)) {
      // Tampilkan panel netral dengan ringkasan saran; tombol utama dinonaktifkan.
      st = { c, option, amount: null, approval: null, phase: 'coming_soon', error: null, opt };
      draw();
      if (focus) { const h = $('#gTitle'); if (h) { h.setAttribute('tabindex', '-1'); h.focus(); } }
      return;
    }
    if (option === 'dispute') {
      // G2: daftar periksa dulu; approval dibuat setelah semua frame ditandai.
      st = { c, option, amount: null, approval: null, phase: 'checklist', error: null,
        frames: citedFrames(c), checked: new Set() };
      draw();
      if (focus) { const h = $('#gTitle'); if (h) { h.setAttribute('tabindex', '-1'); h.focus(); } }
      return;
    }
    st = { c, option, amount: amount || (opt && opt.default_amount) || null, approval: null, phase: 'loading', error: null };
    prepare(focus);
  }

  // Bilah informasi tanpa aksi (berhasil, menunggu pembeli).
  function bar(kind, title, text, actionsHTML = '') {
    clearInterval(ttlTimer);
    st = null;
    box.className = `done ${kind}`;
    box.innerHTML = `<span class="done-msg" role="status"><b>${esc(title)}</b> <span>${esc(text)}</span></span><span class="acts">${actionsHTML}</span>`;
    show();
  }

  return {
    open, hide, bar,
    destroy() { hide(); if (ro) ro.disconnect(); window.removeEventListener('resize', pad); document.body.style.paddingBottom = ''; }
  };
}
