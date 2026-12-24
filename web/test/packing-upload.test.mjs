import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const main = readFileSync(new URL('../js/main.js', import.meta.url), 'utf8');
const upload = readFileSync(new URL('../js/views/upload.js', import.meta.url), 'utf8');
const caseView = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');
const httpAPI = readFileSync(new URL('../js/api-http.js', import.meta.url), 'utf8');

test('capability upload aktif dan rute menampilkan formulir', () => {
  assert.match(main, /re: \/\^\\\/unggah\$\/, view: uploadView, layout: 'app', title: 'Unggah video packing', capability: 'upload'/);
  assert.match(upload, /<form id="upForm"/);
  assert.match(upload, /Unggah video packing/);
  assert.match(httpAPI, /xhr\.open\('POST', '\/api\/uploads'\)/);
});

test('kasus tanpa packing mengarah ke upload dengan nomor pesanan', () => {
  assert.match(caseView, /Tidak ada video packing/);
  assert.match(caseView, /href="#\/unggah\?order=\$\{encodeURIComponent\(c\.order_sn\)\}"/);
  assert.match(caseView, /Unggah video packing/);
});
