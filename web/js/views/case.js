import { $, $$, esc, rp, I, timeLeft, fmtDate, badge, stateBlock, loadError, skeletonCase, toast } from '../ui.js';
import { createDock } from '../approval.js';
import { setCases } from '../store.js';
import { PRODUCT_NAME } from '../brand.js';
import { createProses } from './proses.js';
import { groupTrace } from '../trace.js';

const CLARITY = { high: 'jelas', medium: 'cukup jelas', low: 'kurang jelas' };
const SIDE = { seller: 'menguatkan posisimu', buyer: 'menguatkan posisi pembeli', neutral: 'tidak memihak' };
const SIDE_ICON = { seller: 'check', buyer: 'user', neutral: 'minus' };

const RESULT = {
  accepted: c => ({ tone: 'neutral', title: 'Retur diterima', text: `${rp(c.outcome.amount)} dikembalikan penuh ke pembeli pada ${fmtDate(c.outcome.at)}.` }),
  partial_refund: c => ({ tone: 'neutral', title: 'Refund sebagian disetujui', text: `${rp(c.outcome.amount)} dikirim ke pembeli pada ${fmtDate(c.outcome.at)}. Barang tidak dikirim balik.` }),
  appeal_won: c => ({ tone: 'ok', title: 'Banding dikabulkan', text: `Marketplace memutuskan pada ${fmtDate(c.outcome.at)}. Dana ${rp(c.item.price)} tetap jadi milikmu.` }),
  appeal_lost: c => ({ tone: 'bad', title: 'Banding ditolak', text: `Marketplace memutuskan pada ${fmtDate(c.outcome.at)}. Dana ${rp(c.outcome.amount)} dikembalikan ke pembeli. Bukti yang kamu kirim tetap tersimpan di riwayat.` }),
  auto_accepted: c => ({ tone: 'bad', title: 'Retur disetujui otomatis', text: `Batas waktu respons terlewat pada ${fmtDate(c.outcome.at)}, jadi marketplace mengembalikan ${rp(c.outcome.amount)} ke pembeli.` })
};

function head(c) {
  const t = timeLeft(c.deadline_at);
  const live = t && ['needs_decision', 'checking', 'check_failed'].includes(c.status);
  const sub = c.status === 'appeal_in_progress' ? 'menunggu keputusan marketplace'
    : c.status === 'waiting_buyer' ? 'menunggu balasan pembeli'
    : c.status === 'done' ? 'kasus selesai'
    : t && t.over ? 'retur disetujui otomatis'
    : t && t.level === 'kritis' ? 'lewat ini, refund otomatis' : 'sisa waktu respons';
  return `<a class="back" href="#/antrean">${I('back')}Antrean retur</a>
  <div class="head"><div><h1>${esc(c.title)}</h1>
    <div class="meta"><span>Kasus <b class="mono">${esc(c.id)}</b></span><span>Barang <b>${esc(c.item.name)}</b></span>
    <span>Nilai <b>${rp(c.item.price)}</b></span><span>Pesanan <span class="mono">${esc(c.order_sn)}</span></span>
    <span>Pembeli <b>${esc(c.buyer.masked)}</b></span></div></div>
    <div class="clock"><div class="${live ? 'lv-' + t.level : ''}" ${live ? `data-deadline="${esc(c.deadline_at)}"` : ''}>
      <div class="t"><span class="v">${live ? esc(t.short) : '—'}</span></div><small>${esc(sub)}</small></div>
      <span id="caseStatus">${badge(c.status)}</span></div></div>`;
}

function fig(ev, which, c) {
  if (!ev) {
    if (which !== 'seller') {
      return `<figure><div class="lbl">Foto dari pembeli</div>
        <div class="shot empty">${I('info')}<b>Tidak ada foto dari pembeli</b><span>Pembeli tidak melampirkan bukti untuk retur ini.</span></div>
        <figcaption>Tanpa bukti dari pembeli, ${PRODUCT_NAME} hanya bisa memakai bukti dari sisimu.</figcaption></figure>`;
    }
    return `<figure><div class="lbl">Video packing kamu</div>
      <div class="shot empty">${I('videoOff')}<b>Tidak ada video packing</b><span>Belum ada video yang tersambung ke pesanan <span class="mono">${esc(c.order_sn)}</span>.</span>
      <a class="btn sm" href="#/unggah?order=${encodeURIComponent(c.order_sn)}">${I('upload')}Unggah video packing</a></div>
      <figcaption>Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan.</figcaption></figure>`;
  }
  const video = ev.media && /\.(mp4|mov)(?:$|\?)/i.test(ev.media);
  const media = ev.media
    ? (video ? `<video controls preload="metadata" data-evidence="${esc(ev.kind || which)}"><source src="${esc(ev.media)}"></video>` : `<img src="${esc(ev.media)}" alt="${esc(ev.caption)}">${ev.media.startsWith('data:') ? '<span class="tc">contoh</span>' : ''}`)
    : `<div class="shot-ph">${I(which === 'seller' ? 'video' : 'info')}<span>${esc(ev.sub)}</span></div>`;
  return `<figure><div class="lbl">${esc(ev.label)} <span>${esc(ev.meta || '')}</span></div>
    <div class="shot${ev.referenced ? ' ref' : ''}">${media}</div>
    <figcaption>${esc(ev.caption)}<span>${esc(ev.sub)}</span></figcaption></figure>`;
}

function desk(c) {
  const e = c.evidence;
  if (!e) {
    // analisis belum ada: perbandingan tidak ditampilkan sebelum datanya ada
    const text = c.status === 'checking'
      ? 'Bukti pembeli akan tampil di sini begitu datanya terambil dari marketplace.'
      : 'Perbandingan bukti akan tampil di sini begitu datanya lengkap.';
    return `<div class="desk">${stateBlock({ icon: 'eye', title: 'Bukti sedang dicek', text })}</div>`;
  }
  const vs = c.comparison
    ? `<div class="vs tone-${esc(c.comparison.tone)}"><span class="ln"></span><b>${esc(c.comparison.label)}</b><span class="ln"></span></div>`
    : `<div class="vs"><span class="ln"></span><span class="ln"></span></div>`;
  const strip = e.frames && e.frames.length
    ? `<div class="strip" aria-label="Potongan video">${e.frames.map(f => `<button type="button" class="${f.referenced ? 'r' : ''}" data-seek="${esc(f.t)}" data-video="${esc(f.source || 'seller')}"><img src="${esc(f.media)}" alt="Frame video detik ${esc(f.t)}"><em>${esc(f.t)}</em></button>`).join('')}</div>` : '';
  return `<div class="desk"><div class="pair">${fig(e.buyer, 'buyer', c)}
    ${vs}
    ${fig(e.seller, 'seller', c)}</div>${strip}${e.note ? `<div class="note">${esc(e.note)}</div>` : ''}</div>`;
}

function historyList(c) {
  if (!c.history || !c.history.length) return '';
  return `<h3 class="sec">Riwayat kasus</h3><ul class="track">${c.history.map(h =>
    `<li><time>${esc(fmtDate(h.at))}</time><span>${esc(h.text)}</span></li>`).join('')}</ul>`;
}

function findings(c) {
  if (!c.findings.length) return '';
  return `<h3 class="sec">Yang ditemukan</h3><ul class="find">${c.findings.map(f => {
    const at = f.at ? ` <button type="button" class="seek" data-seek="${esc(f.at)}" data-video="${esc(f.video || 'buyer')}">detik ${esc(f.at)}</button>` : '';
    return `<li>${I(SIDE_ICON[f.side] || 'minus')}<div>${esc(f.text)}<div class="src">Dari ${esc(f.source)}${at}, ${CLARITY[f.clarity] || ''}, ${SIDE[f.side] || ''}</div></div></li>`;
  }).join('')}</ul>`;
}

function options(list, selected) {
  return `<h3 class="sec">Pilihan</h3><div class="colh"><span>Pilihan</span><span>Rugi</span><span>Bukti, lama proses</span></div>
  <div class="opts">${list.map(o => `<button type="button" class="opt${o.recommended ? ' rec' : ''}" data-k="${esc(o.key)}" aria-pressed="${o.key === selected}">
    <span class="nm">${esc(o.title)}${o.recommended ? ' <span class="badge b-blue">Disarankan</span>' : ''}</span>
    <span class="loss">${rp(o.loss)}</span><span class="ev">${esc(o.evidence)}</span><span class="sub">${esc(o.note)}</span></button>`).join('')}</div>`;
}

function verdictCard(c) {
  const v = c.verdict;
  const low = v.confidence === 'low'
    ? `<div class="callout yel">${I('alert')}<div><b>Keyakinan rendah.</b> Buktinya belum cukup untuk saran yang pasti. Periksa sendiri buktinya sebelum memutuskan.</div></div>` : '';
  return `${low}<div class="verdict"><div class="k">Saran ${PRODUCT_NAME}</div><h2>${esc(v.title)}</h2><p>${esc(v.text)}</p>
    <div class="facts">${v.facts.map(f => `<div><b>${esc(f.value)}</b>${esc(f.label)}</div>`).join('')}</div></div>`;
}

function counterOptions(c) {
  const o = c.offer;
  return [
    { key: 'accept_offer', title: `Setujui ${rp(o.counter.amount)}`, loss: o.counter.amount, evidence: 'Hari ini', note: 'Kasus selesai, barang tidak dikirim balik.', recommended: c.suggestion && c.suggestion.option === 'accept_offer' },
    { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: '5–7 hari kerja', note: `${rp(c.item.price)} kalau banding ditolak. Dananya ditahan sampai ada keputusan.`, recommended: c.suggestion && c.suggestion.option === 'dispute' }
  ];
}

// Gabungkan satu catatan trace baru (atau yang berubah) ke daftar langkah.
const sameStep = (a, b) => (a.round || 1) === (b.round || 1) && a.stage === b.stage && a.step === b.step && (a.attempt || 1) === (b.attempt || 1);
function mergeStep(steps, st) {
  const i = steps.findIndex(x => sameStep(x, st));
  return i < 0 ? [...steps, st] : steps.map((x, k) => (k === i ? st : x));
}

export async function render(ctx, app) {
  const id = ctx.params[0].toUpperCase();
  let dock = null, unwatch = null, proses = null, steps = [], traceError = null, deepLinked = false;
  ctx.onCleanup(() => { if (dock) dock.destroy(); if (unwatch) unwatch(); });

  async function loadTrace(c) {
    try { steps = (await ctx.api.getTrace(c.id, c)).steps; traceError = null; }
    catch (e) { if (!ctx.isCurrent() || ctx.handleError(e)) return; steps = []; traceError = e; }
  }

  async function load(soft = false) {
    if (!soft) app.innerHTML = skeletonCase();
    let c;
    try {
      c = await ctx.api.getCase(id);
    } catch (e) {
      if (!ctx.isCurrent() || ctx.handleError(e)) return;
      if (e.code === 'not_found') {
        app.innerHTML = `<a class="back" href="#/antrean">${I('back')}Antrean retur</a>${stateBlock({
          icon: 'search', title: `Kasus ${id} tidak ditemukan`,
          text: 'Mungkin nomor kasusnya salah, atau kasus ini sudah tidak ada di data tokomu.',
          actions: '<a class="btn pri" href="#/antrean">Kembali ke antrean</a>'
        })}`;
        return;
      }
      app.innerHTML = `<a class="back" href="#/antrean">${I('back')}Antrean retur</a>${loadError(e)}`;
      const retry = $('#retry');
      if (retry) retry.addEventListener('click', () => load());
      return;
    }
    if (!ctx.isCurrent()) return;
    await loadTrace(c);
    if (!ctx.isCurrent()) return;
    ctx.netOk();
    draw(c);
  }

  // Muat ulang hanya linimasa (setelah panel persetujuan berubah: batal, kedaluwarsa, gagal kirim).
  async function refreshTrace() {
    if (!proses || !currentCase) return;
    await loadTrace(currentCase);
    if (ctx.isCurrent() && proses) proses.set(steps);
  }
  let currentCase = null;

  function failedTitle(c) {
    const rounds = groupTrace(steps);
    const st = rounds[0].stages.find(x => x.status === 'failed');
    return st ? `Gagal di tahap ${st.no}: ${st.label}` : 'Pemeriksaan berhenti di tengah jalan';
  }

  function draw(c) {
    currentCase = c;
    if (unwatch) { unwatch(); unwatch = null; }
    if (!dock) dock = createDock(ctx, {
      onSent: async (res, option) => {
        await loadTrace(res.case);
        draw(res.case);
        refreshList();
        if (option === 'partial') return;
        dock.bar('ok', 'Berhasil.', res.message, '<a class="btn" href="#/riwayat">Lihat riwayat</a><a class="btn" href="#/antrean">Kembali ke antrean</a>');
      },
      onReload: () => load(true),
      onCancel: () => { $$('.opt').forEach(x => x.setAttribute('aria-pressed', 'false')); if (proses) proses.setApproval(null); refreshTrace(); },
      onApproval: (ap, option) => { if (proses) proses.setApproval(ap, option); },
      onDetail: () => { if (proses) proses.show(5, { details: 'waiting' }); },
      onTrace: () => refreshTrace()
    });

    let left = desk(c), right = '';
    const dev = ctx.api.dev;

    if (c.status === 'checking') {
      right = `<div class="verdict"><div class="k">Sedang dicek</div><h2>Saran belum ada</h2>
        <p>${PRODUCT_NAME} sedang mencocokkan bukti pembeli dengan video packing. Kamu dapat notifikasi Telegram begitu selesai.</p></div>`;
    } else if (c.status === 'check_failed') {
      right = `<div class="panel bad" role="alert"><div class="k">Pemeriksaan berhenti</div>
        <h2>${esc(failedTitle(c))}</h2>
        <p>${esc(c.check_error || 'Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong.')} Belum ada saran, dan tidak ada yang dikirim ke marketplace.</p>
        <div class="acts"><button class="btn pri" id="recheck">Periksa ulang</button>
        <a class="btn" href="#/unggah?order=${encodeURIComponent(c.order_sn)}">Unggah ulang video packing</a></div></div>`;
    } else if (c.status === 'needs_decision' || c.status === 'waiting_buyer') {
      const countered = c.offer && c.offer.counter;
      const list = countered ? counterOptions(c) : c.options;
      const rec = (list.find(o => o.recommended) || {}).key;
      const intro = countered
        ? `<div class="verdict"><div class="k">Pembeli membalas</div><h2>Pembeli minta ${rp(c.offer.counter.amount)}</h2>
            <p>Kamu menawarkan ${rp(c.offer.amount)} pada ${esc(fmtDate(c.offer.sent_at))}. Selisihnya ${rp(c.offer.counter.amount - c.offer.amount)}, jauh lebih kecil daripada nilai barang kalau banding ditolak.</p>
            <div class="facts"><div><b>${rp(c.offer.amount)}</b>tawaranmu</div><div><b>${rp(c.offer.counter.amount)}</b>permintaan pembeli</div></div></div>`
        : verdictCard(c);
      const waiting = c.status === 'waiting_buyer'
        ? `<div class="callout blue">${I('send')}<div><b>Tawaran ${rp(c.offer.amount)} sudah dikirim.</b> Pembeli bisa menerima, menolak, atau meminta nominal lain. Kamu dapat notifikasi begitu ada balasan.</div></div>` : '';
      right = `${intro}${waiting}${c.status === 'needs_decision' ? options(list, rec) : ''}${findings(c)}${historyList(c)}`;
    } else if (c.status === 'appeal_in_progress') {
      const ap = c.appeal || {};
      right = `<div class="verdict"><div class="k">Status</div><h2>Banding sedang ditinjau</h2>
        <p>Bukti sudah terkirim. Keputusan biasanya keluar dalam 5–7 hari kerja, dan kamu dapat notifikasi begitu ada kabar.</p>
        ${ap.files ? `<div class="facts"><div><b>${esc(ap.files)} file</b>bukti terkirim</div><div><b>${esc(fmtDate(ap.expected_at, false))}</b>perkiraan keputusan keluar</div></div>` : ''}</div>
        ${dev ? `<div class="devbar"><span>Simulasi keputusan marketplace</span><button class="btn sm" id="devWon">Banding dikabulkan</button><button class="btn sm" id="devLost">Banding ditolak</button></div>` : ''}
        ${findings(c)}${historyList(c)}`;
    } else if (c.status === 'done') {
      const r = c.outcome && RESULT[c.outcome.type] ? RESULT[c.outcome.type](c) : { tone: 'neutral', title: 'Kasus selesai', text: '' };
      right = `<div class="panel ${r.tone}"><div class="k">Hasil</div><h2>${esc(r.title)}</h2><p>${esc(r.text)}</p>
        <div class="acts"><a class="btn" href="#/riwayat">Lihat riwayat keputusan</a></div></div>${findings(c)}${historyList(c)}`;
    }

    const prosesBox = traceError
      ? `<h3 class="sec">Proses</h3>${stateBlock({ icon: 'server', tone: 'err', title: 'Proses belum bisa dimuat', text: 'Datamu tetap aman, dan tidak ada yang berubah di marketplace.',
          actions: `<button class="btn pri" id="traceRetry">Coba lagi</button>` })}` : '';
    app.innerHTML = head(c) + `<div class="grid"><section class="g-bukti" aria-label="Bukti">${left}</section>
      <section class="g-putusan" aria-label="Keputusan">${right}</section><div class="g-proses" id="prosesMount">${prosesBox}</div></div>`;
    const tr = $('#traceRetry');
    if (tr) tr.addEventListener('click', async () => { await loadTrace(c); draw(c); });
    proses = null;
    if (!traceError) {
      proses = createProses($('#prosesMount'));
      proses.set(steps);
      if (!deepLinked && ctx.query.tahap) {
        deepLinked = true;
        proses.show(ctx.query.tahap, { round: ctx.query.putaran, details: 'none' });
      }
    }

    // aksi
    $$('.opt').forEach(b => b.addEventListener('click', () => {
      $$('.opt').forEach(x => x.setAttribute('aria-pressed', String(x === b)));
      dock.open(c, b.dataset.k, { focus: true });
    }));
    $$('.seek, .strip button').forEach(b => b.addEventListener('click', () => {
      const video = $(`video[data-evidence="${b.dataset.video}"]`);
      if (!video) { toast('Video untuk temuan ini tidak tersedia.', 'err'); return; }
      const parts = (b.dataset.seek || '').split(':').map(Number);
      if (parts.length !== 2 || parts.some(Number.isNaN)) return;
      video.currentTime = parts[0] * 60 + parts[1];
      video.play().catch(() => {});
      video.focus();
    }));
    const re = $('#recheck');
    if (re) re.addEventListener('click', async () => {
      re.setAttribute('aria-busy', 'true'); re.disabled = true;
      try { await ctx.api.recheck(c.id); load(true); }
      catch (e) { if (!ctx.handleError(e)) { toast(e.message, 'err'); re.disabled = false; re.removeAttribute('aria-busy'); } }
    });
    if (dev) {
      const won = $('#devWon'), lost = $('#devLost');
      if (won) won.addEventListener('click', () => { dev.appealResult(c.id, true); load(true); refreshList(); });
      if (lost) lost.addEventListener('click', () => { dev.appealResult(c.id, false); load(true); refreshList(); });
    }

    // panel bawah
    if (c.status === 'needs_decision') {
      const countered = c.offer && c.offer.counter;
      const first = countered ? (c.suggestion && c.suggestion.option) || 'accept_offer' : (c.options.find(o => o.recommended) || c.options[0] || {}).key;
      if (first) dock.open(c, first);
      else dock.hide();
    } else if (c.status === 'waiting_buyer') {
      dock.bar('wait', 'Menunggu balasan pembeli.', `Tawaran ${rp(c.offer.amount)} sudah dikirim pada ${fmtDate(c.offer.sent_at)}.`,
        dev ? '<button class="btn" id="devCounter">Simulasi: pembeli minta nominal lain</button>' : '');
      const dc = $('#devCounter');
      if (dc) dc.addEventListener('click', () => { dev.buyerCounter(c.id); load(true); refreshList(); });
    } else {
      dock.hide();
    }

    // pemeriksaan berjalan: langkah baru masuk satu per satu
    if (c.status === 'checking') {
      unwatch = ctx.api.watchCase(c.id, {
        trace: st => { steps = mergeStep(steps, st); if (proses) proses.set(steps); },
        done: () => { toast('Pemeriksaan selesai. Saran sudah siap.'); load(true); refreshList(); },
        failed: f => { c.check_error = f.message; load(true); refreshList(); },
        error: () => toast('Pembaruan otomatis terputus. Muat ulang halaman untuk melihat hasil terbaru.', 'err')
      });
    }
  }

  async function refreshList() {
    try { setCases(await ctx.api.listCases()); } catch (e) { /* jumlah di header diperbarui saat berikutnya */ }
  }

  await load();
  refreshList();   // supaya badge lonceng di header terisi juga di halaman kasus
}
