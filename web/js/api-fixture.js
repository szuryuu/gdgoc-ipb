// Implementasi API dengan data contoh di memori, untuk mengerjakan antarmuka sebelum backend siap.
// Bentuk data dan kode error sama dengan docs/API.md, jadi tampilan tidak perlu diubah saat pindah ke api-http.js.
import { ApiError } from './errors.js';
import { makeFixtures, STANDARD_STEPS } from './fixtures.js';
import { PRODUCT_NAME } from './brand.js';
import { analysisSteps, remainingPlan, decisionStep, writeSteps, GATE_OF } from './fixtures-trace.js';
import { OPTION_NAME } from './plain.js';
import { rp } from './ui.js';

const clone = v => (v === undefined ? v : JSON.parse(JSON.stringify(v)));
const PRICING_PLANS = [
  { id: 'gratis', name: 'Gratis', price: 0, checks_per_month: 10, stores: 1, history_days: 30, features: [
    { label: '1 toko' }, { label: 'Cek foto dan video bukti, lengkap dengan detiknya' },
    { label: 'Tiga pilihan dengan rugi dalam rupiah' }, { label: 'Tidak ada yang dikirim sebelum kamu setuju' },
    { label: 'Riwayat keputusan 30 hari' }
  ] },
  { id: 'toko', name: 'Toko', price: 49000, checks_per_month: 50, stores: 1, history_months: 12, features: [
    { label: 'Semua yang ada di Gratis' }, { label: 'Paket bukti PDF untuk banding' },
    { label: 'Riwayat keputusan 12 bulan' }, { label: 'Pengingat tenggat lewat Telegram', capability: 'telegram' }
  ] },
  { id: 'tumbuh', name: 'Tumbuh', price: 149000, checks_per_month: 250, stores: 3, history_months: 12, features: [
    { label: 'Semua yang ada di Toko' }, { label: 'Sampai 3 toko', capability: 'multi_store' },
    { label: 'Rekam video packing dari HP', capability: 'mobile_recording' }
  ] }
];

// Kondisi uji. Yang sekali-pakai otomatis mati setelah terpicu, supaya tombol "Coba lagi" bisa berhasil.
export const FLAGS = {
  'belum-masuk': 'Belum masuk (sesi kosong saat aplikasi dibuka)',
  'sesi-habis': 'Sesi habis di tengah jalan (semua panggilan 401)',
  'offline': 'Koneksi putus (semua panggilan gagal jaringan)',
  'gagal-muat': 'Server error saat memuat antrean, kasus, dan riwayat',
  'lambat': 'Server lambat (2 detik per panggilan)',
  'kosong': 'Toko belum punya retur sama sekali',
  'retur-baru': 'Retur baru masuk pada pembaruan antrean berikutnya',
  'beres': 'Semua retur sudah dijawab (tidak ada yang menunggu keputusan atau sedang dicek)',
  'dicek': 'Tidak ada retur yang menunggu keputusan, sebagian masih dicek',
  'tenang': 'Tidak ada retur yang mendesak (tenggat semua > 2 jam)',
  'cek-belum': 'Pemeriksaan belum dimulai (panel lakban abu-abu)',
  'cek-tertunda': 'Pemeriksaan tertunda (dicoba lagi otomatis)',
  'cek-gagal': 'Pemeriksaan kasus gagal di tengah jalan',
  'kirim-gagal': 'Aksi berikutnya ditolak marketplace (sekali)',
  'kedaluwarsa': 'Persetujuan berikutnya kedaluwarsa (sekali)',
  'berubah': 'Kasus berubah sebelum persetujuan dikirim (sekali)',
  'unggah-gagal': 'Unggahan berikutnya terputus di 60% (sekali)',
  'login-gagal': 'Masuk gagal (Google dan toko contoh)',
  'login-dibatasi': 'Toko contoh ditolak: batas pembuatan per jam untuk jaringan ini tercapai',
  'toko-ditolak': 'Izin toko ditolak di halaman marketplace',
  'telegram-kedaluwarsa': 'Kode Telegram kedaluwarsa setelah 8 detik',
  'kuota-habis': 'Pemeriksaan bulan ini sudah habis',
  'demo-upload-limit': 'Batas unggah demo hari ini sudah tercapai (kasus uji dan video packing)',
  'riwayat-kosong': 'Riwayat keputusan masih kosong',
  'belum-terhubung': 'Akun sudah masuk, tapi toko belum terhubung',
  'belum-tersedia': 'Server menjawab 501: rute kasus, persetujuan, dan riwayat belum dibuat'
};
const DEMO_UPLOAD_LIMIT = 'Toko contoh ini sudah memakai 2 dari 2 unggahan hari ini. Coba lagi dalam 5 jam 12 menit (sekitar pukul 00.00 WIB). Kasus contoh di toko ini tetap bisa dibuka.';
const ONE_SHOT = new Set(['kirim-gagal', 'kedaluwarsa', 'berubah', 'unggah-gagal']);

let db = makeFixtures();
let loggedIn = true;
const flags = new Set();
const approvals = new Map();
let tgConnected = db.session.telegram.connected;
let newReturnPending = false;
let seq = 100;

const listeners = new Set();
const emitDev = () => listeners.forEach(fn => fn());

const on = f => flags.has(f);
function consume(f) {
  if (!flags.has(f)) return false;
  if (ONE_SHOT.has(f)) { flags.delete(f); emitDev(); }
  return true;
}
const wait = ms => new Promise(r => setTimeout(r, ms));
const latency = () => wait(on('lambat') ? 2000 : 220);

async function guard({ auth = true, load = false } = {}) {
  await latency();
  if (on('offline')) throw new ApiError('network', 'Tidak bisa terhubung ke server.', { status: 0, retryable: true });
  if (auth && (on('sesi-habis') || !loggedIn)) throw new ApiError('unauthenticated', 'Sesi berakhir.', { status: 401 });
  if (load && on('gagal-muat')) throw new ApiError('server_error', 'Server tidak menjawab.', { status: 500, retryable: true });
  if (load && on('belum-tersedia')) throw new ApiError('not_implemented', 'Rute ini belum tersedia di server.', { status: 501 });
}

const findCase = id => db.cases.find(c => c.id === String(id).toUpperCase());

// ---------- trace kasus (DRAF di docs/API.md). Server nanti yang mengisi; di sini diubah mengikuti tiap aksi. ----------
const trace = c => (db.trace[c.id] = db.trace[c.id] || []);
const curRound = c => Math.max(1, ...trace(c).map(s => s.round));
const nowIso = () => new Date().toISOString();
const latest = (c, round, stage, step = 1) => trace(c).filter(s => s.round === round && s.stage === stage && s.step === step)
  .reduce((a, s) => (!a || s.attempt >= a.attempt ? s : a), null);
function decide(c, status, label, extra = {}) {
  const s = latest(c, curRound(c), 4);
  if (s && s.status === 'waiting') Object.assign(s, { status, label, finished_at: nowIso(), ...extra });
}
// Kasus yang menunggu keputusan selalu punya satu langkah "menunggu persetujuanmu" di putaran terakhir (juga setelah kedaluwarsa atau dibatalkan).
function ensureWaiting(c) {
  if (c.status !== 'needs_decision') return;
  const r = curRound(c), s = latest(c, r, 4);
  if (s && (s.status === 'waiting' || s.status === 'done')) return;
  trace(c).push(decisionStep(r, 'Menunggu persetujuanmu', { attempt: s ? s.attempt + 1 : 1, started_at: nowIso() }));
}
const optionName = ap => (ap.option === 'partial' || ap.option === 'accept_offer' ? `${OPTION_NAME[ap.option]} ${rp(ap.amount)}` : OPTION_NAME[ap.option]);
const AKSI = { accept: 'confirm', partial: 'offer', dispute: 'dispute', accept_offer: 'accept_offer' };
function addWrites(c, r, ap, status) {
  const ws = writeSteps(c, r, AKSI[ap.option], ap.option === 'accept' ? c.item.price : ap.amount, ap.payload_hash, nowIso(), status);
  ws.forEach(w => {
    w.gate = GATE_OF[ap.option];
    w.attempt = 1 + Math.max(0, ...trace(c).filter(x => x.round === r && x.stage === 5 && x.step === w.step).map(x => x.attempt));
  });
  trace(c).push(...ws);
}
function approveStep(c, ap) {
  const s = latest(c, curRound(c), 4);
  if (s && s.status === 'done') return;
  decide(c, 'done', `Kamu menyetujui: ${optionName(ap)}`, { gate: GATE_OF[ap.option], params_ringkas: `gerbang ${GATE_OF[ap.option]}, pilihan ${ap.option}`, result_ringkas: `Disetujui oleh ${db.session.user.name}.` });
}
function traceSent(ap, c) {
  const r = curRound(c);
  approveStep(c, ap);
  addWrites(c, r, ap, 'done');
  const w = (label, status, result) => trace(c).push({ round: r, stage: 6, step: 1, attempt: 1, kind: 'wait', status, started_at: nowIso(), finished_at: status === 'done' ? nowIso() : null, label,
    tool: null, params_ringkas: null, result_ringkas: result, payload_hash: null });
  if (ap.option === 'partial') w('Menunggu balasan pembeli', 'running', 'Pembeli bisa menerima, menolak, atau minta nominal lain.');
  else if (ap.option === 'dispute') w('Menunggu keputusan banding', 'running', 'Perkiraan keputusan keluar dalam 5–7 hari kerja.');
  else w('Retur selesai di marketplace', 'done', ap.option === 'accept' ? `Dana ${rp(c.item.price)} dikembalikan penuh ke pembeli.` : `${rp(ap.amount)} dikirim ke pembeli. Kasus selesai.`);
}
function fixtureState(c) {
  if (c.id !== 'R-02') return c;
  if (on('cek-belum')) return { ...c, status: 'not_checked', check_state: null, check_step: null, check_error: null, check_retry_at: null };
  if (on('cek-tertunda')) return { ...c, status: 'checking', check_state: 'waiting_model', check_step: 'matching', check_error: 'Pemeriksaan tertunda.', check_retry_at: new Date(Date.now() + 15 * 60000).toISOString() };
  return c;
}
function summary(c) {
  const view = fixtureState(c);
  const { id, return_sn, order_sn, title, reason, item, thumb, status, deadline_at, suggestion, outcome } = view;
  return clone({ id, return_sn, order_sn, title, reason, item, thumb, status, deadline_at, suggestion, outcome,
    quota_blocked: on('kuota-habis') && c.id === 'R-02' });
}
function detail(c) {
  const d = clone(fixtureState(c));
  delete d._after;
  if (on('kuota-habis') && c.id === 'R-02') d.quota_blocked = true;
  return d;
}
// payload_hash = SHA-256 penuh (64 hex), seperti docs/API.md. WebCrypto hanya ada di konteks aman
// (https atau localhost); di luar itu dipakai pengganti 64 hex yang bukan SHA-256 sungguhan.
async function hash(obj) {
  const s = JSON.stringify(obj);
  if (globalThis.crypto && crypto.subtle) {
    const d = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(s));
    return [...new Uint8Array(d)].map(b => b.toString(16).padStart(2, '0')).join('');
  }
  let out = '';
  for (let k = 0; k < 8; k++) {
    let h = 2166136261 ^ k;
    for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619); }
    out += (h >>> 0).toString(16).padStart(8, '0');
  }
  return out;
}
function sessionObj() {
  const s = clone(db.session);
  s.telegram.connected = tgConnected;
  if (on('belum-terhubung')) s.shop.connected = false;
  return s;
}

function buildApproval(c, option, amount) {
  const name = c.item.name, sn = c.return_sn;
  if (option === 'dispute') return {
    gate: 'G2', title: `Ajukan banding untuk retur ${name}, lengkap dengan buktinya?`,
    calls: [
      { endpoint: 'returns.dispute', args: { return_sn: sn, reason: 'barang dikirim sesuai pesanan' } },
      { endpoint: 'returns.upload_proof', args: { return_sn: sn, files: [`paket-bukti-${sn}.pdf`, c.evidence.seller ? '2 potongan video packing' : 'foto pembeli'] } }
    ],
    effect: 'Marketplace akan meninjau banding ini. Dananya ditahan sampai ada keputusan.', irreversible: true, amount: null,
    action: 'Ajukan banding', message: 'Banding diajukan bersama buktinya.'
  };
  if (option === 'accept') return {
    gate: 'G1', title: `Terima retur dan kembalikan ${rp(c.item.price)} ke pembeli?`,
    calls: [{ endpoint: 'returns.confirm', args: { return_sn: sn } }],
    effect: 'Dana penuh kembali ke pembeli dan kasus ditutup.', irreversible: true, amount: c.item.price,
    action: 'Terima retur', message: 'Retur diterima, kasus ditutup.'
  };
  if (option === 'accept_offer') return {
    gate: 'G3', title: `Pembeli minta ${rp(amount)}. Setujui?`,
    calls: [{ endpoint: 'returns.accept_offer', args: { return_sn: sn } }],
    effect: `${rp(amount)} dikirim ke pembeli, barang tidak dikirim balik, kasus ditutup.`, irreversible: true, amount,
    action: `Setujui permintaan ${rp(amount)}`, message: `Permintaan ${rp(amount)} disetujui, kasus ditutup.`
  };
  return {
    gate: 'G1', title: `Tawarkan refund ${rp(amount)} ke pembeli?`,
    calls: [{ endpoint: 'returns.offer', args: { return_sn: sn, amount } }],
    effect: 'Pembeli bisa terima, tolak, atau minta nominal lain. Barang tidak perlu dikirim balik.', irreversible: false, amount,
    action: `Tawarkan refund ${rp(amount)}`, message: `Tawaran ${rp(amount)} sudah dikirim ke pembeli.`
  };
}

function addAudit(ap, c, result) {
  db.audit.unshift({
    id: 'aud_' + (++seq), at: new Date().toISOString(), case_id: c.id, item: c.item.name, action: ap.action,
    endpoints: ap.calls.map(x => x.endpoint), amount: ap.amount, approved_by: db.session.user.name, result, payload_hash: ap.payload_hash
  });
}

function applyApproval(ap, c) {
  const now = new Date().toISOString();
  traceSent(ap, c);
  const sent = ap.calls.map(x => ({ label: 'Dikirim setelah kamu setuju', tool: x.endpoint, status: 'done', ms: 400 }));
  c.steps = c.steps.concat(sent);
  c.revision += 1;
  if (ap.option === 'accept') {
    c.status = 'done'; c.deadline_at = null;
    c.outcome = { type: 'accepted', amount: c.item.price, at: now };
    c.history.unshift({ at: now, text: 'Kamu menerima retur. Dana penuh dikembalikan ke pembeli.', tool: 'returns.confirm' });
  } else if (ap.option === 'partial') {
    c.status = 'waiting_buyer';
    c.offer = { amount: ap.amount, sent_at: now, counter: null };
    c.history.unshift({ at: now, text: `Kamu menawarkan refund ${rp(ap.amount)}.`, tool: 'returns.offer' });
  } else if (ap.option === 'dispute') {
    c.status = 'appeal_in_progress'; c.deadline_at = null;
    c.appeal = { submitted_at: now, files: 3, expected_at: new Date(Date.now() + 6 * 864e5).toISOString() };
    c.history.unshift({ at: now, text: 'Bukti diunggah.', tool: 'returns.upload_proof' });
    c.history.unshift({ at: now, text: 'Kamu mengajukan banding.', tool: 'returns.dispute' });
  } else if (ap.option === 'accept_offer') {
    c.status = 'done'; c.deadline_at = null;
    c.outcome = { type: 'partial_refund', amount: ap.amount, at: now };
    c.history.unshift({ at: now, text: `Kamu menyetujui permintaan pembeli sebesar ${rp(ap.amount)}.`, tool: 'returns.accept_offer' });
  }
}

export const fixtureApi = {
  mode: 'fixture',

  // Di mode fixture semua fitur aktif, kecuali google_login (OAuth Google belum ada; sama dengan backend http).
  capabilities: async () => ({ google_login: false, connect: true, telegram: true, approvals: true, history: true, upload: true, test_cases: true, multi_store: false, mobile_recording: false }),
  plans: async () => { const used = on('kuota-habis') ? 10 : 0; return { plans: clone(PRICING_PLANS), capabilities: { google_login: false, connect: true, telegram: false, approvals: true, history: true, upload: true, test_cases: true, multi_store: false, mobile_recording: false }, current: { id: 'gratis', used, limit: 10, remaining: 10 - used, month: new Date().toISOString().slice(0, 10) } }; },

  async session() {
    await latency();
    if (on('offline')) throw new ApiError('network', 'Tidak bisa terhubung ke server.', { status: 0, retryable: true });
    if (on('belum-masuk') || on('sesi-habis') || !loggedIn) throw new ApiError('unauthenticated', 'Belum masuk.', { status: 401 });
    return sessionObj();
  },
  async demoLogin() {
    await guard({ auth: false });
    if (on('login-gagal')) throw new ApiError('server_error', 'Toko contoh belum bisa dibuka.', { status: 500, retryable: true });
    if (on('login-dibatasi')) throw new ApiError('rate_limited', 'Terlalu banyak toko contoh dibuka dari jaringan ini (maksimal 30 per jam). Coba lagi dalam 23 menit (sekitar pukul 15.00 WIB).', { status: 429 });
    loggedIn = true; flags.delete('belum-masuk'); flags.delete('sesi-habis'); emitDev();
    db.session.shop.demo = true; db.session.shop.connected = true;
    return sessionObj();
  },
  googleLoginUrl() {
    if (on('login-gagal')) return '#/masuk?error=access_denied';
    loggedIn = true; flags.delete('belum-masuk'); flags.delete('sesi-habis'); emitDev();
    db.session.shop.demo = false; db.session.shop.connected = false;
    return '#/hubungkan';
  },
  async logout() { await guard({ auth: false }); loggedIn = false; return null; },

  async connectShop() {
    await guard();
    await wait(900);
    if (on('toko-ditolak')) return { authorize_url: '#/hubungkan?status=denied' };
    db.session.shop.connected = true; flags.delete('belum-terhubung'); emitDev();
    return { authorize_url: '#/hubungkan?status=ok' };
  },
  async disconnectShop() { await guard(); db.session.shop.connected = false; return null; },

  async telegramLink() {
    await guard();
    const ttl = on('telegram-kedaluwarsa') ? 8000 : 15 * 60000;
    return { deep_link: `https://t.me/${PRODUCT_NAME}Bot?start=K7Q2M9`, code: 'K7Q2M9', expires_at: new Date(Date.now() + ttl).toISOString(), bot_username: `${PRODUCT_NAME}Bot` };
  },
  async telegramStatus() { await guard(); return { connected: tgConnected }; },

  async listCases() {
    await guard({ load: true });
    let list = db.cases;
    if (on('kosong')) list = [];
    if (on('retur-baru')) {
      if (newReturnPending) newReturnPending = false;
      else {
        const fresh = clone(db.cases.find(c => c.id === 'R-01'));
        fresh.id = 'R-99'; fresh.return_sn = 'DEMO-RETUR-BARU'; fresh.order_sn = '261220DEMO9999';
        fresh.title = 'Pembeli bilang kap lampunya retak.'; fresh.reason = 'Barang rusak';
        fresh.item = { name: 'Lampu meja LED baru', price: 149000 }; fresh.status = 'needs_decision';
        fresh.deadline_at = new Date(Date.now() + 95 * 60000).toISOString(); fresh.outcome = null;
        list = [...list, fresh];
      }
    }
    if (on('beres')) list = list.filter(c => c.status !== 'needs_decision' && c.status !== 'checking');
    if (on('dicek')) list = list.filter(c => c.status !== 'needs_decision');
    if (on('tenang')) list = list.map(c => c.status === 'needs_decision' && c.deadline_at
      ? { ...c, deadline_at: new Date(Date.now() + 3 * 3600e3).toISOString() } : c);
    return list.map(summary);
  },
  async listOrders(q = '', limit = 20) {
    await guard({ load: true });
    const needle = String(q).trim().toLowerCase();
    let list = db.cases.map((c, i) => ({
      order_sn: c.order_sn,
      item_name: c.item.name,
      ship_time: new Date(Date.now() - (i + 1) * 3600e3).toISOString(),
      has_packing: !!c.evidence.seller,
      case_id: c.status === 'done' ? null : c.id,
      decision_sent: c.status === 'done'
    }));
    if (needle) list = list.filter(o => o.order_sn.toLowerCase().includes(needle) || o.item_name.toLowerCase().includes(needle));
    list.sort((a, b) => Number(a.has_packing) - Number(b.has_packing) || Date.parse(b.ship_time) - Date.parse(a.ship_time));
    return list.slice(0, limit);
  },
  async getCase(id) {
    await guard({ load: true });
    const c = findCase(id);
    if (!c || on('kosong')) throw new ApiError('not_found', `Kasus ${id} tidak ditemukan.`, { status: 404 });
    return detail(c);
  },
  async askBuyer(id, question) {
    await guard();
    const c = findCase(id);
    if (!c) throw new ApiError('not_found', 'Kasus tidak ditemukan.', { status: 404 });
    const text = String(question ?? '').trim();
    if (!text) throw new ApiError('invalid_argument', 'Pertanyaan wajib diisi.', { status: 400 });
    if ([...text].length > 500) throw new ApiError('invalid_argument', 'Pertanyaan maksimal 500 karakter.', { status: 400 });
    if (c.status !== 'needs_decision' || c.buyer_reply_status !== 'none' || !c.ask)
      throw new ApiError('buyer_question_unavailable', 'Pertanyaan pembeli tidak tersedia pada tahap ini.', { status: 409 });
    c.buyer_thread.push({ direction: 'to_buyer', body: text, at: nowIso() });
    c.buyer_reply_status = 'waiting';
    c.status = 'awaiting_buyer';
    c.ask = null;
    c.revision += 1;
    return detail(c);
  },
  async createTestCase() {
    await guard();
    if (on('demo-upload-limit')) throw new ApiError('demo_upload_limit', DEMO_UPLOAD_LIMIT, { status: 429 });
    return { case_id: 'R-02' };
  },

  async recheck(id) {
    await guard();
    const c = findCase(id);
    if (!c) throw new ApiError('not_found', 'Kasus tidak ditemukan.', { status: 404 });
    flags.delete('cek-belum');
    flags.delete('cek-tertunda');
    c.status = 'checking';
    c.check_state = 'running';
    c.check_step = 'received';
    c.check_started_at = nowIso();
    delete c.check_error;
    delete c.check_retry_at;
    c.steps = STANDARD_STEPS.map(([label, tool]) => ({ label, tool, status: 'queued', ms: null }));
    db.trace[c.id] = analysisSteps(c, Date.now(), -60000, 'running');
    return null;
  },

  async getTrace(id) {
    await guard({ load: true });
    const c = findCase(id);
    if (!c || on('kosong')) throw new ApiError('not_found', `Kasus ${id} tidak ditemukan.`, { status: 404 });
    const out = clone(trace(c));
    if (on('cek-belum') && c.id === 'R-02') return { case_id: c.id, steps: [] };
    if (on('cek-tertunda') && c.id === 'R-02') {
      const active = out.find(s => s.status === 'running');
      if (active) Object.assign(active, { status: 'queued', started_at: null, finished_at: null });
    }
    return { case_id: c.id, steps: out };
  },

  watchCase(id, cb) {
    const c = findCase(id);
    const timers = [];
    if (!c || c.status !== 'checking' || on('cek-tertunda')) return () => {};
    const plan = remainingPlan(c);
    const emit = st => cb.trace && cb.trace(clone(st));
    const upsert = (p, patch) => {
      const list = trace(c);
      let st = list.find(x => x.round === 1 && x.stage === p.stage && x.step === p.step);
      if (!st) { st = { ...p }; list.push(st); }
      Object.assign(st, patch);
      emit(st);
      return st;
    };
    let t = 500;
    plan.forEach((p, i) => {
      const fails = on('cek-gagal') && i === 0;
      timers.push(setTimeout(() => {
        if (c.status !== 'checking') return;
        upsert(p, { status: 'running', started_at: p.started_at || nowIso() });
      }, t));
      t += 750;
      timers.push(setTimeout(() => {
        if (c.status !== 'checking') return;
        if (fails) {
          const msg = 'Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong.';
          c.status = 'check_failed';
          c.check_error = msg;
          upsert(p, { status: 'failed', finished_at: nowIso(), result_ringkas: 'Video tidak bisa dibaca. Berkasnya mungkin rusak atau terpotong.' });
          cb.failed && cb.failed({ index: i, message: msg, stage: p.stage });
          timers.forEach(clearTimeout);
          return;
        }
        upsert(p, { status: 'done', finished_at: nowIso() });
        if (i === plan.length - 1) {
          if (c._after) Object.assign(c, clone(c._after));
          c.steps = STANDARD_STEPS.map(([label, tool, ms]) => ({ label, tool, status: 'done', ms }));
          c.status = 'needs_decision'; c.revision += 1;
          ensureWaiting(c);
          cb.done && cb.done({ status: 'needs_decision' });
        }
      }, t));
      t += 150;
    });
    return () => timers.forEach(clearTimeout);
  },

  async createApproval(id, { option, amount, revision, frames }) {
    await guard();
    const c = findCase(id);
    if (!c) throw new ApiError('not_found', 'Kasus tidak ditemukan.', { status: 404 });
    if (c.deadline_at && Date.parse(c.deadline_at) <= Date.now())
      throw new ApiError('deadline_passed', 'Batas waktu respons sudah lewat, jadi retur ini disetujui otomatis oleh marketplace.', { status: 409 });
    if (option === 'partial') {
      if (!Number.isInteger(amount) || amount < 1 || amount >= c.item.price)
        throw new ApiError('invalid_input', `Nominal harus antara Rp1 dan ${rp(c.item.price - 1)}.`, { status: 422, field: 'amount' });
    }
    if (option === 'dispute') {
      // Konfirmasi server seperti produksi: frame wajib ada dan berasal dari temuan kasus.
      const known = new Set((c.evidence.frames || []).map(f => `${f.t}|${f.source}`));
      if (!Array.isArray(frames) || frames.length === 0 || frames.some(f => !known.has(`${f.at}|${f.source}`)))
        throw new ApiError('invalid_input', 'Pilih minimal satu frame bukti yang kamu periksa.', { status: 422, field: 'frames' });
    }
    if (option === 'accept_offer') {
      if (!c.offer || !c.offer.counter) throw new ApiError('invalid_input', 'Pembeli belum meminta nominal lain.', { status: 422 });
      amount = c.offer.counter.amount;
    }
    ensureWaiting(c);
    const base = buildApproval(c, option, amount);
    const id2 = 'apr_' + (++seq).toString(16);
    const ap = { id: id2, option, case_id: c.id, revision, ...base };
    if (option === 'dispute') {
      // Paket bukti PDF: URL data kecil dengan isi PDF tiruan supaya tautan bisa dibuka di tab baru.
      ap.proof_url = 'data:application/pdf;base64,' + btoa('%PDF-1.4\n1 0 obj<</Type/Catalog>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF');
    }
    ap.payload_hash = await hash({ option, sn: c.return_sn, amount: ap.amount, calls: ap.calls, frames: frames || null });
    ap.expires_at = new Date(Date.now() + 30 * 60000).toISOString();
    approvals.set(id2, ap);
    const { action, message, option: _o, case_id, revision: _r, ...pub } = ap;
    return clone(pub);
  },

  async approve(approvalId, payloadHash) {
    await guard();
    await wait(on('lambat') ? 0 : 500);
    const ap = approvals.get(approvalId);
    if (!ap || ap.used) throw new ApiError('approval_used', 'Persetujuan ini sudah dipakai.', { status: 409 });
    const c = findCase(ap.case_id);
    if (c.deadline_at && Date.parse(c.deadline_at) <= Date.now())
      throw new ApiError('deadline_passed', 'Batas waktu respons sudah lewat, jadi retur ini disetujui otomatis oleh marketplace.', { status: 409 });
    if (consume('kedaluwarsa') || Date.parse(ap.expires_at) < Date.now()) {
      addAudit(ap, c, 'expired');
      decide(c, 'expired', `Persetujuan kedaluwarsa: ${optionName(ap)}`, { result_ringkas: 'Tidak ada yang dikirim ke marketplace.' });
      throw new ApiError('approval_expired', 'Persetujuan sudah lewat 30 menit.', { status: 409 });
    }
    if (consume('berubah')) {
      c.revision += 1;
      c.history.unshift({ at: new Date().toISOString(), text: 'Pembeli menambahkan foto baru.', tool: null });
    }
    if (ap.revision !== c.revision || ap.payload_hash !== payloadHash) {
      decide(c, 'changed', 'Persetujuan dibatalkan: kasus berubah', { result_ringkas: 'Ada data baru di kasus ini, jadi persetujuan dibatalkan. Tidak ada yang dikirim.' });
      throw new ApiError('case_changed', 'Kasusnya berubah sejak saran dibuat.', { status: 409 });
    }
    if (consume('kirim-gagal')) {
      addAudit(ap, c, 'failed');
      approveStep(c, ap);
      addWrites(c, curRound(c), ap, 'failed');
      throw new ApiError('marketplace_error', 'Marketplace tidak menjawab dalam 10 detik.', { status: 502, retryable: true });
    }
    ap.used = true;
    applyApproval(ap, c);
    addAudit(ap, c, 'sent');
    return { status: 'sent', message: ap.message, case: detail(c) };
  },

  async cancelApproval(approvalId) {
    await latency();
    const ap = approvals.get(approvalId);
    if (ap && !ap.used) {
      ap.used = true;
      const c = findCase(ap.case_id);
      addAudit(ap, c, 'cancelled');
      decide(c, 'cancelled', `Kamu membatalkan: ${optionName(ap)}`, { result_ringkas: 'Tidak ada yang dikirim ke marketplace.' });
    }
    return null;
  },

  async audit() {
    await guard({ load: true });
    return on('riwayat-kosong') ? [] : clone(db.audit);
  },

  upload({ order_sn }, onProgress) {
    return new Promise((resolve, reject) => {
      if (on('demo-upload-limit')) return reject(new ApiError('demo_upload_limit', DEMO_UPLOAD_LIMIT, { status: 429 }));
      let p = 0;
      const failing = consume('unggah-gagal');
      const offline = on('offline');
      const tick = setInterval(() => {
        p += 0.12;
        if (offline || (failing && p >= 0.6)) {
          clearInterval(tick);
          return reject(new ApiError('network', 'Koneksi terputus saat mengunggah.', { status: 0, retryable: true }));
        }
        onProgress && onProgress(Math.min(p, 1));
        if (p >= 1) {
          clearInterval(tick);
          const matched = db.cases.some(c => c.order_sn === order_sn) || /^2612/.test(order_sn);
          resolve({ order_sn, matched, case_id: (db.cases.find(c => c.order_sn === order_sn) || {}).id || null, duration_s: 27 });
        }
      }, 180);
    });
  },

  dev: {
    flags,
    FLAGS,
    subscribe(fn) { listeners.add(fn); return () => listeners.delete(fn); },
    set(flag, value) {
      value ? flags.add(flag) : flags.delete(flag);
      if (flag === 'retur-baru' && value) newReturnPending = true;
      emitDev();
    },
    buyerReply(id, body, options = null) {
      const c = findCase(id);
      if (!c || c.status !== 'awaiting_buyer' || c.buyer_reply_status !== 'waiting') return false;
      if (Array.isArray(options)) c.options = clone(options);
      const at = nowIso();
      c.buyer_thread.push({ direction: 'from_buyer', body: String(body || '').trim(), at });
      c.buyer_reply_status = 'answered';
      c.status = 'needs_decision';
      c.revision += 1;
      ensureWaiting(c);
      return true;
    },
    buyerCounter(id) {
      const c = findCase(id);
      if (!c || !c.offer) return false;
      const amount = Math.round(c.item.price * 0.4 / 100) * 100;
      c.offer.counter = { amount, at: new Date().toISOString() };
      c.status = 'needs_decision';
      c.deadline_at = new Date(Date.now() + 2 * 864e5).toISOString();
      c.suggestion = { option: 'accept_offer', label: `Setujui ${rp(amount)}`, reason: 'Selisihnya kecil dibanding lama proses banding' };
      c.revision += 1;
      c.history.unshift({ at: c.offer.counter.at, text: `Pembeli meminta ${rp(amount)}.`, tool: null });
      const r = curRound(c), wait = latest(c, r, 6);
      if (wait) Object.assign(wait, { status: 'done', label: `Pembeli minta ${rp(amount)}`, finished_at: c.offer.counter.at, result_ringkas: `Tawaranmu ${rp(c.offer.amount)} dijawab dengan permintaan ${rp(amount)}.` });
      trace(c).push(decisionStep(r + 1, 'Menunggu persetujuanmu', { started_at: c.offer.counter.at, gate: 'G3' }));
      return true;
    },
    // Putaran kedua langsung (untuk daftar kondisi): tawaran sudah terkirim, lalu pembeli minta nominal lain.
    offerThenCounter(id) {
      const c = findCase(id);
      if (!c) return false;
      const amount = c.options.find(o => o.key === 'partial').default_amount;
      ensureWaiting(c);
      const ap = { option: 'partial', amount, calls: [{ endpoint: 'returns.offer' }], action: `Tawarkan refund ${rp(amount)}`, payload_hash: '61f330c8'.padEnd(64, '0') };
      applyApproval(ap, c);
      addAudit(ap, c, 'sent');
      return fixtureApi.dev.buyerCounter(id);
    },
    appealResult(id, won) {
      const c = findCase(id);
      if (!c || c.status !== 'appeal_in_progress') return false;
      const now = new Date().toISOString();
      c.status = 'done';
      c.outcome = { type: won ? 'appeal_won' : 'appeal_lost', amount: won ? 0 : c.item.price, at: now };
      c.history.unshift({ at: now, text: won ? 'Marketplace mengabulkan banding.' : 'Marketplace menolak banding. Dana dikembalikan ke pembeli.', tool: null });
      const wait = latest(c, curRound(c), 6);
      if (wait) Object.assign(wait, won
        ? { status: 'done', label: 'Marketplace mengabulkan banding', result_ringkas: `Dana ${rp(c.item.price)} tetap jadi milikmu.`, finished_at: now }
        : { status: 'failed', status_text: 'Ditolak', label: 'Marketplace menolak banding', result_ringkas: `Dana ${rp(c.item.price)} dikembalikan ke pembeli.`, finished_at: now });
      return true;
    },
    telegramConnect() { tgConnected = true; },
    telegramReset() { tgConnected = false; },
    reset() {
      db = makeFixtures(); loggedIn = true; flags.clear(); approvals.clear();
      tgConnected = db.session.telegram.connected; newReturnPending = false; emitDev();
    }
  }
};
