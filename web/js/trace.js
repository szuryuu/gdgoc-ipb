// Linimasa "Proses" per kasus: bentuk data -> tahap siap tampil. Bentuk data: docs/API.md, bagian "DRAF: trace kasus".
// Satu catatan = satu langkah (panggilan tool atau keputusan manusia). Tahap dan putaran dihitung dari catatan, tidak disimpan.
import { fmtDate, rp } from './ui.js';
import { OPTION_NAME, GATE_NAME } from './plain.js';

export const STAGES = ['Ambil data retur', 'Periksa bukti', 'Hitung pilihan', 'Keputusanmu', 'Kirim ke marketplace', 'Tunggu hasil'];
export const STAGE_WORD = {
  done: 'Selesai', running: 'Berjalan', waiting: 'Menunggu kamu', failed: 'Gagal', skipped: 'Dilewati',
  pending: 'Belum dimulai', expired: 'Kedaluwarsa', cancelled: 'Dibatalkan', changed: 'Kasus berubah'
};
export const STEP_WORD = {
  done: 'Selesai', running: 'Berjalan', waiting: 'Menunggu kamu', failed: 'Gagal', skipped: 'Dilewati',
  queued: 'Antre', expired: 'Kedaluwarsa', cancelled: 'Dibatalkan', changed: 'Kasus berubah'
};
// kuning = menunggu manusia, biru = berjalan, hijau = selesai, merah = gagal, netral = sisanya
export const TONE = {
  done: 'grn', running: 'blue', waiting: 'yel', failed: 'red', skipped: 'neutral', pending: 'neutral',
  queued: 'neutral', expired: 'neutral', cancelled: 'neutral', changed: 'neutral'
};

const T0 = Date.UTC(2000, 0, 1);
// Hari ini hanya jam; hari lain dengan tanggal.
export function fmtClock(iso, seconds = false) {
  if (!iso || Date.parse(iso) < T0) return '';
  const d = new Date(iso), n = new Date();
  const p = x => String(x).padStart(2, '0');
  const hm = `${p(d.getHours())}.${p(d.getMinutes())}${seconds ? '.' + p(d.getSeconds()) : ''}`;
  return d.toDateString() === n.toDateString() ? hm : `${fmtDate(iso, false)}, ${hm}`;
}

const key = s => `${s.round}.${s.stage}.${s.step}`;

// Status tahap dari status langkah (percobaan terakhir tiap langkah).
export function stageStatus(steps) {
  if (!steps.length) return 'pending';
  const has = st => steps.some(s => s.status === st);
  for (const st of ['failed', 'waiting', 'running', 'expired', 'changed', 'cancelled']) if (has(st)) return st;
  if (steps.every(s => s.status === 'queued')) return 'pending';
  if (has('queued')) return 'running';
  return steps.every(s => s.status === 'skipped') ? 'skipped' : 'done';
}

const plural = n => `${n} langkah`;
function summary(no, status, steps, gate) {
  const t = steps.map(s => Date.parse(s.finished_at || '')).filter(Number.isFinite);
  const when = t.length ? fmtClock(new Date(Math.max(...t)).toISOString()) : '';
  const head = n => (n.split(',')[0] || n);
  switch (status) {
    case 'done': {
      const skipped = steps.find(s => s.status === 'skipped' && s.catatan);
      return [plural(steps.length), when && `selesai ${when}`, skipped && skipped.catatan].filter(Boolean).join(' · ');
    }
    case 'running': {
      const r = steps.find(s => s.status === 'running');
      return !r ? plural(steps.length) : r.kind === 'wait' ? 'menunggu' : `langkah ${r.step} berjalan`;
    }
    case 'waiting': return gate ? `gerbang ${gate}, ${(GATE_NAME[gate] || '').toLowerCase()}`.replace(/, $/, '') : 'menunggu persetujuanmu';
    case 'failed': {
      const f = steps.find(s => s.status === 'failed');
      if (!f) return 'gagal';
      return f.stage === 5 ? 'belum terkirim, bisa dicoba lagi' : f.stage === 6 ? `marketplace memutuskan ${when}` : `di ${head(f.label)}`;
    }
    case 'expired': return 'persetujuan lewat 30 menit';
    case 'changed': return 'ada data baru di kasus ini';
    case 'cancelled': return 'kamu membatalkan';
    case 'skipped': {
      const skipped = steps.find(s => s.status === 'skipped' && s.catatan);
      return skipped ? skipped.catatan : '';
    }
    default: {
      const q = steps.filter(s => s.status === 'queued').length;
      return q ? `${plural(q)} antre` : '';
    }
  }
}

// steps: catatan trace (lihat DRAF). Hasil: [{ round, title, stages: [{ key, round, no, label, status, word, summary, steps, lowConfidence, open }] }]
export function groupTrace(steps) {
  const latest = new Map();
  for (const s of steps) {
    const k = key(s), prev = latest.get(k);
    if (!prev || (s.attempt || 1) >= (prev.attempt || 1)) latest.set(k, s);
  }
  const rounds = [...new Set([1, ...steps.map(s => s.round || 1)])].sort((a, b) => a - b);
  return rounds.map(round => {
    const nos = round === 1 ? [1, 2, 3, 4, 5, 6] : [4, 5, 6];
    const lowAnalysis = steps.some(s => (s.round || 1) === round && (s.stage === 2 || s.stage === 3) && s.confidence === 'low');
    // Langkah antre dari percobaan yang tertunda tidak berlaku lagi begitu pilihan sudah dihitung.
    const counted = [...latest.values()].some(s => (s.round || 1) === round && s.stage === 3 && s.status === 'done');
    const leftover = s => counted && s.stage < 3 && s.status === 'queued';
    const stages = nos.map(no => {
      const all = steps.filter(s => (s.round || 1) === round && s.stage === no && !(s.status === 'queued' && latest.get(key(s)) !== s) && !leftover(s))
        .sort((a, b) => a.step - b.step || (a.attempt || 1) - (b.attempt || 1));
      const cur = [...latest.values()].filter(s => (s.round || 1) === round && s.stage === no && !leftover(s)).sort((a, b) => a.step - b.step);
      const status = stageStatus(cur);
      const gate = (cur.find(s => s.gate) || {}).gate;
      const fail = cur.find(s => s.status_text && ['failed', 'expired', 'changed', 'cancelled'].includes(s.status));
      const label = no === 4 && lowAnalysis && cur.length === 0 ? 'Pilih sendiri dari pilihan di bawah' : STAGES[no - 1];
      return {
        key: `r${round}s${no}`, round, no, label, status, steps: all,
        word: fail ? fail.status_text : STAGE_WORD[status],
        summary: summary(no, status, cur, gate),
        lowConfidence: cur.some(s => s.confidence === 'low'),
        open: ['running', 'waiting', 'failed', 'expired', 'changed'].includes(status)
      };
    });
    const prev = steps.filter(s => (s.round || 1) === round - 1 && s.stage === 6 && s.status === 'done').pop();
    const title = round === 1 ? '' : `Putaran ${round}${prev ? ' · ' + prev.label.charAt(0).toLowerCase() + prev.label.slice(1) : ''}`;
    return { round, title, stages };
  });
}

// Langkah "Kirim ke marketplace" yang menunggu persetujuan, dari panel persetujuan yang sedang terbuka.
// Menggantikan langkah antre di putaran terakhir supaya sama dengan isi panel (pilihan bisa diganti seller).
export function withApproval(steps, approval, option) {
  if (!approval) return steps;
  const round = Math.max(1, ...steps.map(s => s.round || 1));
  const rest = steps.filter(s => !((s.round || 1) === round && s.stage === 5 && s.status === 'queued')
    && !((s.round || 1) === round && s.stage === 4 && s.status === 'waiting'));
  const wait = steps.find(s => (s.round || 1) === round && s.stage === 4 && s.status === 'waiting');
  const attempts = steps.filter(s => (s.round || 1) === round && s.stage === 4).map(s => s.attempt || 1);
  const withAmount = (option === 'partial' || option === 'accept_offer') && approval.amount;
  const name = (OPTION_NAME[option] || '') + (withAmount ? ` ${rp(approval.amount)}` : '');
  const decision = {
    round, stage: 4, step: 1, attempt: wait ? wait.attempt : Math.max(0, ...attempts) + 1, kind: 'decision', status: 'waiting', gate: approval.gate,
    started_at: wait ? wait.started_at : null, finished_at: null,
    label: `Menunggu persetujuanmu${name ? ': ' + name : ''}`, tool: null,
    params_ringkas: `gerbang ${approval.gate}${option ? `, pilihan ${option}` : ''}`,
    result_ringkas: 'Tidak ada yang dikirim ke marketplace sebelum kamu setuju.', payload_hash: null
  };
  const writes = (approval.calls || []).map((c, i) => ({
    round, stage: 5, step: i + 1, attempt: 1, kind: 'write', status: 'queued', started_at: null, finished_at: null,
    label: WRITE_LABEL[c.endpoint] ? WRITE_LABEL[c.endpoint](c.args || {}, approval) : 'Kirim aksi ke marketplace',
    tool: c.endpoint, params_ringkas: briefParams(c.args), result_ringkas: null, payload_hash: approval.payload_hash,
    status_text: 'Menunggu persetujuanmu'
  }));
  return [...rest, decision, ...writes];
}

export const WRITE_LABEL = {
  'returns.confirm': () => 'Terima retur',
  'returns.offer': a => `Kirim tawaran refund${a.amount ? ' Rp' + Math.round(a.amount).toLocaleString('id-ID') : ''}`,
  'returns.dispute': () => 'Ajukan banding',
  'returns.upload_proof': () => 'Kirim berkas bukti',
  'returns.accept_offer': (a, ap) => `Terima tawaran balik${ap && ap.amount ? ' Rp' + Math.round(ap.amount).toLocaleString('id-ID') : ''}`
};

export function briefParams(args) {
  return Object.entries(args || {}).map(([k, v]) => `${k} ${Array.isArray(v) ? v.join(', ') : v}`).join(', ');
}

// ---------- mode http: isi dari data kasus dan riwayat keputusan yang sudah ada ----------
const STAGE_OF_TOOL = [
  [/^(returns\.get_|orders\.)/, 1, 'read'], [/^(evidence\.|vision\.)/, 2, 'read'], [/^(policy\.|options\.)/, 3, 'analyze'],
  [/^returns\.(confirm|offer|dispute|upload_proof|accept_offer)$/, 5, 'write']
];
const STATUS_OF_STEP = { done: 'done', running: 'running', failed: 'failed', queued: 'queued' };

// Hanya memakai yang ada di CaseDetail (steps, history, offer, appeal, outcome) dan Riwayat keputusan.
// Tahap yang belum punya data dibiarkan kosong; groupTrace menampilkannya sebagai "belum dimulai".
export function deriveTrace(c, audit = []) {
  const out = [];
  const counters = {};
  const push = o => {
    const k = `${o.round}.${o.stage}`;
    counters[k] = (counters[k] || 0) + 1;
    out.push({ round: 1, attempt: 1, started_at: null, finished_at: null, tool: null, params_ringkas: null, result_ringkas: null, payload_hash: null, ...o, step: counters[k] });
  };
  for (const s of c.steps || []) {
    const hit = STAGE_OF_TOOL.find(([re]) => re.test(s.tool || ''));
    if (!hit || hit[1] === 5) continue;     // aksi tulis datang dari Riwayat keputusan, yang membawa waktu dan kode persetujuannya
    push({ stage: hit[1], kind: hit[2], status: STATUS_OF_STEP[s.status] || 'queued', label: s.label, tool: s.tool });
  }
  const mine = audit.filter(e => e.case_id === c.id).sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
  let round = 1;
  const decisionLabel = e => e.action || 'Aksi ke marketplace';
  mine.forEach(e => {
    const base = { round, kind: 'decision', gate: undefined, started_at: e.at, finished_at: e.at, tool: null, label: decisionLabel(e) };
    if (e.result === 'expired') return push({ ...base, stage: 4, status: 'expired', label: `Persetujuan kedaluwarsa: ${decisionLabel(e)}`, result_ringkas: 'Tidak ada yang dikirim ke marketplace.' });
    if (e.result === 'cancelled') return push({ ...base, stage: 4, status: 'cancelled', label: `Kamu membatalkan: ${decisionLabel(e)}`, result_ringkas: 'Tidak ada yang dikirim ke marketplace.' });
    push({ ...base, stage: 4, status: 'done', label: `Kamu menyetujui: ${decisionLabel(e)}`, result_ringkas: `Disetujui oleh ${e.approved_by}.` });
    (e.endpoints || []).forEach(ep => push({
      round, stage: 5, kind: 'write', status: e.result === 'sent' ? 'done' : 'failed', started_at: e.at, finished_at: e.at, tool: ep,
      label: WRITE_LABEL[ep] ? WRITE_LABEL[ep]({ amount: e.amount }, { amount: e.amount }) : 'Kirim aksi ke marketplace',
      result_ringkas: e.result === 'sent' ? null : 'Marketplace tidak menjawab. Tidak ada yang berubah di marketplace.', payload_hash: e.payload_hash
    }));
    if (e.endpoints && e.endpoints.includes('returns.offer') && e.result === 'sent' && c.offer && c.offer.counter) {
      push({ round, stage: 6, kind: 'wait', status: 'done', label: 'Pembeli membalas tawaranmu', started_at: c.offer.counter.at, finished_at: c.offer.counter.at });
      round += 1;
    }
  });
  if (c.status === 'needs_decision') push({ round, stage: 4, kind: 'decision', status: 'waiting', label: 'Menunggu persetujuanmu' });
  const last = (n, o) => push({ round, stage: 6, kind: 'wait', ...o, label: n });
  if (c.status === 'waiting_buyer' || c.status === 'awaiting_buyer') last('Menunggu balasan pembeli', { status: 'running' });
  else if (c.status === 'appeal_in_progress') last('Menunggu keputusan banding', { status: 'running' });
  else if (c.status === 'done' && c.outcome) last('Hasil dari marketplace', { status: 'done', finished_at: c.outcome.at });
  return out;
}
