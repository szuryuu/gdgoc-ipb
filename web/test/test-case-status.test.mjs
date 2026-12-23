import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const trace = readFileSync(new URL('../js/trace.js', import.meta.url), 'utf8');
const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');

test('langkah yang dilewati menampilkan alasan sekali saja', () => {
  assert.match(trace, /case 'skipped': \{[\s\S]*skipped\.catatan/);
  assert.doesNotMatch(trace, /case 'skipped': return 'dilewati'/);
});

test('kotak tenggat menjelaskan kasus uji tanpa tenggat', () => {
  assert.match(view, /const isTestCase = c => String\(c\.return_sn \|\| ''\)\.startsWith\('DEMO-MOCK-'\)/);
  assert.match(view, /'Kasus uji, tanpa tenggat'/);
  assert.match(view, /noDeadline \? 'Tanpa tenggat'/);
});
