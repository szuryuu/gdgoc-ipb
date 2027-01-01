import test from 'node:test';
import assert from 'node:assert/strict';
import { dropBox, videoType } from '../js/drop-files.js';

test('tipe video dibaca dari akhiran nama kalau sistem tidak mengirim MIME', () => {
  assert.equal(videoType({ name: 'paket.MP4', type: '' }), 'video/mp4');
  assert.equal(videoType({ name: 'paket.mov', type: '' }), 'video/quicktime');
  assert.equal(videoType({ name: 'paket.mkv', type: '' }), '');
  assert.equal(videoType({ name: 'paket.mp4', type: 'text/plain' }), 'text/plain');
});

test('kotak lepas tetap memakai input asli dengan label', () => {
  const html = dropBox({ id: 'buyer', accept: 'video/mp4', icon: '', empty: 'Pilih', meta: 'MP4', required: true });
  assert.match(html, /<input id="buyer" type="file" accept="video\/mp4" required aria-labelledby="buyerLbl">/);
});
