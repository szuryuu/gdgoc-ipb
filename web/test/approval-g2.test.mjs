// Uji gerbang G2 tanpa DOM: daftar frame yang dikutip dan aturan tombol aktif.
import test from 'node:test';
import assert from 'node:assert/strict';
import { citedFrames, disputeReady } from '../js/approval.js';

test('citedFrames: hanya temuan video dengan frame yang dikutip', () => {
  const c = {
    findings: [
      { at: '0:14', video: 'seller', text: 'Tutup ikut dikemas', source: 'Video packing detik 0:14' },
      { at: '0:03', video: 'buyer', text: 'Botol terlihat baik', source: 'Video unboxing detik 0:03' },
      { text: 'Foto tanpa frame', source: 'foto.svg' },                    // tanpa at/video: bukan frame
      { at: '0:09', video: 'seller', text: 'Tidak ada frame', source: 'x' } // frame tidak ada di strip
    ],
    evidence: {
      frames: [
        { t: '0:14', source: 'seller', media: '/api/cases/R-01/frames/f1.jpg' },
        { t: '0:03', source: 'buyer', media: '/api/cases/R-01/frames/f2.jpg' }
      ]
    }
  };
  const got = citedFrames(c);
  assert.equal(got.length, 2);
  assert.deepEqual(got.map(f => [f.at, f.video]), [['0:14', 'seller'], ['0:03', 'buyer']]);
  assert.equal(got[0].media, '/api/cases/R-01/frames/f1.jpg');
  assert.equal(got[1].media, '/api/cases/R-01/frames/f2.jpg');
});

test('tombol Siapkan banding nonaktif sebelum semua checkbox dicentang', () => {
  assert.equal(disputeReady(0, 3), false, 'belum ada yang dicentang');
  assert.equal(disputeReady(2, 3), false, 'masih ada satu yang belum');
  assert.equal(disputeReady(3, 3), true, 'semua dicentang');
  assert.equal(disputeReady(0, 0), false, 'tanpa temuan tidak ada banding');
});

test('dua temuan di detik yang sama menjadi satu kartu supaya banding bisa disiapkan', () => {
  const at = '00:37', video = 'buyer';
  const got = citedFrames({
    findings: [{ at, video, text: 'Ponsel berwarna pink.', source: 'a' }, { at, video, text: 'Segel sudah terbuka.', source: 'b' }, { at, video, text: 'Ponsel berwarna pink.', source: 'c' }],
    evidence: { frames: [{ t: at, source: video, media: 'f.jpg' }] }
  });
  assert.equal(got.length, 1);
  assert.equal(got[0].text, 'Ponsel berwarna pink. Segel sudah terbuka.');
  assert.equal(disputeReady(new Set(got.map(f => `${f.at}|${f.video}`)).size, got.length), true);
});
