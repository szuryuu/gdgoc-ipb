import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const trace = readFileSync(new URL('../js/trace.js', import.meta.url), 'utf8');
const testCase = readFileSync(new URL('../js/views/test-case.js', import.meta.url), 'utf8');
const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');
const proses = readFileSync(new URL('../js/views/proses.js', import.meta.url), 'utf8');
const css = readFileSync(new URL('../css/app.css', import.meta.url), 'utf8');

test('langkah yang dilewati menampilkan alasan sekali saja', () => {
  assert.match(trace, /case 'skipped': \{[\s\S]*skipped\.catatan/);
  assert.doesNotMatch(trace, /case 'skipped': return 'dilewati'/);
});

test('kotak tenggat menjelaskan kasus uji tanpa tenggat', () => {
  assert.match(view, /const isTestCase = c => String\(c\.return_sn \|\| ''\)\.startsWith\('DEMO-MOCK-'\)/);
  assert.match(view, /'Kasus uji, tanpa tenggat'/);
  assert.match(view, /noDeadline \? 'Tanpa tenggat'/);
});

test('kasus uji mempertahankan label tombol saat batas unggah tercapai', () => {
  assert.match(testCase, /id="send" type="submit">Buat dan periksa kasus/);
  assert.match(testCase, /send\.disabled=true;\n      \} else if/);
  assert.doesNotMatch(testCase, /send\.textContent=message/);
});

test('panel gagal hanya menawarkan periksa ulang dan live region mengikuti status nyata', () => {
  assert.doesNotMatch(view, /Unggah ulang video packing/);
  assert.match(view, /latest\.status === 'check_failed'\) toast\(latest\.check_error \|\| 'Pemeriksaan gagal\.', 'err'\)/);
  assert.match(view, /latest\.status === 'needs_decision'\) toast\(replyReevaluation \? 'Balasan pembeli selesai diperiksa\. Pilihan sudah diperbarui\.' : 'Pemeriksaan selesai\. Saran sudah siap\.'/);
  assert.match(trace, /: `di \$\{head\(f\.label\)\}`/);
  assert.match(proses, /const joiner = st\.status === 'failed' \? ' ' : ' · '/);
});

test('pesan kasus tidak menjanjikan notifikasi Telegram untuk tahap pemeriksaan dan kartu bukti tetap rata', () => {
  assert.doesNotMatch(view, /notifikasi Telegram/);
  assert.match(css, /\.cpage figure>\.capsub\{margin-top:auto\}/);
});
