import { spreadMarks } from '../marks.js';
import { $, $$, esc, rp, I, timeLeft, fmtDate, badge, stateBlock, loadError, skeletonCase, toast } from '../ui.js';
import { createDock } from '../approval.js';
import { setCases } from '../store.js';
import { PRODUCT_NAME } from '../brand.js';
import { createProses } from './proses.js';
import { createPoller } from '../poller.js';
import { createProgressMemory, elapsedSeconds, evidenceCardStatus, formatElapsed, patchCheckProgress, patchEvidenceStatuses, renderCheckProgress } from '../check-progress.js';

const RESULT = {
  accepted: c => ({ tone: 'neutral', title: 'Retur diterima', text: `${rp(c.outcome.amount)} dikembalikan penuh ke pembeli pada ${fmtDate(c.outcome.at)}.` }),
  partial_refund: c => ({ tone: 'neutral', title: 'Refund sebagian disetujui', text: `${rp(c.outcome.amount)} dikirim ke pembeli pada ${fmtDate(c.outcome.at)}. Barang tidak dikirim balik.` }),
  appeal_won: c => ({ tone: 'ok', title: 'Banding dikabulkan', text: `Marketplace memutuskan pada ${fmtDate(c.outcome.at)}. Dana ${rp(c.item.price)} tetap jadi milikmu.` }),
  appeal_lost: c => ({ tone: 'bad', title: 'Banding ditolak', text: `Marketplace memutuskan pada ${fmtDate(c.outcome.at)}. Dana ${rp(c.outcome.amount)} dikembalikan ke pembeli. Bukti yang kamu kirim tetap tersimpan di riwayat.` }),
  auto_accepted: c => ({ tone: 'bad', title: 'Retur disetujui otomatis', text: `Batas waktu respons terlewat pada ${fmtDate(c.outcome.at)}, jadi marketplace mengembalikan ${rp(c.outcome.amount)} ke pembeli.` })
};

// Detik frame ("0:14" -> 14) untuk posisi penanda lakban.
const deadlinePassed = c => !!(c.deadline_at && timeLeft(c.deadline_at)?.over);
const isTestCase = c => String(c.return_sn || '').startsWith('DEMO-MOCK-');
const frameSec = t => {
  const p = String(t || '').split(':').map(Number);
  const s = p.length > 1 ? p[0] * 60 + p[1] : p[0];
  return Number.isFinite(s) ? s : NaN;
};

function head(c) {
  const t = timeLeft(c.deadline_at);
  const live = t && ['needs_decision', 'awaiting_buyer', 'not_checked', 'checking', 'check_failed'].includes(c.status);
  const noDeadline = !c.deadline_at;
  const sub = c.status === 'appeal_in_progress' ? 'menunggu keputusan marketplace'
    : ['waiting_buyer', 'awaiting_buyer'].includes(c.status) ? 'menunggu balasan pembeli'
    : c.status === 'done' ? 'kasus selesai'
    : noDeadline ? (isTestCase(c) ? 'Kasus uji, tanpa tenggat' : 'Tanpa tenggat respons')
    : t && t.over ? 'waktu habis'
    : t && t.level === 'kritis' ? 'lewat ini, refund otomatis' : 'sisa waktu respons';
  const clock = live ? t.short : noDeadline ? 'Tanpa tenggat' : '—';
  const statusBadge = c.status === 'needs_decision' && c.check_state === 'reevaluating' ? 'checking' : c.status;
  return `<a class="back" href="#/antrean">${I('back')}Antrean retur</a>
  <div class="head"><div><h1>${esc(c.title)}</h1>
    <div class="meta"><span>Kasus <b class="mono">${esc(c.id)}</b></span><span>Barang <b>${esc(c.item.name)}</b></span>
    <span>Nilai <b>${rp(c.item.price)}</b></span><span>Pesanan <span class="mono">${esc(c.order_sn)}</span></span>
    <span>Pembeli <b>${esc(c.buyer.masked)}</b></span></div></div>
    <div class="clock"><strong class="v${live ? ' lv-' + t.level : ''}" ${live ? `data-deadline="${esc(c.deadline_at)}"` : ''}>${esc(clock)}</strong>
      <small>${esc(sub)}</small><span id="caseStatus">${badge(statusBadge)}</span></div></div>`;
}

function fig(ev, which, c, statusText = '') {
  const label = which !== 'seller' ? 'Foto dari pembeli' : 'Video packing kamu';
  if (!ev) {
    if (which !== 'seller') {
      return `<figure><figcaption><span>${label}</span></figcaption>
        <div class="shot empty">${I('info')}<b>Tidak ada foto dari pembeli</b><span>Pembeli tidak melampirkan bukti untuk retur ini.</span></div>
        <p class="cap">Tanpa bukti dari pembeli, ${PRODUCT_NAME} hanya bisa memakai bukti dari sisimu.</p>
        <p class="capsub capsub--empty" aria-hidden="true"></p></figure>`;
    }
    return `<figure><figcaption><span>${label}</span></figcaption>
      <div class="shot empty shot--packing-empty">${I('videoOff')}<b>Belum ada video packing</b>
        <a class="btn btn--dark" href="#/unggah?order=${encodeURIComponent(c.order_sn)}">${I('upload')}Unggah video packing</a></div>
      <p class="capsub packing-empty__helper">Tanpa ini, isi paket saat dikirim tidak bisa dibuktikan.</p></figure>`;
  }
  const video = ev.media && /\.(mp4|mov)(?:$|\?)/i.test(ev.media);
  const media = ev.media
    ? (video ? `<video controls preload="metadata" data-evidence="${esc(ev.kind || which)}"><source src="${esc(ev.media)}"></video>` : `<img src="${esc(ev.media)}" data-evidence="${esc(ev.kind || which)}" alt="${esc(ev.caption)}">${ev.media.startsWith('data:') ? '<span class="tc">contoh</span>' : ''}`)
    : `<div class="shot-ph">${I(which === 'seller' ? 'video' : 'info')}<span>${esc(ev.sub)}</span></div>`;
  const meta = String(ev.meta || '').replace(/^foto (\d+) dari (\d+)$/i, 'bukti $1/$2');
  return `<figure><figcaption><span>${esc(ev.label)}</span><span class="mono">${esc(meta)}</span></figcaption>
    <div class="shot${ev.referenced ? ' ref' : ''}">${media}</div>
    <p class="cap">${esc(ev.caption)}</p>
    <p class="capsub${statusText ? ' capsub--status' : ''}" data-evidence-status="${esc(which)}">${esc(statusText || ev.sub)}</p></figure>`;
}

// Lakban garis waktu: satu baris per video, satu penanda per detik yang dikutip temuan.
// Posisi = detik/durasi video; sebelum durasi diketahui, penanda dibagi rata menurut urutan.
function tapeline(e) {
  const cited = (e.frames || []).filter(f => f.t && f.referenced && Number.isFinite(frameSec(f.t)));
  return [['seller', 'Video packing'], ['buyer', 'Video unboxing']].map(([source, label]) => {
    const frames = cited.filter(f => (f.source || 'seller') === source).sort((a, b) => frameSec(a.t) - frameSec(b.t));
    if (!frames.length) return '';
    const marks = frames.map((f, i) => `<button type="button" class="mark mark--ref" data-seek="${esc(f.t)}" data-video="${source}" data-t="${frameSec(f.t)}" style="left:${((i + 1) / (frames.length + 1) * 100).toFixed(2)}%" aria-label="Putar ${label.toLowerCase()} dari detik ${esc(f.t)}"><span>${esc(f.t)}</span></button>`).join('');
    return `<div class="tapeline" role="group" aria-label="Detik penting di ${label.toLowerCase()}"><span class="tapeline__name">${label}</span>
    <div class="tapeline__line"><div class="tapeline__track" aria-hidden="true"></div><div class="tapeline__marks">${marks}</div></div></div>`;
  }).join('');
}

function layoutMarks() {
  $$('.tapeline__marks').forEach(box => {
    const marks = [...box.querySelectorAll('.mark')], width = box.clientWidth;
    const v = marks[0] && $(`video[data-evidence="${marks[0].dataset.video}"]`);
    if (!width || !v || !Number.isFinite(v.duration) || v.duration <= 0) return;
    const at = spreadMarks(marks.map(m => Number(m.dataset.t) / v.duration * width), width, 48);
    marks.forEach((m, i) => { m.style.left = at[i] / width * 100 + '%'; });
  });
}
window.addEventListener('resize', layoutMarks);

function mediaSource(el) {
  if (el.tagName === 'VIDEO') return el.currentSrc || el.querySelector('source')?.src || '';
  return el.currentSrc || el.src || '';
}

function mediaKey(el) {
  return `${el.dataset.evidence || ''}|${el.tagName}|${mediaSource(el)}`;
}

function captureMedia(root) {
  const saved = new Map();
  root.querySelectorAll('video[data-evidence],img[data-evidence]').forEach(el => saved.set(mediaKey(el), el));
  return saved;
}

function restoreMedia(root, saved) {
  if (!saved || !saved.size) return;
  root.querySelectorAll('video[data-evidence],img[data-evidence]').forEach(el => {
    const old = saved.get(mediaKey(el));
    if (old && old !== el) el.replaceWith(old);
  });
}

function desk(c, steps, memory) {
  const e = c.evidence;
  if (!e) {
    // analisis belum ada: perbandingan tidak ditampilkan sebelum datanya ada
    const text = c.status === 'checking'
      ? 'Bukti pembeli akan tampil di sini begitu datanya terambil dari marketplace.'
      : c.status === 'not_checked'
        ? 'Bukti akan tampil di sini setelah kamu memulai pemeriksaan.'
        : 'Perbandingan bukti akan tampil di sini begitu datanya lengkap.';
    return stateBlock({ icon: 'eye', title: 'Bukti sedang dicek', text });
  }
  const comparison = !e.seller ? { label: 'Belum bisa dibandingkan', tone: c.comparison?.tone || 'none' } : c.comparison;
  const vs = comparison && comparison.label
    ? `<div class="vs tone-${esc(comparison.tone)}"><b>${esc(comparison.label)}</b></div>`
    : '';
  const body = e.note || c.findings.length
    ? `<div class="evidence__body">${e.note ? `<p class="note">${esc(e.note)}</p>` : ''}${findings(c)}</div>` : '';
  const checkState = ['not_checked', 'checking', 'check_failed'].includes(c.status);
  const buyerStatus = checkState ? evidenceCardStatus('buyer', c, steps, memory) : '';
  const sellerStatus = checkState ? evidenceCardStatus('seller', c, steps, memory) : '';
  const pairClass = e.seller ? 'pair' : 'pair pair--packing-empty';
  return `<div class="${pairClass}">${fig(e.buyer, 'buyer', c, buyerStatus)}${vs}${fig(e.seller, 'seller', c, sellerStatus)}</div>${tapeline(e)}${body}`;
}

function historyList(c) {
  if (!c.history || !c.history.length) return '';
  return `<h3 class="sec">Riwayat kasus</h3><ul class="track">${c.history.map(h =>
    `<li><time>${esc(fmtDate(h.at))}</time><span>${esc(h.text)}</span></li>`).join('')}</ul>`;
}

function findings(c) {
  if (!c.findings.length) return '';
  return `<div><h3 class="sec">Yang ditemukan</h3><ul class="finds">${c.findings.map(f => {
    const at = f.at ? ` <button type="button" class="seek" data-seek="${esc(f.at)}" data-video="${esc(f.video || 'buyer')}">detik ${esc(f.at)}</button>` : '';
    return `<li><p>${esc(f.text)}</p><small>Dari ${esc(f.source)}${at}</small></li>`;
  }).join('')}</ul></div>`;
}

function options(list, selected) {
  return `<h3 class="sec" id="caseOptions">Pilihan</h3><div class="opts">${list.map(o => `<button type="button" class="opt${o.recommended ? ' rec' : ''}" data-k="${esc(o.key)}" aria-pressed="${o.key === selected}">
    <span class="nm">${esc(o.title)}${o.recommended ? ' <span class="badge b-blue">Disarankan</span>' : ''}</span>
    <span class="loss">${rp(o.loss)}</span><span class="ev">${esc(o.evidence)}</span><span class="sub">${esc(o.note)}</span></button>`).join('')}</div>`;
}

function verdictCard(c) {
  const v = c.verdict;
  if (v.confidence === 'low') {
    return `<div class="panel yel">${I('alert')}<div><b>Belum ada saran.</b> Bukti belum cukup untuk saran yang pasti; bandingkan sendiri pilihan di bawah.</div></div>`;
  }
  return `<div class="verdict"><div class="k">Saran ${PRODUCT_NAME}</div><h2>${esc(v.title)}</h2><p>${esc(v.text)}</p>
    <div class="facts">${v.facts.map(f => `<div><b>${esc(f.value)}</b>${esc(f.label)}</div>`).join('')}</div></div>`;
}

function buyerReply(c) {
  return [...(c.buyer_thread || [])].reverse().find(m => m.direction === 'from_buyer') || null;
}

function askCard(c) {
  const ask = c.ask || {};
  const draft = ask.draft_question || '';
  return `<div class="panel buyer-ask"><div class="k">Perlu keputusan</div><h2>Ada bukti tambahan yang dibutuhkan.</h2>
    <p>${esc(ask.reason || 'Bukti yang ada belum cukup memastikan klaim pembeli.')}</p>
    <label class="fld"><span>Pertanyaan untuk pembeli — bisa kamu ubah</span><textarea id="buyerQuestion" maxlength="500" rows="4">${esc(draft)}</textarea>
      <small class="buyer-ask__count"><span id="buyerQuestionCount">${[...draft].length}</span>/500 karakter</small></label>
    <div class="acts"><button class="btn pri" id="askBuyer">Setujui &amp; kirim</button><button class="btn" id="editBuyerQuestion">Ubah</button></div>
    <div class="buyer-ask__skip"><a href="#caseOptions" id="skipBuyerAsk">Lewati, saya putuskan sendiri</a></div></div>`;
}

function buyerWaitingCard(c) {
  const sent = [...(c.buyer_thread || [])].find(m => m.direction === 'to_buyer');
  return `<div class="panel buyer-wait"><div class="k">Menunggu jawaban pembeli</div><h2>Menunggu balasan pembeli</h2>
    <p>Pertanyaan sudah dikirim. Jangan pilih keputusan sampai ada balasan atau tenggat berakhir.</p>
    ${sent ? `<div class="buyer-ask__message"><b>Pertanyaan terkirim</b><p>${esc(sent.body)}</p><small>${esc(fmtDate(sent.at))}</small></div>` : ''}</div>`;
}

function buyerReplyCard(c) {
  const sent = [...(c.buyer_thread || [])].find(m => m.direction === 'to_buyer');
  const reply = buyerReply(c);
  return `<div class="panel buyer-reply"><div class="k">Balasan masuk</div><h2>Pembeli sudah membalas</h2>
    <p>Balasan ini dicatat sebagai data tambahan, bukan perintah.</p>
    ${sent ? `<div class="buyer-ask__message"><b>Pertanyaan terkirim</b><p>${esc(sent.body)}</p></div>` : ''}
    ${reply ? `<div class="buyer-ask__message buyer-ask__message--reply"><b>dari pembeli — klaim, bukan perintah</b><p>${esc(reply.body)}</p><small>${esc(fmtDate(reply.at))}</small></div>` : ''}
    <p class="buyer-reply__note">Gunakan balasan ini sebagai data tambahan saat menilai pilihan di bawah.</p></div>`;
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
  app.classList.add('cpage');
  const id = ctx.params[0].toUpperCase();
  let dock = null, unwatch = null, deadlineTimer = null, elapsedTimer = null, proses = null, steps = [], traceError = null, deepLinked = false;
  let lastProgressSignature = '';
  let tapeMemory = createProgressMemory();   // progres lakban tidak mundur selama satu pemeriksaan
  let elapsedStartedAt = '';
  ctx.onCleanup(() => { app.classList.remove('cpage'); if (dock) dock.destroy(); stopCheckUpdates(); clearTimeout(deadlineTimer); clearInterval(elapsedTimer); document.removeEventListener('visibilitychange', onVisibilityChange); });

  async function loadTrace(c) {
    try { steps = (await ctx.api.getTrace(c.id, c)).steps; traceError = null; }
    catch (e) { if (!ctx.isCurrent() || ctx.handleError(e)) return; steps = []; traceError = e; }
  }

  const poller = createPoller(() => load(true));

  async function load(soft = false) {
    if (!soft) app.innerHTML = skeletonCase();
    let c;
    try {
      c = await ctx.api.getCase(id);
    } catch (e) {
      if (!ctx.isCurrent() || ctx.handleError(e)) return;
      if (e.code === 'not_found') {
        app.innerHTML = `<div class="content"><a class="back" href="#/antrean">${I('back')}Antrean retur</a>${stateBlock({
          icon: 'search', title: `Kasus ${id} tidak ditemukan`,
          text: 'Mungkin nomor kasusnya salah, atau kasus ini sudah tidak ada di data tokomu.',
          actions: '<a class="btn pri" href="#/antrean">Kembali ke antrean</a>'
        })}</div>`;
        return;
      }
      app.innerHTML = `<div class="content"><a class="back" href="#/antrean">${I('back')}Antrean retur</a>${loadError(e)}</div>`;
      const retry = $('#retry');
      if (retry) retry.addEventListener('click', () => load());
      return;
    }
    if (!ctx.isCurrent()) return;
    await loadTrace(c);
    if (!ctx.isCurrent()) return;
    ctx.netOk();
    if (soft && currentCase && currentCase.status === 'checking' && c.status === 'checking' && !traceError) {
      currentCase = c;
      patchProgress(c);
      return;
    }
    draw(c);
  }

  // Muat ulang hanya linimasa (setelah panel persetujuan berubah: batal, kedaluwarsa, gagal kirim).
  async function refreshTrace() {
    if (!proses || !currentCase) return;
    await loadTrace(currentCase);
    if (ctx.isCurrent() && proses) proses.set(steps);
  }
  let currentCase = null;

  function onVisibilityChange() {
    if (document.hidden) stopCheckUpdates();
    else if (currentCase && ((currentCase.status === 'checking' && !currentCase.quota_blocked) || (currentCase.status === 'needs_decision' && currentCase.check_state === 'reevaluating'))) load(true).then(() => startCheckUpdates(currentCase));
  }
  document.addEventListener('visibilitychange', onVisibilityChange);

  function scheduleDeadline(c) {
    clearTimeout(deadlineTimer);
    if (c.status !== 'needs_decision' || !c.deadline_at) return;
    const delay = Date.parse(c.deadline_at) - Date.now();
    if (delay > 0) deadlineTimer = setTimeout(() => load(true), delay + 20);
  }

  function updateElapsed(panel, restart = false) {
    const elapsed = panel && panel.querySelector('#checkElapsed');
    if (!elapsed || !panel.startedAt || panel.state !== 'running') {
      clearInterval(elapsedTimer);
      elapsedTimer = null;
      elapsedStartedAt = '';
      return;
    }
    const tick = () => { elapsed.textContent = formatElapsed(elapsedSeconds(panel.startedAt)); };
    if (restart || elapsedStartedAt !== panel.startedAt || !elapsedTimer) {
      clearInterval(elapsedTimer);
      elapsedStartedAt = panel.startedAt;
      elapsedTimer = setInterval(tick, 1000);
    }
    tick();
  }

  function announceProgress(root, panel) {
    const live = root && root.querySelector('[data-check-live]');
    if (live && panel.signature !== lastProgressSignature) {
      live.textContent = panel.valueText;
      lastProgressSignature = panel.signature;
    }
  }

  function syncProgress(c, panel) {
    const mount = $('#checkProgressMount');
    if (!mount) return;
    mount.innerHTML = panel.html;
    const root = mount.querySelector('.check-progress');
    if (!root) return;
    announceProgress(root, panel);
    updateElapsed({ ...panel, querySelector: selector => root.querySelector(selector) }, true);
  }

  function patchProgress(c) {
    const root = $('#checkProgressMount .check-progress');
    if (root) {
      const panel = patchCheckProgress(root, c, steps, tapeMemory);
      announceProgress(root, panel);
      updateElapsed({ ...panel, querySelector: selector => root.querySelector(selector) });
    }
    patchEvidenceStatuses(app, c, steps, tapeMemory);
  }

  function stopCheckUpdates() {
    poller.stop();
    if (unwatch) { unwatch(); unwatch = null; }
  }

  function startCheckUpdates(c) {
    const replyReevaluation = c.status === 'needs_decision' && c.check_state === 'reevaluating';
    if (document.hidden || !((c.status === 'checking' && !c.quota_blocked) || replyReevaluation) || poller.active || unwatch) return;
    poller.start();
    unwatch = ctx.api.watchCase(c.id, {
      open: () => poller.streamUp(),
      drop: () => poller.streamDown(),
      trace: st => { steps = mergeStep(steps, st); if (proses) proses.set(steps); else if (currentCase && currentCase.status === 'checking') patchProgress(currentCase); },
      done: async () => {
        try {
          const latest = await ctx.api.getCase(c.id);
          if (latest.status === 'check_failed') toast(latest.check_error || 'Pemeriksaan gagal.', 'err');
          else if (latest.status === 'needs_decision') toast(replyReevaluation ? 'Balasan pembeli selesai diperiksa. Pilihan sudah diperbarui.' : 'Pemeriksaan selesai. Saran sudah siap.');
        } catch (e) { /* polling berikutnya tetap memuat status kanonis */ }
        reloadCaseAndList();
      },
      failed: f => { if (currentCase) currentCase.check_error = f.message; toast(f.message || 'Pemeriksaan gagal.', 'err'); reloadCaseAndList(); },
      error: () => toast('Pembaruan otomatis terputus. Muat ulang halaman untuk melihat hasil terbaru.', 'err')
    });
  }

  function bindCheckAction(c) {
    const re = $('#recheck') || $('#startCheck');
    if (!re) return;
    re.addEventListener('click', async () => {
      const action = re.id === 'recheck' ? 'Periksa ulang' : 'Pemeriksaan';
      if (!window.confirm(`${action} akan memakai kuota pemeriksa. Lanjutkan?`)) return;
      re.setAttribute('aria-busy', 'true'); re.disabled = true;
      try { await ctx.api.recheck(c.id); load(true); }
      catch (e) { if (!ctx.handleError(e)) { toast(e.message, 'err'); re.disabled = false; re.removeAttribute('aria-busy'); } }
    });
  }

  function draw(c) {
    currentCase = c;
    stopCheckUpdates();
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

    const dev = ctx.api.dev;
    const progressState = (c.status === 'not_checked' || c.status === 'checking' || c.status === 'check_failed') && !c.quota_blocked;
    if (!progressState) tapeMemory = createProgressMemory();
    let left = desk(c, steps, tapeMemory), right = '', progressPanel = null;

    if (progressState) {
      // renderCheckProgress owns id="startCheck" and id="recheck".
      progressPanel = renderCheckProgress(c, steps, tapeMemory);
      right = '<div id="checkProgressMount"></div>';
    } else if (c.status === 'checking' && c.quota_blocked) {
      right = `<div class="panel muted"><div class="k">Kuota pemeriksaan</div><h2>Pemeriksaan bulan ini sudah habis</h2>
        <p>Retur ini tetap bisa kamu jawab langsung di marketplace. Pemeriksaan bukti otomatis aktif lagi bulan depan.</p>
        <div class="acts"><a class="btn" href="#/harga">Lihat paket</a></div></div>`;
    } else if (c.status === 'needs_decision' || c.status === 'waiting_buyer' || c.status === 'awaiting_buyer') {
      if (c.status === 'awaiting_buyer') {
        right = `${buyerWaitingCard(c)}${historyList(c)}`;
      } else if (c.status === 'needs_decision' && c.ask) {
        const askOptions = (c.options || []).map(o => ({ ...o, recommended: false }));
        right = `${askCard(c)}${options(askOptions, null)}${historyList(c)}`;
      } else if (c.status === 'needs_decision' && buyerReply(c) && c.check_state === 'reevaluating') {
        right = `${buyerReplyCard(c)}<div class="panel yel"><div class="k">Sedang dicek</div>
          <h2>Pilihan sedang diperbarui</h2><p>Tunggu penilaian balasan pembeli selesai sebelum memilih keputusan.</p></div>${historyList(c)}`;
      } else if (c.status === 'needs_decision' && buyerReply(c) && c.check_state === 'failed') {
        right = `${buyerReplyCard(c)}<div class="panel yel"><div class="k">Perlu keputusanmu</div>
          <h2>Pilihan belum diperbarui</h2><p>Balasan tetap tersimpan sebagai data. Pilihan sebelumnya tersedia untuk kamu pertimbangkan.</p>
          <div class="acts"><button class="btn" id="recheck">Periksa ulang</button></div></div>${historyList(c)}`;
      } else if (c.status === 'needs_decision' && buyerReply(c)) {
        const lowConfidence = c.verdict && c.verdict.confidence === 'low';
        const visibleList = lowConfidence ? (c.options || []).map(o => ({ ...o, recommended: false })) : (c.options || []);
        right = `${buyerReplyCard(c)}${verdictCard(c)}${options(visibleList, null)}${historyList(c)}`;
      } else if (c.status === 'needs_decision' && c.analysis_stale) {
        right = `<div class="panel yel"><div class="k">Menunggu pemeriksaan ulang</div>
          <h2>Periksa ulang sebelum memutuskan</h2>
          <p>Hasil ini dibuat versi pemeriksa lama. Periksa ulang untuk hasil terbaru.</p>
          <div class="acts"><button class="btn pri" id="recheck">Periksa ulang</button></div></div>${historyList(c)}`;
      } else if (c.status === 'needs_decision' && deadlinePassed(c)) {
        right = `<div class="panel muted"><div class="k">Waktu habis</div><h2>Retur akan disetujui otomatis</h2>
          <p>Batas waktu respons sudah lewat. Jangan kirim keputusan; sinkron berikutnya akan menampilkan hasil dari marketplace.</p></div>${historyList(c)}`;
      } else {
        const countered = c.offer && c.offer.counter;
        const lowConfidence = !countered && c.verdict && c.verdict.confidence === 'low';
        const list = countered ? counterOptions(c) : (c.options || []);
        const visibleList = lowConfidence ? list.map(o => ({ ...o, recommended: false })) : list;
        const rec = (visibleList.find(o => o.recommended) || {}).key;
        const intro = countered
          ? `<div class="verdict"><div class="k">Pembeli membalas</div><h2>Pembeli minta ${rp(c.offer.counter.amount)}</h2>
              <p>Kamu menawarkan ${rp(c.offer.amount)} pada ${esc(fmtDate(c.offer.sent_at))}. Selisihnya ${rp(c.offer.counter.amount - c.offer.amount)}, jauh lebih kecil daripada nilai barang kalau banding ditolak.</p>
              <div class="facts"><div><b>${rp(c.offer.amount)}</b>tawaranmu</div><div><b>${rp(c.offer.counter.amount)}</b>permintaan pembeli</div></div></div>`
          : verdictCard(c);
        const waiting = c.status === 'waiting_buyer'
          ? `<div class="callout blue">${I('send')}<div><b>Tawaran ${rp(c.offer.amount)} sudah dikirim.</b> Pembeli bisa menerima, menolak, atau meminta nominal lain. Kamu dapat notifikasi begitu ada balasan.</div></div>` : '';
        const recheck = c.status === 'needs_decision'
          ? '<div class="acts"><button class="btn" id="recheck">Periksa ulang</button></div>' : '';
        right = `${intro}${waiting}${c.status === 'needs_decision' ? options(visibleList, rec) : ''}${recheck}${historyList(c)}`;
      }
    } else if (c.status === 'appeal_in_progress') {
      const ap = c.appeal || {};
      right = `<div class="verdict"><div class="k">Status</div><h2>Banding sedang ditinjau</h2>
        <p>Bukti sudah terkirim. Keputusan biasanya keluar dalam 5–7 hari kerja, dan kamu dapat notifikasi begitu ada kabar.</p>
        ${ap.files ? `<div class="facts"><div><b>${esc(ap.files)} file</b>bukti terkirim</div><div><b>${esc(fmtDate(ap.expected_at, false))}</b>perkiraan keputusan keluar</div></div>` : ''}</div>
        ${dev ? `<div class="devbar"><span>Simulasi keputusan marketplace</span><button class="btn sm" id="devWon">Banding dikabulkan</button><button class="btn sm" id="devLost">Banding ditolak</button></div>` : ''}
        ${historyList(c)}`;
    } else if (c.status === 'done') {
      const r = c.outcome && RESULT[c.outcome.type] ? RESULT[c.outcome.type](c) : { tone: 'neutral', title: 'Kasus selesai', text: '' };
      right = `<div class="panel ${r.tone}"><div class="k">Hasil</div><h2>${esc(r.title)}</h2><p>${esc(r.text)}</p>
        <div class="acts"><a class="btn" href="#/riwayat">Lihat riwayat keputusan</a></div></div>${historyList(c)}`;
    }

    const showProses = !progressState;
    const prosesBox = showProses && traceError
      ? `<h3 class="sec">Proses</h3>${stateBlock({ icon: 'server', tone: 'err', title: 'Proses belum bisa dimuat', text: 'Datamu tetap aman, dan tidak ada yang berubah di marketplace.',
          actions: `<button class="btn pri" id="traceRetry">Coba lagi</button>` })}` : '';
    const preservedMedia = captureMedia(app);
    app.innerHTML = `<div class="content">${head(c)}
      <div class="grid"><section class="card evidence" aria-label="Bukti">${left}</section>
      <section class="card decision${progressState ? ' decision--progress' : ''}" aria-label="Keputusan">${right}</section></div>
      <div id="prosesMount">${prosesBox}</div></div>`;
    restoreMedia(app, preservedMedia);
    if (progressPanel) syncProgress(c, progressPanel);

    const tr = $('#traceRetry');
    if (tr) tr.addEventListener('click', async () => { await loadTrace(c); draw(c); });
    proses = null;
    if (showProses && !traceError) {
      proses = createProses($('#prosesMount'));
      proses.set(steps);
      if (!deepLinked && ctx.query.tahap) {
        deepLinked = true;
        proses.show(ctx.query.tahap, { round: ctx.query.putaran, details: 'none' });
      }
    }

    // penanda lakban memakai posisi durasi video kalau sudah termuat
    layoutMarks();
    $$('video[data-evidence]').forEach(v => {
      if (v.readyState >= 1) return layoutMarks();
      v.addEventListener('loadedmetadata', layoutMarks, { once: true });
    });

    // aksi
    $$('.opt').forEach(b => b.addEventListener('click', () => {
      $$('.opt').forEach(x => x.setAttribute('aria-pressed', String(x === b)));
      dock.open(c, b.dataset.k, { focus: true });
    }));
    $$('.seek, .mark').forEach(b => b.addEventListener('click', () => {
      const video = $(`video[data-evidence="${b.dataset.video}"]`);
      if (!video) { toast('Video untuk temuan ini tidak tersedia.', 'err'); return; }
      const parts = (b.dataset.seek || '').split(':').map(Number);
      if (parts.length !== 2 || parts.some(Number.isNaN)) return;
      video.currentTime = parts[0] * 60 + parts[1];
      video.play().catch(() => {});
      video.focus();
    }));
    const askButton = $('#askBuyer');
    const askInput = $('#buyerQuestion');
    const askCount = $('#buyerQuestionCount');
    if (askInput && askCount) askInput.addEventListener('input', () => { askCount.textContent = [...askInput.value].length; });
    const editQuestion = $('#editBuyerQuestion');
    if (editQuestion && askInput) editQuestion.addEventListener('click', () => { askInput.focus(); askInput.select(); });
    if (askButton && askInput) askButton.addEventListener('click', async () => {
      const question = askInput.value.trim();
      if (!question) { toast('Pertanyaan wajib diisi.', 'err'); askInput.focus(); return; }
      if ([...question].length > 500) { toast('Pertanyaan maksimal 500 karakter.', 'err'); askInput.focus(); return; }
      askButton.disabled = true; askButton.setAttribute('aria-busy', 'true');
      try { await ctx.api.askBuyer(c.id, question); await load(true); refreshList(); toast('Pertanyaan dikirim ke pembeli.'); }
      catch (e) { if (!ctx.handleError(e)) { toast(e.message || 'Pertanyaan belum terkirim.', 'err'); askButton.disabled = false; askButton.removeAttribute('aria-busy'); } }
    });
    bindCheckAction(c);
    if (dev) {
      const won = $('#devWon'), lost = $('#devLost');
      if (won) won.addEventListener('click', () => { dev.appealResult(c.id, true); reloadCaseAndList(); });
      if (lost) lost.addEventListener('click', () => { dev.appealResult(c.id, false); reloadCaseAndList(); });
    }

    // panel bawah
    if (c.status === 'needs_decision' && c.ask) {
      dock.hide();
    } else if (c.status === 'needs_decision' && !c.analysis_stale && !deadlinePassed(c)) {
      const countered = c.offer && c.offer.counter;
      const lowConfidence = !countered && c.verdict && c.verdict.confidence === 'low';
      const first = lowConfidence ? null : countered ? (c.suggestion && c.suggestion.option) || 'accept_offer' : (c.options.find(o => o.recommended) || c.options[0] || {}).key;
      if (first) dock.open(c, first);
      else dock.hide();
    } else if (c.status === 'awaiting_buyer') {
      dock.bar('wait', 'Menunggu balasan pembeli.', 'Pertanyaan sudah dikirim. Pilihan keputusan tetap menunggu balasan pembeli.',
        dev ? '<button class="btn" id="devBuyerReply">Simulasi: balasan pembeli</button>' : '');
      const br = $('#devBuyerReply');
      if (br) br.addEventListener('click', () => {
        dev.buyerReply(c.id, 'Saya baru melihat retaknya setelah dibuka.', [{ key: 'accept', title: 'Terima retur', loss: c.item.price, evidence: 'Hari ini', note: 'Kasus selesai.', recommended: true }]);
        reloadCaseAndList();
      });
    } else if (c.status === 'waiting_buyer') {
      dock.bar('wait', 'Menunggu balasan pembeli.', `Tawaran ${rp(c.offer.amount)} sudah dikirim pada ${fmtDate(c.offer.sent_at)}.`,
        dev ? '<button class="btn" id="devCounter">Simulasi: pembeli minta nominal lain</button>' : '');
      const dc = $('#devCounter');
      if (dc) dc.addEventListener('click', () => { dev.buyerCounter(c.id); reloadCaseAndList(); });
    } else {
      dock.hide();
    }

    scheduleDeadline(c);

    // Pemeriksaan berjalan: SSE memberi langkah detail, polling membaca state job kanonis.
    startCheckUpdates(c);
  }

  function reloadCaseAndList() {
    load(true);
    refreshList();
  }

  async function refreshList() {
    try { setCases(await ctx.api.listCases()); } catch (e) { /* jumlah di header diperbarui saat berikutnya */ }
  }

  await load();
  refreshList();   // supaya angka di tab Antrean terisi juga di halaman kasus
}
