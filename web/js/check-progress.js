import { esc, mmss } from './ui.js';

const GENERIC_FAILURE = /pemeriksaan berhenti/i;
const PAD = n => String(n).padStart(2, '0');

export function checkProgressState(c, steps = []) {
  if (c.status === 'not_checked') return 'idle';
  if (c.status === 'check_failed') return 'failed';
  if (c.status === 'checking' && (c.check_retry_at || String(c.check_state || '').startsWith('waiting') || /tertunda/i.test(c.check_error || ''))) return 'waiting';
  if (c.status === 'checking') return 'running';
  return steps.some(s => s.status === 'running') ? 'running' : 'idle';
}

function key(s) {
  return `${s.round || 1}.${s.stage}.${s.step}`;
}

function latestSteps(steps) {
  const latest = new Map();
  (steps || []).forEach(s => {
    const prev = latest.get(key(s));
    if (!prev || (s.attempt || 1) >= (prev.attempt || 1)) latest.set(key(s), s);
  });
  return [...latest.values()];
}

function kindOf(s) {
  const tool = String(s.tool || '').toLowerCase();
  const label = String(s.label || '').toLowerCase();
  if (s.stage === 1 || tool.startsWith('returns.get_') || tool.startsWith('orders.')) return 'data';
  if (tool === 'evidence.open_packing_video' || label.includes('packing')) return 'packing';
  if (tool === 'evidence.open_buyer_evidence' || label.includes('unboxing pembeli')) return 'buyer';
  if (tool.includes('extract_frames') || label.includes('potongan video')) return 'prepare';
  if (s.stage === 3 || s.kind === 'analyze' || tool.startsWith('vision.') || tool.startsWith('policy.') || tool.startsWith('options.')) return 'compare';
  return s.stage === 2 ? 'compare' : 'data';
}

function groupStatus(records, state) {
  if (records.some(s => s.status === 'failed')) return 'failed';
  if (records.some(s => s.status === 'running')) return 'running';
  if (records.some(s => s.status === 'waiting')) return 'waiting';
  if (records.some(s => s.status === 'queued')) return state === 'waiting' ? 'waiting' : 'pending';
  if (records.length && records.every(s => s.status === 'done' || s.status === 'skipped')) return 'done';
  return 'pending';
}

function evidenceHasVideo(ev) {
  return !!(ev && /video/i.test(ev.label || ''));
}

function hasVideo(c) {
  return evidenceHasVideo(c.evidence && c.evidence.buyer) || evidenceHasVideo(c.evidence && c.evidence.seller);
}

function resultOf(records) {
  const current = [...records].reverse().find(s => s.result_ringkas);
  return current ? current.result_ringkas : '';
}

function failureKind(records) {
  const failed = [...records].reverse().find(s => s.status === 'failed' && !GENERIC_FAILURE.test(s.label || ''));
  return failed ? kindOf(failed) : '';
}

function activeKind(records) {
  const active = [...records].reverse().find(s => s.status === 'running')
    || [...records].reverse().find(s => ['queued', 'waiting'].includes(s.status));
  return active ? kindOf(active) : '';
}

function checkStepKind(step) {
  if (step === 'uploading') return 'prepare';
  if (step === 'matching' || step === 'calculating') return 'compare';
  if (step === 'received' || step === 'queued') return 'data';
  return '';
}

// Ingatan satu pemeriksaan: segmen yang sudah selesai tetap selesai dan posisi aktif tidak mundur
// (snapshot trace yang telat atau langkah packing yang aktif lagi tidak boleh menurunkan angka X/Y).
// Direset hanya saat pemeriksaan baru dimulai: belum dicek, mulai lagi setelah gagal, atau check_started_at berganti.
export function createProgressMemory() {
  return { done: new Set(), activeIndex: 0, state: '', startedAt: '' };
}

function applyMemory(mem, c, state, segments, activeIndex) {
  const startedAt = c.check_started_at || '';
  if (state === 'idle' || (mem.state === 'failed' && state !== 'failed') || (mem.startedAt && startedAt && startedAt !== mem.startedAt)) {
    mem.done.clear();
    mem.activeIndex = 0;
  }
  mem.state = state;
  if (startedAt) mem.startedAt = startedAt;
  if (state === 'idle') return activeIndex;
  segments.forEach(s => {
    if (s.status === 'done') mem.done.add(s.id);
    else if (s.status !== 'failed' && mem.done.has(s.id)) s.status = 'done';
  });
  mem.activeIndex = Math.min(segments.length - 1, Math.max(activeIndex, mem.activeIndex));
  return mem.activeIndex;
}

export function progressSegments(c, steps = [], memory = null) {
  const state = checkProgressState(c, steps);
  const rows = latestSteps(steps);
  const byKind = kind => rows.filter(s => kindOf(s) === kind);
  const segments = [];
  const add = (kind, name, records, id = kind) => segments.push({ id, kind, name, records, status: groupStatus(records, state), detail: resultOf(records) });

  add('data', 'Ambil data retur', byKind('data'));
  if (state !== 'idle' || hasVideo(c) || byKind('prepare').length) {
    const records = byKind('prepare');
    const step = String(c.check_step || '');
    const status = step === 'uploading' ? 'running' : ['matching', 'calculating', 'done'].includes(step) ? 'done' : groupStatus(records, state);
    add('prepare', 'Siapkan video', records);
    segments[segments.length - 1].status = status;
  }

  const packing = byKind('packing');
  if (packing.length || evidenceHasVideo(c.evidence && c.evidence.seller)) add('packing', 'Lihat video packing', packing);

  const buyers = byKind('buyer');
  if (buyers.length) {
    buyers.forEach((records, i) => add('buyer', i ? `Lihat video unboxing pembeli ${i + 1}` : 'Lihat video unboxing pembeli', [records], `buyer-${i + 1}`));
  } else if (evidenceHasVideo(c.evidence && c.evidence.buyer)) {
    add('buyer', 'Lihat video unboxing pembeli', []);
  }

  const compare = byKind('compare');
  add('compare', 'Bandingkan dan hitung pilihan', compare);

  const failed = failureKind(rows);
  const active = activeKind(rows) || checkStepKind(c.check_step);
  let activeIndex = segments.findIndex(s => s.kind === (state === 'failed' ? failed : active));
  if (activeIndex < 0) activeIndex = segments.findIndex(s => ['running', 'waiting'].includes(s.status));
  if (activeIndex < 0 && state === 'failed') activeIndex = segments.findIndex(s => s.status === 'failed');
  if (activeIndex < 0 && state !== 'idle') activeIndex = segments.findIndex(s => s.status === 'pending');
  if (activeIndex < 0) activeIndex = 0;
  // Video sudah sedang dilihat berarti persiapannya lewat; server tidak selalu sempat melaporkan langkah itu.
  const prepare = segments.findIndex(s => s.kind === 'prepare');
  if (['running', 'waiting'].includes(state) && prepare >= 0 && activeIndex > prepare && segments[prepare].status === 'pending') segments[prepare].status = 'done';
  if (memory) activeIndex = applyMemory(memory, c, state, segments, activeIndex);

  const activeSegment = segments[activeIndex] || segments[0];
  const done = segments.filter(s => s.status === 'done').length;
  const valueNow = state === 'idle' ? 0 : activeIndex + 1;
  const valueText = state === 'idle'
    ? 'Belum dimulai'
    : `Langkah ${activeIndex + 1} dari ${segments.length}: ${activeSegment.name}`;
  const currentStep = [...rows].reverse().find(s => s.status === 'running')
    || [...rows].reverse().find(s => ['queued', 'waiting'].includes(s.status))
    || (state === 'failed' ? [...rows].reverse().find(s => s.status === 'failed' && !GENERIC_FAILURE.test(s.label || '')) : null);
  const startedAt = currentStep && currentStep.started_at ? currentStep.started_at : c.check_started_at;
  const signature = `${state}:${activeIndex}:${activeSegment.id}:${activeSegment.status}:${segments.length}`;
  return { state, segments, activeIndex, activeSegment, done, valueNow, valueText, currentStep, startedAt, signature };
}

export function elapsedSeconds(startedAt, now = Date.now()) {
  if (!startedAt) return 0;
  const at = Date.parse(startedAt);
  return Number.isFinite(at) ? Math.max(0, Math.floor((now - at) / 1000)) : 0;
}

export function formatElapsed(seconds) {
  return mmss(Math.max(0, Number(seconds) || 0));
}

export function formatRetryTime(iso) {
  const d = new Date(iso);
  if (!Number.isFinite(d.getTime())) return '';
  return `${PAD(d.getHours())}.${PAD(d.getMinutes())}`;
}

function viewedStatus(kind, c, steps, memory) {
  const p = progressSegments(c, steps, memory);
  const state = p.state;
  const segment = p.segments.find(s => s.kind === kind && (kind !== 'buyer' || s.records.length));
  const records = segment ? segment.records.flat() : [];
  const seen = records.some(s => s.status === 'done' || s.status === 'skipped');
  const failed = segment && segment.status === 'failed';
  if (state === 'idle') return 'Menunggu dilihat';
  if (failed) return 'Tidak berhasil diperiksa';
  if (segment && segment.status === 'running') return 'Sedang dilihat…';
  if (segment && segment.status === 'waiting' && !seen) return 'Menunggu dilihat';
  if (seen) return `Sudah dilihat · ${Array.isArray(c.findings) ? c.findings.length : 0} temuan`;
  if (state === 'failed' && p.activeSegment && p.activeSegment.kind === kind) return 'Tidak berhasil diperiksa';
  return 'Menunggu dilihat';
}

export function evidenceCardStatus(side, c, steps, memory = null) {
  return viewedStatus(side === 'seller' ? 'packing' : 'buyer', c, steps, memory);
}

function panelTitle(p) {
  return p.state === 'running'
    ? (p.currentStep && p.currentStep.label) || 'Menyiapkan pemeriksaan'
    : p.state === 'waiting' ? 'Menunggu pemeriksa tersedia'
      : p.state === 'failed' ? (p.currentStep && p.currentStep.label) || 'Pemeriksaan berhenti di tengah jalan'
        : 'Bukti belum dicek';
}

function panelEyebrow(state) {
  return { running: 'Sedang dicek', waiting: 'Pemeriksaan tertunda', failed: 'Pemeriksaan berhenti', idle: 'Belum dicek' }[state];
}

function panelMessage(c, p) {
  const retryAt = formatRetryTime(c.check_retry_at);
  return p.state === 'waiting'
    ? retryAt ? `Pemeriksa sedang sibuk. Dicoba lagi otomatis sekitar pukul ${retryAt}.` : (c.check_error || 'Pemeriksaan tertunda. Akan dicoba lagi otomatis.')
    : p.state === 'failed' ? (c.check_error || 'Pemeriksaan tidak berhasil. Coba periksa ulang.') : '';
}

function updateSegmentNode(node, segment, index, activeIndex) {
  node.className = `check-progress__seg check-progress__seg--${segment.status}${index === activeIndex ? ' is-active' : ''}`;
  node.setAttribute('aria-hidden', 'true');
}

function updateStepNode(node, segment, index, activeIndex) {
  node.className = `check-progress__step check-progress__step--${segment.status}${index === activeIndex ? ' is-active' : ''}`;
  node.querySelector('[data-progress-step-name]').textContent = segment.name;
  const detail = node.querySelector('[data-progress-detail]');
  if (segment.detail) {
    if (detail) detail.textContent = segment.detail;
    else {
      const el = node.ownerDocument.createElement('span');
      el.setAttribute('data-progress-detail', '');
      el.className = 'check-progress__detail';
      el.textContent = segment.detail;
      node.append(el);
    }
  } else if (detail) detail.remove();
}

function syncCollection(container, rows, selector, create, update) {
  let nodes = [...container.querySelectorAll(selector)];
  while (nodes.length < rows.length) {
    const node = create(container.ownerDocument);
    container.append(node);
    nodes.push(node);
  }
  while (nodes.length > rows.length) nodes.pop().remove();
  rows.forEach((row, i) => update(nodes[i], row, i));
}

export function patchCheckProgress(root, c, steps = [], memory = null) {
  const p = progressSegments(c, steps, memory);
  root.dataset.checkState = p.state;
  root.querySelector('.check-progress__eyebrow').textContent = panelEyebrow(p.state);
  root.querySelector('h2').textContent = panelTitle(p);
  const tape = root.querySelector('.check-progress__tape');
  tape.setAttribute('aria-valuenow', String(p.valueNow));
  tape.setAttribute('aria-valuemax', String(p.segments.length));
  tape.setAttribute('aria-valuetext', p.valueText);
  root.querySelector('.check-progress__count').textContent = p.state === 'idle' ? `0/${p.segments.length}` : `${p.activeIndex + 1}/${p.segments.length}`;
  syncCollection(root.querySelector('.check-progress__segments'), p.segments, '[data-progress-segment]', doc => {
    const el = doc.createElement('span');
    el.setAttribute('data-progress-segment', '');
    return el;
  }, (node, segment, i) => updateSegmentNode(node, segment, i, p.activeIndex));
  syncCollection(root.querySelector('.check-progress__steps'), p.segments, '[data-progress-step]', doc => {
    const li = doc.createElement('li');
    li.setAttribute('data-progress-step', '');
    li.innerHTML = '<span class="check-progress__dot" aria-hidden="true"></span><span class="check-progress__step-name" data-progress-step-name></span>';
    return li;
  }, (node, segment, i) => updateStepNode(node, segment, i, p.activeIndex));

  const messageText = panelMessage(c, p);
  let message = root.querySelector('.check-progress__message');
  if (messageText) {
    if (!message) {
      message = root.ownerDocument.createElement('p');
      const before = root.querySelector('.check-progress__actions') || root.querySelector('.check-progress__note');
      if (before) before.before(message); else root.append(message);
    }
    message.className = `check-progress__message check-progress__message--${p.state}`;
    message.textContent = messageText;
    if (p.state === 'failed') message.setAttribute('role', 'alert'); else message.removeAttribute('role');
  } else if (message) message.remove();
  return p;
}

export function patchEvidenceStatuses(root, c, steps = [], memory = null) {
  for (const side of ['buyer', 'seller']) {
    const el = root.querySelector(`[data-evidence-status="${side}"]`);
    if (!el) continue;
    el.textContent = evidenceCardStatus(side, c, steps, memory);
    el.classList.add('capsub--status');
  }
}

export function renderCheckProgress(c, steps = [], memory = null) {
  const p = progressSegments(c, steps, memory);
  const { state } = p;
  const running = state === 'running' && p.startedAt;
  const title = panelTitle(p);
  const eyebrow = panelEyebrow(state);
  const count = state === 'idle' ? `0/${p.segments.length}` : `${p.activeIndex + 1}/${p.segments.length}`;
  const tapeClass = state === 'idle' ? ' check-progress__tape--idle' : '';
  const segmentHTML = p.segments.map((s, i) => `<span data-progress-segment class="check-progress__seg check-progress__seg--${s.status}${i === p.activeIndex ? ' is-active' : ''}" aria-hidden="true"></span>`).join('');
  const stepsHTML = p.segments.map((s, i) => `<li data-progress-step class="check-progress__step check-progress__step--${s.status}${i === p.activeIndex ? ' is-active' : ''}">
    <span class="check-progress__dot" aria-hidden="true"></span><span class="check-progress__step-name" data-progress-step-name>${esc(s.name)}</span>${s.detail ? `<span class="check-progress__detail" data-progress-detail>${esc(s.detail)}</span>` : ''}
  </li>`).join('');
  const msg = panelMessage(c, p);
  const action = state === 'failed'
    ? '<button class="btn pri" id="recheck">Periksa ulang</button>'
    : state === 'idle' ? '<button class="btn pri" id="startCheck">Cek sekarang</button>' : '';
  return {
    ...p,
    html: `<div class="check-progress" data-check-state="${state}">
      <div class="check-progress__head"><span class="check-progress__eyebrow">${esc(eyebrow)}</span><h2>${esc(title)}</h2></div>
      <div class="check-progress__tape${tapeClass}" role="progressbar" aria-label="Progres pemeriksaan bukti" aria-valuemin="0" aria-valuenow="${p.valueNow}" aria-valuemax="${p.segments.length}" aria-valuetext="${esc(p.valueText)}">
        <div class="check-progress__segments">${segmentHTML}</div><span class="check-progress__count">${esc(count)}</span>
      </div>
      ${running ? `<div class="check-progress__time"><span><b id="checkElapsed" data-started-at="${esc(p.startedAt)}">${formatElapsed(elapsedSeconds(p.startedAt))}</b> berjalan</span><span>biasanya 1–3 menit</span></div>` : ''}
      <ol class="check-progress__steps">${stepsHTML}</ol>
      ${msg ? `<p class="check-progress__message check-progress__message--${state}"${state === 'failed' ? ' role="alert"' : ''}>${esc(msg)}</p>` : ''}
      ${action ? `<div class="check-progress__actions">${action}</div>` : ''}
      <p class="check-progress__note">Boleh tinggalkan halaman ini. Tidak ada yang dikirim ke marketplace tanpa persetujuanmu.</p>
      <span class="sr" data-check-live aria-live="polite"></span>
    </div>`
  };
}
