import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { filterQueue, queueHash } from '../js/queue-filter.js';

const cases = [
  { id: 'R-03', order_sn: '261209HC4P7R1D', item: { name: 'Lampu meja LED' }, status: 'needs_decision' },
  { id: 'R-02', order_sn: '261210SD4N6P1M', item: { name: 'Sandal rumah, ukuran 40' }, status: 'checking' },
  { id: 'R-08', order_sn: '261204KK3P9L2E', item: { name: 'Kaus kaki katun isi 3' }, status: 'done' }
];

const queue = readFileSync(new URL('../js/views/queue.js', import.meta.url), 'utf8');

test('antrean mencari nama barang, nomor pesanan, dan nomor kasus tanpa huruf besar-kecil', () => {
  assert.equal(filterQueue(cases, 'lampu').length, 1);
  assert.equal(filterQueue(cases, 'p7r1d').length, 1);
  assert.equal(filterQueue(cases, 'r-08').length, 1);
});

test('antrean menggabungkan filter status dan pencarian', () => {
  assert.equal(filterQueue(cases, '', 'checking').map(c => c.id).join(), 'R-02');
  assert.equal(filterQueue(cases, 'sandal', 'checking').map(c => c.id).join(), 'R-02');
  assert.equal(filterQueue(cases, 'sandal', 'done').length, 0);
});

test('antrean menyimpan filter di hash dan punya keadaan kosong yang bisa dihapus', () => {
  assert.equal(queueHash('Lampu meja', 'needs_decision'), '#/antrean?q=Lampu+meja&status=needs_decision');
  assert.equal(queueHash('', 'all'), '#/antrean');
  assert.equal(filterQueue(cases, 'barang-yang-tidak-ada').length, 0);
  assert.match(queue, /placeholder="Barang, pesanan, atau no\. kasus"/);
  assert.match(queue, /class="toolbar"/);
  assert.match(queue, /class="quota"/);
  assert.match(queue, /Menampilkan \$\{filtered\.length\} dari \$\{cases\.length\} kasus\./);
  assert.match(queue, /Tidak ada kasus yang cocok\./);
  assert.match(queue, /Hapus filter/);
  assert.match(queue, /setTimeout\(\(\) => \{/);
  assert.match(queue, /}, 150\)/);
});
