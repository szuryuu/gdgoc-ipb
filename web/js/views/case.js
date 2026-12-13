import { $, $$, esc, rp, I, timeLeft, fmtDate, badge, stateBlock, loadError, skeletonCase, toast } from '../ui.js';
import { createDock } from '../approval.js';
import { setCases } from '../store.js';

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
    return `<figure><div class="lbl">Video packing kamu</div>
      <div class="shot empty">${I('videoOff')}<b>Tidak ada video packing</b><span>Belum ada video yang tersambung ke pesanan <span class="mono">${esc(c.order_sn)}</span>.</span>
      <a class="btn sm" href="#/unggah?order=${encodeURIComponent(c.order_sn)}">${I('upload')}Unggah video packing</a></div>
      <figcaption>Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan.</figcaption></figure>`;
  }
  const media = ev.media
    ? `<img src="${esc(ev.media)}" alt="${esc(ev.caption)}"><span class="tc">contoh</span>`
    : `<div class="shot-ph">${I(which === 'seller' ? 'video' : 'info')}<span>${esc(ev.sub)}</span></div>`;
  return `<figure><div class="lbl">${esc(ev.label)} <span>${esc(ev.meta || '')}</span></div>
    <div class="shot${ev.referenced ? ' ref' : ''}">${media}</div>
    <figcaption>${esc(ev.caption)}<span>${esc(ev.sub)}</span></figcaption></figure>`;
}

function desk(c) {
  const e = c.evidence;
  const strip = e.frames && e.frames.length
    ? `<div class="strip" aria-label="Potongan video packing">${e.frames.map(f => `<i class="${f.referenced ? 'r' : ''}"><em>${esc(f.t)}</em></i>`).join('')}</div>` : '';
  return `<div class="desk"><div class="pair">${fig(e.buyer, 'buyer', c)}
    <div class="vs tone-${esc(c.comparison.tone)}"><span class="ln"></span><b>${esc(c.comparison.label)}</b><span class="ln"></span></div>
    ${fig(e.seller, 'seller', c)}</div>${strip}${e.note ? `<div class="note">${esc(e.note)}</div>` : ''}</div>`;
}

function stepItems(steps) {
  return steps.map((s, i) => {
    const cls = s.status === 'running' ? 'run' : s.status === 'queued' ? 'wait' : s.status === 'failed' ? 'fail' : '';
    const d = s.status === 'running' ? 'berjalan' : s.status === 'queued' ? 'antre' : s.status === 'failed' ? 'gagal'
      : (s.ms != null ? (s.ms / 1000).toLocaleString('id-ID', { maximumFractionDigits: 1 }) + ' s' : '');
    return `<li class="${cls}"><span class="n">${i + 1}</span><span>${esc(s.label)}</span><span class="d">${esc(d)}</span><span class="tool mono">${esc(s.tool)}</span></li>`;
  }).join('');
}

function stepsDetails(c) {
  const done = c.steps.filter(s => s.status === 'done');
  const secs = done.reduce((a, s) => a + (s.ms || 0), 0) / 1000;
  return `<details class="steps"><summary>${I('check')}<span><b>${done.length} langkah selesai</b> dalam ${secs.toLocaleString('id-ID', { maximumFractionDigits: 1 })} detik</span>
    <span class="more">Lihat detail ${I('down')}</span></summary><ol class="tl">${stepItems(c.steps)}</ol></details>`;
}

function historyList(c) {
  if (!c.history || !c.history.length) return '';
  return `<h3 class="sec">Riwayat kasus</h3><ul class="track">${c.history.map(h =>
    `<li><time>${esc(fmtDate(h.at))}</time><span>${esc(h.text)}${h.tool ? ` <span class="mono">${esc(h.tool)}</span>` : ''}</span></li>`).join('')}</ul>`;
}

function findings(c) {
  if (!c.findings.length) return '';
  return `<h3 class="sec">Yang ditemukan</h3><ul class="find">${c.findings.map(f =>
    `<li>${I(SIDE_ICON[f.side] || 'minus')}<div>${esc(f.text)}<div class="src">Dari ${esc(f.source)}, ${CLARITY[f.clarity] || ''}, ${SIDE[f.side] || ''}</div></div></li>`).join('')}</ul>`;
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
    ? `<div class="callout yel">${I('alert')}<div><b>Keyakinan rendah.</b> Buktinya belum cukup untuk saran yang pasti. Lihat sendiri potongan videonya sebelum memutuskan.</div></div>` : '';
  return `${low}<div class="verdict"><div class="k">Saran ReturJaga</div><h2>${esc(v.title)}</h2><p>${esc(v.text)}</p>
    <div class="facts">${v.facts.map(f => `<div><b>${esc(f.value)}</b>${esc(f.label)}</div>`).join('')}</div></div>`;
}

function counterOptions(c) {
  const o = c.offer;
  return [
    { key: 'accept_offer', title: `Setujui ${rp(o.counter.amount)}`, loss: o.counter.amount, evidence: 'Hari ini', note: 'Kasus selesai, barang tidak dikirim balik.', recommended: c.suggestion && c.suggestion.option === 'accept_offer' },
    { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: '5–7 hari kerja', note: `${rp(c.item.price)} kalau banding ditolak. Dananya ditahan sampai ada keputusan.`, recommended: c.suggestion && c.suggestion.option === 'dispute' }
  ];
}

export async function render(ctx, app) {
  const id = ctx.params[0].toUpperCase();
  let dock = null, unwatch = null;
  ctx.onCleanup(() => { if (dock) dock.destroy(); if (unwatch) unwatch(); });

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
      $('#retry').addEventListener('click', () => load());
      return;
    }
    if (!ctx.isCurrent()) return;
    ctx.netOk();
    draw(c);
  }

  function draw(c) {
    if (unwatch) { unwatch(); unwatch = null; }
    if (!dock) dock = createDock(ctx, {
      onSent: (res, option) => {
        draw(res.case);
        refreshList();
        if (option === 'partial') return;
        dock.bar('ok', 'Berhasil.', res.message, '<a class="btn" href="#/riwayat">Lihat riwayat</a><a class="btn" href="#/antrean">Kembali ke antrean</a>');
      },
      onReload: () => load(true),
      onCancel: () => $$('.opt').forEach(x => x.setAttribute('aria-pressed', 'false'))
    });

    let left = desk(c), right = '';
    const dev = ctx.api.dev;

    if (c.status === 'checking') {
      right = `<div class="verdict"><div class="k">Sedang dicek</div><h2>Saran belum ada</h2>
        <p>ReturJaga sedang mencocokkan bukti pembeli dengan video packing. Kamu dapat notifikasi Telegram begitu selesai.</p></div>
        <h3 class="sec">Proses</h3><ol class="tl" id="tl" aria-live="polite">${stepItems(c.steps)}</ol>`;
    } else if (c.status === 'check_failed') {
      const i = c.steps.findIndex(s => s.status === 'failed');
      const failed = c.steps[i] || {};
      right = `<div class="panel bad" role="alert"><div class="k">Pemeriksaan berhenti</div>
        <h2>Gagal di langkah ${i + 1}: ${esc(failed.label || '')}</h2>
        <p>${esc(c.check_error || 'Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong.')} Belum ada saran, dan tidak ada yang dikirim ke marketplace.</p>
        <div class="acts"><button class="btn pri" id="recheck">${I('refresh')}Periksa ulang</button>
        <a class="btn" href="#/unggah?order=${encodeURIComponent(c.order_sn)}">Unggah ulang video packing</a></div></div>
        <h3 class="sec">Proses</h3><ol class="tl">${stepItems(c.steps)}</ol>`;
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
      left += stepsDetails(c);
    } else if (c.status === 'appeal_in_progress') {
      const ap = c.appeal || {};
      right = `<div class="verdict"><div class="k">Status</div><h2>Banding sedang ditinjau</h2>
        <p>Bukti sudah terkirim. Keputusan biasanya keluar dalam 5–7 hari kerja, dan kamu dapat notifikasi begitu ada kabar.</p>
        <div class="facts"><div><b>${esc(ap.files || 0)} file</b>bukti terkirim</div><div><b>${esc(fmtDate(ap.expected_at, false))}</b>perkiraan keputusan keluar</div></div></div>
        ${dev ? `<div class="devbar"><span>Simulasi keputusan marketplace</span><button class="btn sm" id="devWon">Banding dikabulkan</button><button class="btn sm" id="devLost">Banding ditolak</button></div>` : ''}
        ${findings(c)}${historyList(c)}`;
      left += stepsDetails(c);
    } else if (c.status === 'done') {
      const r = c.outcome && RESULT[c.outcome.type] ? RESULT[c.outcome.type](c) : { tone: 'neutral', title: 'Kasus selesai', text: '' };
      right = `<div class="panel ${r.tone}"><div class="k">Hasil</div><h2>${esc(r.title)}</h2><p>${esc(r.text)}</p>
        <div class="acts"><a class="btn" href="#/riwayat">Lihat riwayat keputusan</a></div></div>${findings(c)}${historyList(c)}`;
      left += stepsDetails(c);
    }

    app.innerHTML = head(c) + `<div class="grid"><section aria-label="Bukti">${left}</section><section aria-label="Keputusan">${right}</section></div>`;

    // aksi
    $$('.opt').forEach(b => b.addEventListener('click', () => {
      $$('.opt').forEach(x => x.setAttribute('aria-pressed', String(x === b)));
      dock.open(c, b.dataset.k, { focus: true });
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

    // pemeriksaan berjalan
    if (c.status === 'checking') {
      const tl = $('#tl');
      unwatch = ctx.api.watchCase(c.id, {
        step: s => { c.steps[s.index] = { ...c.steps[s.index], ...s }; if (tl.isConnected) tl.innerHTML = stepItems(c.steps); },
        done: () => { toast('Pemeriksaan selesai. Saran sudah siap.'); load(true); refreshList(); },
        failed: f => { c.check_error = f.message; load(true); refreshList(); },
        error: () => toast('Pembaruan langsung terputus. Muat ulang halaman untuk melihat hasilnya.', 'err')
      });
    }
  }

  async function refreshList() {
    try { setCases(await ctx.api.listCases()); } catch (e) { /* jumlah di header diperbarui saat berikutnya */ }
  }

  await load();
}
