// Batas demo (masuk per jam, unggah harian): seller membaca pesan server yang menyebut batas dan kapan dibuka lagi.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { ApiError } from '../js/errors.js';
import { errorText } from '../js/ui.js';
import { demoLoginText } from '../js/views/login.js';
import { fixtureApi, FLAGS } from '../js/api-fixture.js';

const testCaseView = readFileSync(new URL('../js/views/test-case.js', import.meta.url), 'utf8');
const WHEN = /Coba lagi dalam .+ \(sekitar pukul \d\d\.\d\d WIB\)/;

test('masuk toko contoh yang kena batas per jam menampilkan pesan server, bukan teks gangguan', () => {
  const msg = 'Terlalu banyak toko contoh dibuka dari jaringan ini (maksimal 30 per jam). Coba lagi dalam 23 menit (sekitar pukul 15.00 WIB).';
  assert.equal(demoLoginText(new ApiError('rate_limited', msg, { status: 429 })), msg);
  assert.doesNotMatch(demoLoginText(new ApiError('rate_limited', msg, { status: 429 })), /gangguan/);
});

test('masuk toko contoh: galat lain tetap memakai teks lokal tanpa istilah teknis', () => {
  assert.match(demoLoginText(new ApiError('network', 'x', { status: 0 })), /^Koneksi terputus/);
  for (const e of [new ApiError('server_error', 'stack trace bocor', { status: 500 }), new ApiError('rate_limited', '', { status: 429 }), new TypeError('x'), null]) {
    const t = demoLoginText(e);
    assert.match(t, /Ada gangguan di .+ Datamu tetap aman/);
    assert.doesNotMatch(t, /stack|trace|429|rate_limited/);
  }
});

test('errorText memakai pesan server untuk rate_limited, dengan cadangan bila kosong', () => {
  assert.equal(errorText(new ApiError('rate_limited', 'Coba lagi dalam 5 menit.', { status: 429 })).text, 'Coba lagi dalam 5 menit.');
  assert.equal(errorText(new ApiError('rate_limited', '', { status: 429 })).text, 'Tunggu sebentar, lalu coba lagi.');
});

test('data contoh: toko contoh ditolak karena batas per jam menyebut kapan bisa dicoba lagi', async () => {
  assert.ok(FLAGS['login-dibatasi']);
  fixtureApi.dev.set('login-dibatasi', true);
  try {
    await assert.rejects(fixtureApi.demoLogin(), e => e.code === 'rate_limited' && e.status === 429 && WHEN.test(e.message) && /maksimal \d+ per jam/.test(e.message));
  } finally { fixtureApi.dev.set('login-dibatasi', false); }
});

test('data contoh: batas unggah harian berlaku untuk kasus uji dan video packing, dengan waktu buka lagi', async () => {
  assert.ok(FLAGS['demo-upload-limit']);
  fixtureApi.dev.set('demo-upload-limit', true);
  try {
    for (const call of [() => fixtureApi.createTestCase(), () => fixtureApi.upload({ order_sn: '261210GL8Q1N4S' })]) {
      await assert.rejects(call(), e => e.code === 'demo_upload_limit' && e.status === 429 && WHEN.test(e.message) && /unggahan hari ini/.test(e.message));
    }
  } finally { fixtureApi.dev.set('demo-upload-limit', false); }
});

test('halaman kasus uji menampilkan pesan server dan menonaktifkan tombol', () => {
  assert.match(testCaseView, /esc\(err\.message\)/);
  assert.doesNotMatch(testCaseView, /Batas unggah hari ini sudah tercapai/);
  assert.match(testCaseView, /send\.disabled=true/);
});
