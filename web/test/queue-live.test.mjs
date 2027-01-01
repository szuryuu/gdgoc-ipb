// Antrean setelah SSE "done": daftar diganti di tempat, kata kunci dan filter tetap, tanpa render ulang halaman.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

// install.js memasang listener global saat dimuat; di Node tidak ada.
globalThis.addEventListener = () => {};

class El {
  constructor(attrs = {}) { this._innerHTML = ''; Object.assign(this, { value: '', textContent: '', listeners: {}, writes: 0 }, attrs); }
  get innerHTML() { return this._innerHTML; }
  set innerHTML(value) { this._innerHTML = value; this.writes++; }
  addEventListener(name, fn) { this.listeners[name] = fn; }
  querySelector() { return null; }
  querySelectorAll() { return []; }
  focus() {}
}

function makeApp() {
  const els = {
    '#queueSearch': new El(), '#queueLeadBody': new El(), '#queueOtherCards': new El(), '#queueResultsSummary': new El(),
    '.queue-filter-chips': new El(), '.intro p': new El()
  };
  let appWrites = 0;
  const app = {
    get innerHTML() { return ''; },
    set innerHTML(_) { appWrites += 1; },
    querySelector: sel => els[sel] || null,
    querySelectorAll: () => [],
    get appWrites() { return appWrites; }
  };
  return { app, els };
}

const case_ = (id, name, status, extra = {}) => ({
  id, order_sn: `ORD-${id}`, reason: 'Barang rusak', item: { name, price: 100000 }, thumb: null,
  status, deadline_at: '2030-01-01T00:00:00Z', quota_blocked: false, outcome: null, ...extra
});

async function load() {
  const queue = await import('../js/views/queue.js');
  const { setCases } = await import('../js/store.js');
  return { ...queue, setCases };
}

test('live update keeps the keyword and status filter from the current hash', async () => {
  const { mountQueueFilters, setCases } = await load();
  const replaced = [];
  globalThis.history = { replaceState: (_s, _t, url) => replaced.push(url), pushState: (_s, _t, url) => replaced.push(url) };
  const { app, els } = makeApp();
  const ctx = { query: { q: 'basi', status: 'done' }, onCleanup() {} };   // ctx.query sudah basi

  const first = [case_('R-01', 'Lampu meja LED', 'checking'), case_('R-02', 'Botol minum', 'checking'), case_('R-03', 'Lampu tidur', 'needs_decision')];
  setCases(first);
  const view = mountQueueFilters(ctx, app, first, null);

  // penjual mengetik kata kunci dan memilih filter setelah halaman terbuka
  els['#queueSearch'].value = 'lampu';
  els['.queue-filter-chips'].listeners.click({ target: { closest: () => ({ dataset: { status: 'all' } }) } });
  assert.match(els['#queueResultsSummary'].textContent, /Menampilkan 2 dari 3 kasus/);

  const appWritesBefore = app.appWrites;
  const second = [case_('R-01', 'Lampu meja LED', 'needs_decision'), first[1], first[2]];
  view.update(second);

  assert.equal(els['#queueSearch'].value, 'lampu', 'kata kunci tetap');
  assert.match(els['#queueResultsSummary'].textContent, /Menampilkan 2 dari 3 kasus/);
  assert.match(els['#queueLeadBody'].innerHTML, /R-01/);
  assert.match(els['#queueLeadBody'].innerHTML, /R-03/);
  assert.doesNotMatch(els['#queueLeadBody'].innerHTML + els['#queueOtherCards'].innerHTML, /R-02/, 'filter kata kunci tetap berlaku');
  assert.match(els['.queue-filter-chips'].innerHTML, /Perlu keputusan <span>2<\/span>/, 'hitungan chip ikut diperbarui');
  assert.match(els['.intro p'].innerHTML, /2 retur perlu keputusanmu/);
  assert.equal(app.appWrites, appWritesBefore, 'halaman tidak dirender ulang');
  const writesBeforeSameData = els['#queueLeadBody'].writes;
  assert.equal(view.update(second), false, 'data sama tidak menggambar ulang');
  assert.equal(els['#queueLeadBody'].writes, writesBeforeSameData);

  // filter status yang dipilih juga tetap setelah pembaruan
  els['.queue-filter-chips'].listeners.click({ target: { closest: () => ({ dataset: { status: 'needs_decision' } }) } });
  view.update([case_('R-01', 'Lampu meja LED', 'done'), first[1], first[2]]);
  assert.match(els['#queueLeadBody'].innerHTML, /R-03/);
  assert.doesNotMatch(els['#queueLeadBody'].innerHTML, /R-01/);
  assert.equal(replaced.at(-1), '#/antrean?q=lampu&status=needs_decision');
});

test('queue polling is serialized, pauses while hidden, and refreshes when visible', async () => {
  const { startQueueUpdates, setCases } = await load();
  setCases([]);
  const previous = { document: globalThis.document, setInterval: globalThis.setInterval, clearInterval: globalThis.clearInterval };
  let visibility;
  let nextID = 0;
  const timers = new Map();
  const doc = {
    hidden: false,
    addEventListener: (_name, fn) => { visibility = fn; },
    removeEventListener: () => { visibility = null; }
  };
  globalThis.document = doc;
  globalThis.setInterval = (fn, ms) => { const id = ++nextID; timers.set(id, { fn, ms, cleared: false }); return id; };
  globalThis.clearInterval = id => { if (timers.has(id)) timers.get(id).cleared = true; };
  let cleanup;
  const ctx = { isCurrent: () => true, handleError: () => false, onCleanup: fn => { cleanup = fn; }, api: { mode: 'fixture' } };
  let calls = 0;
  let release;
  const run = startQueueUpdates(ctx, () => {
    calls++;
    return calls === 1 ? new Promise(resolve => { release = resolve; }) : Promise.resolve();
  });
  const interval = [...timers.values()][0];
  assert.equal(interval.ms, 5000);
  const first = interval.fn();
  const overlap = interval.fn();
  assert.equal(calls, 1, 'requests do not overlap');
  release();
  await Promise.all([first, overlap]);
  assert.equal(calls, 2, 'queued SSE/timer refresh runs after the earlier request');

  doc.hidden = true;
  visibility();
  assert.equal(interval.cleared, true);
  const hiddenCalls = calls;
  await interval.fn();
  assert.equal(calls, hiddenCalls, 'hidden tab does not fetch');

  doc.hidden = false;
  visibility();
  await Promise.resolve(); await Promise.resolve();
  assert.equal(calls, hiddenCalls + 1, 'visible tab fetches immediately');
  cleanup();
  assert.equal(visibility, null);
  globalThis.document = previous.document;
  globalThis.setInterval = previous.setInterval;
  globalThis.clearInterval = previous.clearInterval;
});

test('fixture can start empty and surface a new return on the next poll', async () => {
  const { fixtureApi } = await import('../js/api-fixture.js');
  fixtureApi.dev.reset();
  fixtureApi.dev.set('kosong', true);
  fixtureApi.dev.set('retur-baru', true);
  assert.deepEqual(await fixtureApi.listCases(), []);
  const fresh = await fixtureApi.listCases();
  assert.equal(fresh.length, 1);
  assert.equal(fresh[0].id, 'R-99');
  fixtureApi.dev.reset();
});

test('queue live path never re-renders the page or shows transient-error toasts', () => {
  const src = readFileSync(new URL('../js/views/queue.js', import.meta.url), 'utf8');
  const watch = src.slice(src.indexOf('export function startQueueUpdates'));
  assert.doesNotMatch(watch, /render\(ctx, app\)/);
  assert.doesNotMatch(watch, /toast\(/);
});
