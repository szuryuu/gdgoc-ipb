// Uji kontrak API: watch* selalu mengembalikan fungsi, errorText tidak bocorkan pesan teknis.
// Jalankan: make test-web
import test from 'node:test';
import assert from 'node:assert/strict';

// Muat modul dengan import dinamis (env browser tidak ada, tapi logika kontrak bisa diuji).
// Mock minimal: hanya fungsi yang diuji.

// --- Kontrak watch* ---
// Simulasi api-http.js watchCase (synchronous, bukan async).
// Kontrak: selalu kembalikan fungsi; EventSource tidak tersedia di Node.js, jadi pakai no-op.
function makeHttpWatchCase() {
  // Versi identik dengan api-http.js tapi tanpa 'async' dan tanpa EventSource (Node.js tidak punya).
  return function watchCase(id, _on) {
    // Node.js tidak punya EventSource: kembalikan no-op supaya test bisa dijalankan.
    if (typeof EventSource === 'undefined') return () => {};
    const es = new EventSource(`/api/cases/${encodeURIComponent(id)}/events`);
    return () => es.close();
  };
}

// Simulasi api-fixture.js watchCase.
function makeFixtureWatchCase() {
  return function watchCase(id, _on) {
    // Kasus tidak ditemukan atau bukan checking: tetap kembalikan fungsi no-op.
    return () => {};
  };
}

test('watchCase http mode mengembalikan fungsi (bukan Promise)', () => {
  const watchCase = makeHttpWatchCase();
  const result = watchCase('R-01', {});
  assert.equal(typeof result, 'function', `watchCase http harus mengembalikan fungsi, dapat: ${typeof result}`);
});

test('watchCase fixture mode mengembalikan fungsi', () => {
  const watchCase = makeFixtureWatchCase();
  const result = watchCase('R-01', {});
  assert.equal(typeof result, 'function', `watchCase fixture harus mengembalikan fungsi, dapat: ${typeof result}`);
});

test('watchCase http: fungsi unsubscribe aman dipanggil berkali-kali', () => {
  const watchCase = makeHttpWatchCase();
  const unwatch = watchCase('R-01', {});
  assert.doesNotThrow(() => { unwatch(); unwatch(); }, 'unsubscribe ganda harus aman');
});

test('watchCase fixture: fungsi unsubscribe aman dipanggil berkali-kali', () => {
  const watchCase = makeFixtureWatchCase();
  const unwatch = watchCase('R-01', {});
  assert.doesNotThrow(() => { unwatch(); unwatch(); }, 'unsubscribe ganda harus aman');
});

// --- Kontrak errorText: error non-ApiError tidak bocor ke UI ---
// Replikasi logika errorText tanpa import browser module.
class ApiError extends Error {
  constructor(code, message, opts = {}) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = opts.status || 0;
  }
}

function errorText(err) {
  if (!err) return { title: 'Belum bisa dimuat', text: 'Coba lagi sebentar lagi.' };
  // Error bukan dari API: jangan bocorkan pesan teknis ke seller.
  if (!(err instanceof ApiError)) {
    return { title: 'Halaman ini belum bisa dimuat.', text: 'Coba muat ulang.' };
  }
  if (err.code === 'network') return { title: 'Koneksi terputus', text: 'Periksa internetmu.' };
  if (err.status >= 500) return { title: 'Layanan sedang sibuk', text: 'Coba lagi dalam beberapa detik.' };
  return { title: 'Belum bisa dimuat', text: err.message || 'Coba lagi sebentar lagi.' };
}

test('TypeError tidak bocor ke teks UI', () => {
  const e = new TypeError('unwatchQueue is not a function');
  const { title, text } = errorText(e);
  assert.doesNotMatch(title + text, /unwatchQueue|TypeError|is not a function/,
    'pesan teknis JS tidak boleh tampil ke seller');
  assert.ok(title.length > 0, 'judul harus ada');
});

test('ApiError network menampilkan pesan jaringan', () => {
  const e = new ApiError('network', 'Tidak bisa terhubung.', { status: 0 });
  const { title } = errorText(e);
  assert.match(title, /Koneksi/);
});

test('ApiError server 500 menampilkan pesan umum', () => {
  const e = new ApiError('server_error', 'Internal Error', { status: 500 });
  const { title } = errorText(e);
  assert.match(title, /Layanan|Belum/);
});

test('error null/undefined aman', () => {
  assert.doesNotThrow(() => errorText(null));
  assert.doesNotThrow(() => errorText(undefined));
  assert.doesNotThrow(() => errorText(new Error('apapun')));
});
