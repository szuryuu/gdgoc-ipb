import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const queue = readFileSync(new URL('../js/views/queue.js', import.meta.url), 'utf8');
const header = readFileSync(new URL('../js/header.js', import.meta.url), 'utf8');
const store = readFileSync(new URL('../js/store.js', import.meta.url), 'utf8');

test('antrean menampilkan kasus belum dicek dan pemeriksaan gagal', () => {
  assert.match(queue, /c\.status === 'not_checked'/);
  assert.match(queue, /c\.status === 'check_failed'/);
  assert.match(queue, /\['Pemeriksaan gagal', c => c\.status === 'check_failed'\]/);
  assert.match(queue, /\['Belum dicek', c => c\.status === 'not_checked'\]/);
});

test('antrean memisahkan kasus yang tertahan kuota', () => {
  assert.match(queue, /c\.status === 'checking' && c\.quota_blocked/);
  assert.match(queue, /\['Menunggu kuota', c => c\.status === 'checking' && c\.quota_blocked\]/);
  assert.match(queue, /c\.status === 'checking' && c\.quota_blocked\s+\? 'Menunggu kuota'/);
});

test('badge antrean menghitung kasus yang perlu perhatian', () => {
  assert.match(store, /export function needsAttention\(cases\)/);
  assert.match(store, /'needs_decision', 'not_checked', 'check_failed'/);
  assert.match(header, /needsAttention\(cases\)\.length/);
  assert.match(header, /c\.status === 'checking' && !c\.quota_blocked/);
  assert.match(header, /c\.status === 'checking' && c\.quota_blocked/);
});
