// Bahasa seller untuk aksi tulis ke marketplace. Nama method (returns.confirm, dst.), return_sn, nama berkas, dan kode persetujuan
// tidak boleh muncul di teks biasa; semuanya hanya ada di detail teknis linimasa Proses.
import { rp } from './ui.js';

const PROOF_VIDEO = /^(\d+) potongan video/;

// files: ['paket-bukti-2612110187.pdf', '2 potongan video packing'] -> "berkas bukti (PDF) dan 2 potongan video packing"
function proofText(files) {
  const parts = [];
  for (const f of files || []) {
    const v = PROOF_VIDEO.exec(f);
    if (/\.pdf$/i.test(f)) parts.push('berkas bukti (PDF)');
    else if (v) parts.push(`${v[1]} potongan video packing`);
    else parts.push(String(f).replace(/\.\w+$/, ''));
  }
  return [...new Set(parts)].join(' dan ') || 'berkas bukti';
}

// amount = nominal dari persetujuan; kalau server mengosongkannya (mis. terima retur), dipakai nominal cadangan dari kasus.
const BY_METHOD = {
  'returns.confirm': (a, ap) => `Terima retur. Dana ${rp(ap.amount)} dikembalikan ke pembeli.`,
  'returns.offer': (a, ap) => `Tawarkan refund sebagian ${rp(a.amount ?? ap.amount)} ke pembeli.`,
  'returns.dispute': a => (a.reason ? `Ajukan banding: ${String(a.reason).replace(/[.\s]+$/, '')}.` : 'Ajukan banding.'),
  'returns.upload_proof': a => `Lampirkan bukti: ${proofText(a.files)}.`,
  'returns.accept_offer': (a, ap) => `Terima tawaran balik pembeli ${rp(ap.amount)}.`
};

// Satu kalimat per aksi yang akan dikirim (panel persetujuan G1, G2, G3). fallbackAmount: nominal dari kasus bila persetujuan tidak membawanya.
export function planLines(approval, fallbackAmount = null) {
  const ap = { ...approval, amount: approval.amount ?? fallbackAmount };
  return (approval.calls || []).map(c => {
    const f = BY_METHOD[c.endpoint];
    return f ? f(c.args || {}, ap) : 'Kirim aksi ke marketplace.';
  });
}

// Kalimat pendek untuk satu entri Riwayat keputusan (tanpa nama method).
export function auditText(e) {
  const eps = e.endpoints || [];
  if (eps.includes('returns.dispute')) return 'Ajukan banding, lengkap dengan buktinya';
  if (eps.includes('returns.confirm')) return `Terima retur${e.amount != null ? `, dana ${rp(e.amount)} kembali ke pembeli` : ''}`;
  if (eps.includes('returns.offer')) return `Tawarkan refund sebagian${e.amount != null ? ` ${rp(e.amount)}` : ''}`;
  if (eps.includes('returns.accept_offer')) return `Terima tawaran balik pembeli${e.amount != null ? ` ${rp(e.amount)}` : ''}`;
  return e.action || 'Aksi ke marketplace';
}

// Nama pilihan yang diambil seller, untuk tahap Keputusanmu.
export const OPTION_NAME = {
  accept: 'Terima retur', partial: 'Tawarkan refund sebagian', dispute: 'Ajukan banding', accept_offer: 'Terima tawaran balik'
};
export const GATE_NAME = { G1: 'Keputusan respons', G2: 'Kirim paket bukti', G3: 'Tanggapi tawaran balik' };
