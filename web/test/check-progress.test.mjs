import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { elapsedSeconds, evidenceCardStatus, progressSegments, renderCheckProgress } from '../js/check-progress.js';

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

test('progress stripe animation has an explicit reduced-motion override', () => {
  const css = readFileSync(new URL('../css/app.css', import.meta.url), 'utf8');
  assert.match(css, /@media \(prefers-reduced-motion:reduce\)/);
  assert.match(css, /\.check-progress__seg--running\{animation:none;background-image:none\}/);
});
