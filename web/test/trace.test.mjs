// Uji logika linimasa Proses: status tahap, putaran, langkah kirim, mode http. Jalankan: make test-web
// Tidak ikut di-embed ke server (go:embed hanya css fonts js).
import test from 'node:test';
import assert from 'node:assert/strict';
import { stageStatus, groupTrace, withApproval, deriveTrace } from '../js/trace.js';

const step = (o) => ({ round: 1, stage: 1, step: 1, attempt: 1, kind: 'read', status: 'done', label: 'x', ...o });

test('status tahap dari status langkah', () => {
  assert.equal(stageStatus([]), 'pending');
  assert.equal(stageStatus([step({ status: 'queued' })]), 'pending');
  assert.equal(stageStatus([step({}), step({ step: 2, status: 'running' })]), 'running');
  assert.equal(stageStatus([step({}), step({ step: 2, status: 'waiting' }), step({ step: 3, status: 'failed' })]), 'failed');
  assert.equal(stageStatus([step({ status: 'skipped' })]), 'skipped');
  assert.equal(stageStatus([step({}), step({ step: 2, status: 'skipped' })]), 'done');
  assert.equal(stageStatus([step({ status: 'expired' })]), 'expired');
  assert.equal(stageStatus([step({}), step({ step: 2, status: 'queued' })]), 'running');
});

test('putaran kedua tidak menimpa putaran pertama, dan percobaan terakhir menentukan status', () => {
  const steps = [
    step({ stage: 4, status: 'done' }), step({ stage: 5, kind: 'write', status: 'failed' }),
    step({ stage: 5, kind: 'write', status: 'done', attempt: 2 }),
    step({ stage: 6, kind: 'wait', status: 'done', label: 'Pembeli minta Rp25.600' }),
    step({ round: 2, stage: 4, kind: 'decision', status: 'waiting', gate: 'G3' })
  ];
  const rounds = groupTrace(steps);
  assert.equal(rounds.length, 2);
  assert.equal(rounds[0].stages.length, 6);
  assert.deepEqual(rounds[1].stages.map(s => s.no), [4, 5, 6]);
  assert.equal(rounds[0].stages[4].status, 'done');          // kirim ulang berhasil
  assert.equal(rounds[0].stages[4].steps.length, 2);           // percobaan gagal tetap terlihat
  assert.equal(rounds[1].stages[0].status, 'waiting');
  assert.equal(rounds[1].stages[0].open, true);
  assert.match(rounds[1].title, /^Putaran 2 · pembeli minta Rp25\.600$/);
  assert.equal(rounds[0].stages[2].status, 'pending');         // tanpa data: belum dimulai, tidak dikarang
});

test('langkah kirim yang menunggu persetujuan mengikuti panel persetujuan yang terbuka', () => {
  const ap = { gate: 'G2', payload_hash: 'a'.repeat(64), calls: [{ endpoint: 'returns.dispute', args: {} }, { endpoint: 'returns.upload_proof', args: {} }] };
  const base = [step({ stage: 4, kind: 'decision', status: 'waiting' }), step({ stage: 5, kind: 'write', status: 'queued', tool: 'returns.confirm' })];
  const merged = withApproval(base, ap, 'dispute');
  const s5 = merged.filter(s => s.stage === 5);
  assert.deepEqual(s5.map(s => s.tool), ['returns.dispute', 'returns.upload_proof']);
  assert.equal(s5[0].payload_hash, 'a'.repeat(64));
  assert.equal(merged.filter(s => s.stage === 4).length, 1);
});

test('mode http: trace dari data kasus dan riwayat, tahap tanpa data belum dimulai', () => {
  const c = { id: 'R-01', status: 'appeal_in_progress', steps: [{ label: 'Ambil detail retur', tool: 'returns.get_return_detail', status: 'done' }] };
  const audit = [{ case_id: 'R-01', at: '2026-12-12T08:00:00Z', action: 'Ajukan banding', endpoints: ['returns.dispute', 'returns.upload_proof'], approved_by: 'Dewi', result: 'sent', payload_hash: 'b'.repeat(64) }];
  const rounds = groupTrace(deriveTrace(c, audit));
  const st = rounds[0].stages.map(s => s.status);
  assert.deepEqual(st, ['done', 'pending', 'pending', 'done', 'done', 'running']);
});

test('langkah keputusan menyebut nominal untuk tawaran dan tawaran balik', () => {
  const ap = { gate: 'G3', amount: 25600, payload_hash: 'c'.repeat(64), calls: [{ endpoint: 'returns.accept_offer', args: {} }] };
  const merged = withApproval([], ap, 'accept_offer');
  assert.equal(merged.find(s => s.stage === 4).label, 'Menunggu persetujuanmu: Terima tawaran balik Rp25.600');
});


test('sisa antrean percobaan yang tertunda hilang setelah pilihan dihitung', () => {
  const steps = [step({}), step({ stage: 2, step: 1 }), step({ stage: 2, step: 2, status: 'queued', kind: 'wait' })];
  const second = list => groupTrace(list)[0].stages.find(s => s.no === 2);
  assert.equal(second(steps).status, 'running');
  const done = second([...steps, step({ stage: 3, step: 1, kind: 'analyze' })]);
  assert.equal(done.status, 'done');
  assert.equal(done.steps.length, 1);
});
