// Implementasi API dengan data contoh di memori, untuk mengerjakan antarmuka sebelum backend siap.
// Bentuk data dan kode error sama dengan docs/API.md, jadi tampilan tidak perlu diubah saat pindah ke api-http.js.
import { ApiError } from './errors.js';
import { makeFixtures, STANDARD_STEPS } from './fixtures.js';

const clone = v => (v === undefined ? v : JSON.parse(JSON.stringify(v)));
const rp = n => 'Rp' + Math.round(n).toLocaleString('id-ID');

// Kondisi uji. Yang sekali-pakai otomatis mati setelah terpicu, supaya tombol "Coba lagi" bisa berhasil.
export const FLAGS = {
  'belum-masuk': 'Belum masuk (sesi kosong saat aplikasi dibuka)',
  'sesi-habis': 'Sesi habis di tengah jalan (semua panggilan 401)',
  'offline': 'Koneksi putus (semua panggilan gagal jaringan)',
  'gagal-muat': 'Server error saat memuat antrean, kasus, dan riwayat',
  'lambat': 'Server lambat (2 detik per panggilan)',
  'kosong': 'Toko belum punya retur sama sekali',
  'beres': 'Semua retur sudah dijawab (tidak ada yang menunggu keputusan atau sedang dicek)',
  'dicek': 'Tidak ada retur yang menunggu keputusan, sebagian masih dicek',
  'cek-gagal': 'Pemeriksaan kasus gagal di tengah jalan',
  'kirim-gagal': 'Aksi berikutnya ditolak marketplace (sekali)',
  'kedaluwarsa': 'Persetujuan berikutnya kedaluwarsa (sekali)',
  'berubah': 'Kasus berubah sebelum persetujuan dikirim (sekali)',
  'unggah-gagal': 'Unggahan berikutnya terputus di 60% (sekali)',
  'login-gagal': 'Masuk gagal (Google dan toko contoh)',
  'toko-ditolak': 'Izin toko ditolak di halaman marketplace',
  'telegram-kedaluwarsa': 'Kode Telegram kedaluwarsa setelah 8 detik',
  'riwayat-kosong': 'Riwayat keputusan masih kosong',
  'belum-terhubung': 'Akun sudah masuk, tapi toko belum terhubung'
};
const ONE_SHOT = new Set(['kirim-gagal', 'kedaluwarsa', 'berubah', 'unggah-gagal']);

let db = makeFixtures();
let loggedIn = true;
const flags = new Set();
const approvals = new Map();
let tgConnected = db.session.telegram.connected;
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
}

const findCase = id => db.cases.find(c => c.id === String(id).toUpperCase());
function summary(c) {
  const { id, return_sn, order_sn, title, reason, item, thumb, status, deadline_at, suggestion, outcome } = c;
  return clone({ id, return_sn, order_sn, title, reason, item, thumb, status, deadline_at, suggestion, outcome });
}
function detail(c) {
  const d = clone(c);
  delete d._after;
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
    action: 'Ajukan banding', message: 'Banding terkirim bersama buktinya.'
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

  async session() {
    await latency();
    if (on('offline')) throw new ApiError('network', 'Tidak bisa terhubung ke server.', { status: 0, retryable: true });
    if (on('belum-masuk') || on('sesi-habis') || !loggedIn) throw new ApiError('unauthenticated', 'Belum masuk.', { status: 401 });
    return sessionObj();
  },
  async demoLogin() {
    await guard({ auth: false });
    if (on('login-gagal')) throw new ApiError('server_error', 'Toko contoh belum bisa dibuka.', { status: 500, retryable: true });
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
    return { deep_link: 'https://t.me/ReturJagaBot?start=K7Q2M9', code: 'K7Q2M9', expires_at: new Date(Date.now() + ttl).toISOString() };
  },
  async telegramStatus() { await guard(); return { connected: tgConnected }; },

  async listCases() {
    await guard({ load: true });
    let list = db.cases;
    if (on('kosong')) list = [];
    if (on('beres')) list = list.filter(c => c.status !== 'needs_decision' && c.status !== 'checking');
    if (on('dicek')) list = list.filter(c => c.status !== 'needs_decision');
    return list.map(summary);
  },
  async getCase(id) {
    await guard({ load: true });
    const c = findCase(id);
    if (!c || on('kosong')) throw new ApiError('not_found', `Kasus ${id} tidak ditemukan.`, { status: 404 });
    return detail(c);
  },
  async recheck(id) {
    await guard();
    const c = findCase(id);
    if (!c) throw new ApiError('not_found', 'Kasus tidak ditemukan.', { status: 404 });
    c.status = 'checking';
    delete c.check_error;
    c.steps = STANDARD_STEPS.map(([label, tool]) => ({ label, tool, status: 'queued', ms: null }));
    return null;
  },

  watchCase(id, cb) {
    const c = findCase(id);
    const timers = [];
    if (!c || c.status !== 'checking') return () => {};
    const failAt = on('cek-gagal') ? 4 : -1;
    let t = 400;
    STANDARD_STEPS.forEach(([label, tool, ms], index) => {
      timers.push(setTimeout(() => {
        if (index === failAt) {
          c.status = 'check_failed';
          c.check_error = 'Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong.';
          c.steps[index] = { label, tool, status: 'failed', ms: null };
          for (let k = index + 1; k < c.steps.length; k++) c.steps[k].status = 'queued';
          cb.failed && cb.failed({ index, message: 'Video packing tidak bisa dibaca. File-nya mungkin rusak atau terpotong.' });
          timers.forEach(clearTimeout);
          return;
        }
        c.steps[index] = { label, tool, status: 'running', ms: null };
        cb.step && cb.step({ index, label, tool, status: 'running' });
      }, t));
      t += 650;
      timers.push(setTimeout(() => {
        if (c.status !== 'checking') return;
        c.steps[index] = { label, tool, status: 'done', ms };
        cb.step && cb.step({ index, label, tool, status: 'done', ms });
        if (index === STANDARD_STEPS.length - 1) {
          if (c._after) Object.assign(c, clone(c._after));
          c.status = 'needs_decision'; c.revision += 1;
          cb.done && cb.done({ status: 'needs_decision' });
        }
      }, t));
      t += 150;
    });
    return () => timers.forEach(clearTimeout);
  },

  async createApproval(id, { option, amount, revision }) {
    await guard();
    const c = findCase(id);
    if (!c) throw new ApiError('not_found', 'Kasus tidak ditemukan.', { status: 404 });
    if (option === 'partial') {
      if (!Number.isInteger(amount) || amount < 1 || amount >= c.item.price)
        throw new ApiError('invalid_input', `Nominal harus antara Rp1 dan ${rp(c.item.price - 1)}.`, { status: 422, field: 'amount' });
    }
    if (option === 'accept_offer') {
      if (!c.offer || !c.offer.counter) throw new ApiError('invalid_input', 'Pembeli belum meminta nominal lain.', { status: 422 });
      amount = c.offer.counter.amount;
    }
    const base = buildApproval(c, option, amount);
    const id2 = 'apr_' + (++seq).toString(16);
    const ap = { id: id2, option, case_id: c.id, revision, ...base };
    ap.payload_hash = await hash({ option, sn: c.return_sn, amount: ap.amount, calls: ap.calls });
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
    if (consume('kedaluwarsa') || Date.parse(ap.expires_at) < Date.now()) {
      addAudit(ap, c, 'expired');
      throw new ApiError('approval_expired', 'Persetujuan sudah lewat 30 menit.', { status: 409 });
    }
    if (consume('berubah')) {
      c.revision += 1;
      c.history.unshift({ at: new Date().toISOString(), text: 'Pembeli menambahkan foto baru.', tool: null });
    }
    if (ap.revision !== c.revision || ap.payload_hash !== payloadHash) {
      throw new ApiError('case_changed', 'Kasusnya berubah sejak saran dibuat.', { status: 409 });
    }
    if (consume('kirim-gagal')) {
      addAudit(ap, c, 'failed');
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
    if (ap && !ap.used) { ap.used = true; addAudit(ap, findCase(ap.case_id), 'cancelled'); }
    return null;
  },

  async audit() {
    await guard({ load: true });
    return on('riwayat-kosong') ? [] : clone(db.audit);
  },

  upload({ order_sn }, onProgress) {
    return new Promise((resolve, reject) => {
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
    set(flag, value) { value ? flags.add(flag) : flags.delete(flag); emitDev(); },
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
      return true;
    },
    appealResult(id, won) {
      const c = findCase(id);
      if (!c || c.status !== 'appeal_in_progress') return false;
      const now = new Date().toISOString();
      c.status = 'done';
      c.outcome = { type: won ? 'appeal_won' : 'appeal_lost', amount: won ? 0 : c.item.price, at: now };
      c.history.unshift({ at: now, text: won ? 'Marketplace mengabulkan banding.' : 'Marketplace menolak banding. Dana dikembalikan ke pembeli.', tool: null });
      return true;
    },
    telegramConnect() { tgConnected = true; },
    telegramReset() { tgConnected = false; },
    reset() {
      db = makeFixtures(); loggedIn = true; flags.clear(); approvals.clear();
      tgConnected = db.session.telegram.connected; emitDev();
    }
  }
};
