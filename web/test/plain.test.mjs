// Uji bahasa seller: kalimat panel persetujuan dan riwayat tanpa nama method, return_sn, nama berkas, atau kode hash.
import test from 'node:test';
import assert from 'node:assert/strict';
import { planLines, auditText } from '../js/plain.js';

test('bahasa seller: tanpa nama method, return_sn, nama berkas, atau kode hash', () => {
  const ap = { amount: 89000, calls: [{ endpoint: 'returns.dispute', args: { return_sn: '2612110187', reason: 'barang dikirim sesuai pesanan' } },
    { endpoint: 'returns.upload_proof', args: { return_sn: '2612110187', files: ['paket-bukti-2612110187.pdf', '2 potongan video packing'] } }] };
  const lines = planLines(ap);
  assert.deepEqual(lines, ['Ajukan banding: barang dikirim sesuai pesanan.', 'Lampirkan bukti: berkas bukti (PDF) dan 2 potongan video packing.']);
  assert.equal(planLines({ amount: 89000, calls: [{ endpoint: 'returns.confirm', args: { return_sn: 'x' } }] })[0], 'Terima retur. Dana Rp89.000 dikembalikan ke pembeli.');
  assert.equal(planLines({ amount: 19200, calls: [{ endpoint: 'returns.offer', args: { amount: 19200 } }] })[0], 'Tawarkan refund sebagian Rp19.200 ke pembeli.');
  assert.equal(planLines({ amount: 25600, calls: [{ endpoint: 'returns.accept_offer', args: {} }] })[0], 'Terima tawaran balik pembeli Rp25.600.');
  assert.doesNotMatch(lines.join(' '), /returns\.|return_sn|\.pdf|[0-9a-f]{8}/);
  assert.equal(auditText({ endpoints: ['returns.dispute', 'returns.upload_proof'] }), 'Ajukan banding, lengkap dengan buktinya');
});

test('nominal cadangan dari kasus kalau persetujuan tidak membawa amount', () => {
  const confirm = { amount: null, calls: [{ endpoint: 'returns.confirm', args: { return_sn: 'x' } }] };
  assert.equal(planLines(confirm, 149000)[0], 'Terima retur. Dana Rp149.000 dikembalikan ke pembeli.');
  const offer = { amount: 19200, calls: [{ endpoint: 'returns.offer', args: {} }] };
  assert.equal(planLines(offer, 1)[0], 'Tawarkan refund sebagian Rp19.200 ke pembeli.');
});
