// Antrean setelah SSE "done": daftar diganti di tempat, kata kunci dan filter tetap, tanpa render ulang halaman.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

// install.js memasang listener global saat dimuat; di Node tidak ada.
globalThis.addEventListener = () => {};

class El {
  constructor(attrs = {}) { Object.assign(this, { innerHTML: '', value: '', textContent: '', listeners: {}, writes: 0 }, attrs); }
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

  // filter status yang dipilih juga tetap setelah pembaruan
  els['.queue-filter-chips'].listeners.click({ target: { closest: () => ({ dataset: { status: 'needs_decision' } }) } });
  view.update([case_('R-01', 'Lampu meja LED', 'done'), first[1], first[2]]);
  assert.match(els['#queueLeadBody'].innerHTML, /R-03/);
  assert.doesNotMatch(els['#queueLeadBody'].innerHTML, /R-01/);
  assert.equal(replaced.at(-1), '#/antrean?q=lampu&status=needs_decision');
});

test('SSE done refreshes the list in place and watches the next checking case', async () => {
  const { watchChecking, setCases } = await load();
  const watched = [];
  const handlers = [];
  const checking = [case_('R-01', 'Lampu meja LED', 'checking'), case_('R-02', 'Botol minum', 'checking', { deadline_at: '2030-02-01T00:00:00Z' })];
  setCases(checking);
  let fresh = [case_('R-01', 'Lampu meja LED', 'needs_decision'), checking[1]];
  const ctx = {
    isCurrent: () => true,
    api: { mode: 'http', listCases: async () => fresh, watchCase: (id, on) => { watched.push(id); handlers.push(on); return () => watched.push(`stop ${id}`); } }
  };
  const updates = [];
  const view = { update: list => updates.push(list) };

  watchChecking(ctx, view);
  assert.deepEqual(watched, ['R-01']);
  await handlers[0].done({ status: 'needs_decision' });
  assert.equal(updates.length, 1);
  assert.equal(updates[0][0].status, 'needs_decision');
  assert.deepEqual(watched.slice(1), ['stop R-01', 'R-02'], 'aliran lama ditutup, kasus checking berikutnya diawasi');

  // pindah halaman: tidak ada pembaruan lagi
  ctx.isCurrent = () => false;
  fresh = [case_('R-01', 'Lampu meja LED', 'needs_decision'), case_('R-02', 'Botol minum', 'needs_decision')];
  await handlers[1].done({ status: 'needs_decision' });
  assert.equal(updates.length, 1);
});

test('queue.js never re-renders the whole page from a live update', () => {
  const src = readFileSync(new URL('../js/views/queue.js', import.meta.url), 'utf8');
  const watch = src.slice(src.indexOf('export function watchChecking'), src.indexOf('function bindInstall'));
  assert.doesNotMatch(watch, /render\(ctx, app\)/);
  assert.doesNotMatch(watch, /ctx\.query/);
});
