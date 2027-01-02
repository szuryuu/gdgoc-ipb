import test from 'node:test';
import assert from 'node:assert/strict';
import { spreadMarks } from '../js/marks.js';

const gaps = xs => [...xs].sort((a, b) => a - b).slice(1).map((x, i) => x - [...xs].sort((a, b) => a - b)[i]);

test('penanda yang berdekatan diberi jarak dan tetap di dalam garis', () => {
  for (const [xs, width] of [[[0, 4, 9, 12], 500], [[498, 499, 500], 500], [[100, 101, 400], 500], [[0, 0, 0, 0, 0, 0, 0, 0, 0], 240]]) {
    const out = spreadMarks(xs, width, 48), need = Math.min(48, width / (xs.length - 1));
    assert.ok(out.every(x => x >= -1e-6 && x <= width + 1e-6), String(out));
    assert.ok(gaps(out).every(g => g >= need - 1e-6), String(out));
  }
});

test('penanda yang sudah renggang tidak digeser', () => {
  assert.deepEqual(spreadMarks([300, 50], 500, 48), [300, 50]);
  assert.deepEqual(spreadMarks([20], 500, 48), [20]);
});
