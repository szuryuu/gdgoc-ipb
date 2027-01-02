import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { createProgressMemory, elapsedSeconds, evidenceCardStatus, progressSegments, renderCheckProgress } from '../js/check-progress.js';

const evidence = {
  buyer: { label: 'Video unboxing pembeli', media: 'buyer.mp4' },
  seller: { label: 'Video packing kamu', media: 'packing.mp4' }
};
const c = (overrides = {}) => ({ status: 'checking', evidence, findings: [{ side: 'seller' }], ...overrides });
const done = (stage, step, label, tool = 'returns.get_return_detail') => ({ round: 1, stage, step, attempt: 1, status: 'done', label, tool, started_at: '2026-01-01T00:00:00Z', finished_at: '2026-01-01T00:00:01Z' });

function runningSteps() {
  return [
    done(1, 1, 'Ambil detail retur'),
    done(2, 1, 'Buka video packing', 'evidence.open_packing_video'),
    { ...done(2, 2, 'Lihat video unboxing pembeli', 'evidence.open_buyer_evidence'), status: 'running', started_at: '2026-01-01T00:02:00Z', finished_at: null, result_ringkas: null },
    { ...done(3, 1, 'Bandingkan bukti', 'vision.compare_evidence'), status: 'queued', started_at: null, finished_at: null }
  ];
}

test('progress panel covers idle, running, delayed, and failed states', () => {
  const idle = renderCheckProgress(c({ status: 'not_checked' }), []);
  assert.equal(idle.state, 'idle');
  assert.match(idle.html, /Belum dimulai/);
  assert.match(idle.html, /id="startCheck"/);
  assert.doesNotMatch(idle.html, /checkElapsed/);

  const running = renderCheckProgress(c(), runningSteps());
  assert.equal(running.state, 'running');
  assert.equal(running.activeSegment.kind, 'buyer');
  assert.match(running.html, /Lihat video unboxing pembeli/);
  assert.match(running.html, /role="progressbar"/);
  assert.match(running.html, /Langkah 4 dari 5: Lihat video unboxing pembeli/);
  assert.match(running.html, /data-started-at="2026-01-01T00:02:00Z"/);

  const waiting = renderCheckProgress(c({ check_state: 'waiting_model', check_retry_at: '2026-01-01T03:04:00Z' }), runningSteps().map(s => s.status === 'running' ? { ...s, status: 'queued', started_at: null } : s));
  assert.equal(waiting.state, 'waiting');
  assert.match(waiting.html, /Pemeriksa sedang sibuk\. Dicoba lagi otomatis sekitar pukul/);

  const failed = renderCheckProgress(c({ status: 'check_failed', check_error: 'Video unboxing tidak bisa diperiksa.' }), runningSteps().map(s => s.tool === 'evidence.open_buyer_evidence' ? { ...s, status: 'failed' } : s));
  assert.equal(failed.state, 'failed');
  assert.equal(failed.activeSegment.kind, 'buyer');
  assert.match(failed.html, /Video unboxing tidak bisa diperiksa/);
  assert.match(failed.html, /id="recheck"/);
  assert.match(failed.html, /role="alert"/);
});

test('active segment changes only when server trace status changes', () => {
  const first = progressSegments(c(), runningSteps());
  const next = progressSegments(c(), runningSteps().map(s => s.status === 'running' ? { ...s, status: 'done', finished_at: '2026-01-01T00:03:00Z' } : s).map(s => s.tool === 'vision.compare_evidence' ? { ...s, status: 'running', started_at: '2026-01-01T00:03:00Z' } : s));
  assert.equal(first.activeSegment.kind, 'buyer');
  assert.equal(next.activeSegment.kind, 'compare');
  assert.notEqual(first.signature, next.signature);
});

test('elapsed time uses the server started_at timestamp', () => {
  assert.equal(elapsedSeconds('2026-01-01T00:02:00Z', Date.parse('2026-01-01T00:03:07Z')), 67);
  assert.equal(evidenceCardStatus('buyer', c(), runningSteps()), 'Sedang dilihat…');
});

const count = html => /check-progress__count">(\d+\/\d+)</.exec(html)[1];
const doneAll = steps => steps.map(s => ({ ...s, status: 'done', finished_at: s.finished_at || '2026-01-01T00:03:00Z' }));

test('tape count never drops when a stale or empty trace snapshot arrives', () => {
  const memory = createProgressMemory();
  assert.equal(count(renderCheckProgress(c(), runningSteps(), memory).html), '4/5');
  // SSE tersambung: snapshot kosong/telat sempat dibaca, mentahnya 1/5
  assert.equal(count(renderCheckProgress(c(), [], null).html), '1/5');
  const stale = renderCheckProgress(c(), [], memory);
  assert.equal(count(stale.html), '4/5');
  assert.equal(stale.valueNow, 4);
  assert.match(stale.valueText, /^Langkah 4 dari 5/);
  assert.equal(stale.segments.find(s => s.kind === 'data').status, 'done');
  assert.equal(count(renderCheckProgress(c(), runningSteps(), memory).html), '4/5');
});

test('a finished segment stays done when its step becomes active again', () => {
  const memory = createProgressMemory();
  const first = runningSteps().map(s => s.status === 'running' ? { ...s, status: 'done', finished_at: '2026-01-01T00:03:00Z' } : s);
  const afterUnboxing = renderCheckProgress(c(), first, memory);
  assert.equal(afterUnboxing.activeSegment.kind, 'compare');
  assert.equal(count(afterUnboxing.html), '5/5');
  // tindak lanjut checklist: packing dibuka lagi
  const followUp = [...first, { ...done(2, 3, 'Buka video packing lagi', 'evidence.open_packing_video'), status: 'running', finished_at: null }];
  assert.equal(progressSegments(c(), followUp).activeSegment.kind, 'packing');
  const held = renderCheckProgress(c(), followUp, memory);
  assert.equal(count(held.html), '5/5');
  assert.equal(held.segments.find(s => s.kind === 'packing').status, 'done');
  assert.ok(held.done >= afterUnboxing.done);
  assert.equal(evidenceCardStatus('seller', c(), followUp, memory), 'Sudah dilihat · 1 temuan');
});

test('tape memory resets only when a new check starts', () => {
  const memory = createProgressMemory();
  assert.equal(count(renderCheckProgress(c({ check_started_at: '2026-01-01T00:00:00Z' }), runningSteps(), memory).html), '4/5');
  // polling berikutnya tanpa langkah berjalan tidak menurunkan angka
  assert.equal(count(renderCheckProgress(c({ check_started_at: '2026-01-01T00:00:00Z' }), [], memory).html), '4/5');
  // gagal, lalu periksa ulang
  const failedSteps = runningSteps().map(s => s.tool === 'evidence.open_buyer_evidence' ? { ...s, status: 'failed' } : s);
  assert.equal(count(renderCheckProgress(c({ status: 'check_failed', check_error: 'x' }), failedSteps, memory).html), '4/5');
  assert.equal(count(renderCheckProgress(c({ check_started_at: '2026-01-01T01:00:00Z' }), [], memory).html), '1/5');
  // pemeriksaan berjalan lalu waktu mulai berganti
  renderCheckProgress(c({ check_started_at: '2026-01-01T01:00:00Z' }), runningSteps(), memory);
  assert.equal(count(renderCheckProgress(c({ check_started_at: '2026-01-01T02:00:00Z' }), [], memory).html), '1/5');
  // belum dicek: mulai dari nol
  renderCheckProgress(c(), runningSteps(), memory);
  assert.equal(count(renderCheckProgress(c({ status: 'not_checked' }), [], memory).html), '0/5');
  assert.equal(count(renderCheckProgress(c(), [], memory).html), '1/5');
});

test('progress stripe animation has an explicit reduced-motion override', () => {
  const css = readFileSync(new URL('../css/app.css', import.meta.url), 'utf8');
  assert.match(css, /@media \(prefers-reduced-motion:reduce\)/);
  assert.match(css, /\.check-progress__seg--running\{animation:none;background-image:none\}/);
});

test('persiapan video tidak kosong saat video sudah sedang dilihat', () => {
  const c = { status: 'checking', check_step: 'received', evidence: { buyer: { label: 'Video unboxing pembeli' }, seller: { label: 'Video packing kamu' } } };
  const row = (stage, step, tool, status) => ({ round: 1, stage, step, tool, status, label: tool });
  const data = row(1, 1, 'returns.get_detail', 'done');
  const of = steps => progressSegments(c, steps).segments.map(s => `${s.id}:${s.status}`);
  assert.deepEqual(of([data, row(2, 1, 'evidence.open_packing_video', 'running'), row(2, 2, 'evidence.open_buyer_evidence', 'running')]),
    ['data:done', 'prepare:done', 'packing:running', 'buyer-1:running', 'compare:pending']);
  assert.equal(of([{ ...data, status: 'running' }])[1], 'prepare:pending');
});

test('periksa ulang: langkah data tidak kosong saat video sudah sedang dilihat', () => {
  const c = { status: 'checking', check_step: 'received', evidence: { buyer: { label: 'Video unboxing pembeli' }, seller: { label: 'Video packing kamu' } } };
  const steps = [{ round: 1, stage: 1, step: 1, tool: 'returns.get_detail', status: 'queued', label: 'x' }, { round: 1, stage: 2, step: 1, tool: 'evidence.open_packing_video', status: 'running', label: 'y' }];
  assert.deepEqual(progressSegments(c, steps).segments.slice(0, 3).map(s => s.status), ['done', 'done', 'running']);
});
