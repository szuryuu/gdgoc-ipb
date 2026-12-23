// Bagian "Proses" di halaman kasus: tahap-tahap berurutan, tiap tahap berisi langkah (panggilan tool atau keputusan manusia).
// Bahasa seller di semua teks biasa; nama tool, parameter, dan kode kunci hanya di detail teknis langkah (tertutup bawaan).
import { esc, I } from '../ui.js';
import { groupTrace, withApproval, fmtClock, STEP_WORD, TONE } from '../trace.js';
import { GATE_NAME } from '../plain.js';

const KIND_ICON = { read: 'eye', analyze: 'search', write: 'send', decision: 'user', wait: 'timer' };
const KIND_LABEL = { read: 'Baca', analyze: 'Analisis', write: 'Tulis', decision: 'Keputusan', wait: 'Tunggu' };
const CONF = { high: 'tinggi', medium: 'sedang', low: 'rendah' };

const stepKey = s => `r${s.round || 1}s${s.stage}p${s.step}a${s.attempt || 1}`;
const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;

function techRows(s) {
  const rows = [];
  if (s.gate) rows.push(['Gerbang', `${esc(s.gate)} · ${esc(GATE_NAME[s.gate] || '')}`]);
  if (s.tool) rows.push(['Tool', `<span class="mono">${esc(s.tool)}</span>`]);
  if (s.params_ringkas) rows.push(['Parameter', `<span class="mono">${esc(s.params_ringkas)}</span>`]);
  if (s.result_ringkas) rows.push(['Hasil', esc(s.result_ringkas)]);
  if (s.confidence) rows.push(['Keyakinan', s.confidence === 'low' ? `<span class="tag-yel">Keyakinan rendah</span>` : esc(CONF[s.confidence] || s.confidence)]);
  if (s.payload_hash) rows.push(['Kode persetujuan', `<span class="lockcode">${I('lock')}<span class="code" title="Kode persetujuan penuh: ${esc(s.payload_hash)}">${esc(s.payload_hash.slice(0, 8))}</span></span>`]);
  return rows;
}

function stepHTML(s, detailOpen) {
  const k = stepKey(s), low = s.confidence === 'low' && s.status === 'done';   // keyakinan rendah = perlu penilaian manusia: kuning
  const tone = low ? 'yel' : TONE[s.status] || 'neutral';
  const word = low ? 'Keyakinan rendah' : s.status_text || STEP_WORD[s.status] || s.status;
  const when = s.status === 'waiting' || s.status === 'queued' ? '' : fmtClock(s.finished_at || s.started_at, true);   // menunggu: belum ada waktu kejadian
  return `<li class="step t-${tone}${s.status === 'queued' ? ' queued' : ''}" data-step="${k}">
    <button type="button" class="sp-btn" aria-expanded="${detailOpen}" aria-controls="spd-${k}" data-k="${k}">
      <span class="sp-ic" title="${esc(KIND_LABEL[s.kind] || '')}">${I(KIND_ICON[s.kind] || 'search')}</span>
      <span class="sp-label">${esc(s.label)}<span class="sr">. Detail teknis</span></span>
      <span class="sp-meta"><b class="w-${tone}">${esc(word)}</b>${when ? `<time>${esc(when)}</time>` : ''}</span>
      ${I('down', 'chev')}
    </button>
  </li>`;
}

function stepDetailHTML(s, detailOpen) {
  const k = stepKey(s), rows = techRows(s);
  return `<div class="tech step-detail" id="spd-${k}" ${detailOpen ? '' : 'hidden'}>${rows.length
    ? `<dl>${rows.map(([a, v]) => `<dt>${esc(a)}</dt><dd>${v}</dd>`).join('')}</dl>` : '<p class="s">Tidak ada detail teknis untuk langkah ini.</p>'}</div>`;
}

function stageHTML(st, isOpen) {
  const tone = TONE[st.status] || 'neutral';
  const sum = [st.summary].filter(Boolean).join('');
  const joiner = st.status === 'failed' ? ' ' : ' · ';
  return `<li class="stage st-${tone}${st.status === 'pending' ? ' pend' : ''}" id="st-${st.key}" data-stage="${st.key}">
    <button type="button" class="st-btn" aria-expanded="${isOpen}" aria-controls="stb-${st.key}" data-k="${st.key}">
      <span class="step__dot" aria-hidden="true"></span>
      <span class="st-t"><span class="st-title">${st.no}. ${esc(st.label)}</span>
        <span class="st-sum"><b class="w-${tone}">${esc(st.word)}</b>${sum ? `${joiner}${esc(sum)}` : ''}${st.lowConfidence ? ' <span class="tag-yel">Keyakinan rendah</span>' : ''}</span></span>
      ${I('down', 'chev')}
    </button>
  </li>`;
}

// Isi tahap di luar grid titik (lebar penuh di bawahnya); buka/tutup lewat aria-controls.
function stageBody(st, isOpen, detail) {
  const body = st.steps.length
    ? `<ul class="steps">${st.steps.map(s => stepHTML(s, !!detail[stepKey(s)])).join('')}</ul>`
    : '<p class="st-empty">Belum ada langkah.</p>';
  return `<div class="st-body" id="stb-${st.key}" ${isOpen ? '' : 'hidden'}>${body}</div>`;
}

// "3 dari 6 tahap selesai, sekarang di Keputusanmu": ringkasan putaran terakhir untuk kepala bagian yang bisa dilipat di HP.
export function foldSummary(rounds) {
  const rd = rounds[rounds.length - 1];
  const done = rd.stages.filter(s => s.status === 'done' || s.status === 'skipped').length;
  const now = rd.stages.find(s => !['done', 'skipped'].includes(s.status) && s.status !== 'pending') || rd.stages.find(s => s.status === 'pending');
  const head = rounds.length > 1 ? `Putaran ${rd.round}: ` : '';
  return `${head}${done} dari ${rd.stages.length} tahap selesai${done === rd.stages.length ? '' : now ? `, sekarang di ${now.label}` : ''}`;
}

export function createProses(mount) {
  let steps = [], approval = null, option = null, folded = false;
  const open = {}, detail = {};

  function view() {
    return groupTrace(approval ? withApproval(steps, approval, option) : steps);
  }

  function draw() {
    const active = document.activeElement && mount.contains(document.activeElement) ? document.activeElement.dataset.k : null;
    const rounds = view();
    const list = rounds.map(rd => `<li class="round">${rd.title ? `<div class="round-h">${esc(rd.title)}</div>` : ''}
      <ul class="stages">${rd.stages.map(st => stageHTML(st, open[st.key] ?? st.open)).join('')}</ul>
      <div class="st-bodies">${rd.stages.map(st => stageBody(st, open[st.key] ?? st.open, detail)).join('')}</div></li>`).join('');
    const details = rounds.flatMap(rd => rd.stages.flatMap(st => st.steps.map(s => stepDetailHTML(s, !!detail[stepKey(s)])))).join('');
    mount.innerHTML = `<section class="card proses${folded ? ' folded' : ''}" aria-label="Proses">
      <h3 class="sec proses-h">Proses</h3>
      <button type="button" class="fold" aria-expanded="${!folded}" aria-controls="prosesBody">
        <span class="fold-t"><b>Proses</b><span>${esc(foldSummary(rounds))}</span></span>${I('down', 'chev')}</button>
      <div class="proses-body" id="prosesBody"><div class="stages-card"><ul class="rounds">${list}</ul>${details}</div></div></section>`;
    if (active) { const el = mount.querySelector(`[data-k="${CSS.escape(active)}"]`); if (el) el.focus(); }
  }

  function toggle(btn, map) {
    const k = btn.dataset.k, was = btn.getAttribute('aria-expanded') === 'true';
    map[k] = !was;
    btn.setAttribute('aria-expanded', String(!was));
    const body = document.getElementById(btn.getAttribute('aria-controls'));
    if (body) body.hidden = was;
  }

  mount.addEventListener('click', e => {
    const st = e.target.closest('.st-btn'), sp = e.target.closest('.sp-btn'), fold = e.target.closest('.fold');
    if (st) toggle(st, open);
    else if (sp) toggle(sp, detail);
    else if (fold) {
      folded = !folded;
      fold.setAttribute('aria-expanded', String(!folded));
      mount.querySelector('.proses').classList.toggle('folded', folded);
    }
  });

  return {
    set(next) { steps = next || []; draw(); },
    setApproval(ap, opt) { approval = ap; option = opt; draw(); },
    // Buka tahap (dan, kalau diminta, detail teknis langkah yang menunggu persetujuan atau semua langkahnya), lalu gulir dan fokus ke sana.
    show(no, { round, details = 'waiting' } = {}) {
      const rounds = view();
      const rd = (round && rounds.find(r => r.round === Number(round))) || rounds[rounds.length - 1];
      const st = rd.stages.find(s => s.no === Number(no));
      if (!st) return false;
      folded = false;
      open[st.key] = true;
      const pick = details === 'all' ? st.steps : details === 'waiting' ? st.steps.filter(s => s.status === 'queued' || s.status === 'waiting') : [];
      pick.forEach(s => { detail[stepKey(s)] = true; });
      draw();
      const target = mount.querySelector(`.st-btn[data-k="${st.key}"]`);
      if (target) {
        target.scrollIntoView({ block: 'start', behavior: reduced() ? 'auto' : 'smooth' });
        target.focus({ preventScroll: true });
      }
      return true;
    },
    summary() { return foldSummary(view()); },
    rounds: view
  };
}
