import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');
const proses = readFileSync(new URL('../js/views/proses.js', import.meta.url), 'utf8');
const trace = readFileSync(new URL('../js/trace.js', import.meta.url), 'utf8');

test('keyakinan rendah tidak menampilkan blok saran', () => {
  assert.match(view, /Belum ada saran/);
  assert.match(view, /bandingkan sendiri pilihan di bawah/);
  assert.doesNotMatch(view, /Keyakinan rendah\. Buktinya belum cukup/);
});

test('proses tidak menampilkan teks yatim saat tahap kosong', () => {
  assert.doesNotMatch(proses, /Belum ada langkah/);
});

test('keyakinan rendah meminta pilihan manual tanpa approval siap pakai', () => {
  assert.match(trace, /Pilih sendiri dari pilihan di bawah/);
  assert.match(view, /const first = lowConfidence \? null/);
  assert.match(view, /Menunggu pemeriksaan ulang/);
});

test('periksa ulang tersedia sebelum keputusan dikirim', () => {
  assert.match(view, /c\.status === 'check_failed'/);
  assert.match(view, /c\.status === 'needs_decision'\n          \? '<div class="acts"><button class="btn" id="recheck">Periksa ulang<\/button><\/div>'/);
});

test('case view keeps recommendations behind a successful analysis', () => {
  assert.match(view, /c\.status === 'not_checked'/);
  assert.match(view, /id="startCheck"/);
  assert.match(view, /c\.status === 'checking' && !c\.quota_blocked/);
  assert.match(view, /pollTimer = setInterval\(\(\) => load\(true\), 2500\)/);
});
