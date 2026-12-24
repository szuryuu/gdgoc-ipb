// Trace sintetis untuk 8 kasus contoh (bentuk: docs/API.md, "DRAF: trace kasus"). Cocok dengan status tiap kasus di fixtures.js.
// Nama tool di sini hanya tampil di detail teknis linimasa Proses.
import { fmtDate } from './ui.js';

const rp = n => 'Rp' + Math.round(n).toLocaleString('id-ID');

// Teks khas tiap kasus: yang dibuka di video/foto, temuan, dan hasil hitungan.
const TD = {
  'R-01': { video: 'detik 0:12–0:16', frames: '5 potongan gambar diambil.', foto: '1 foto, tanpa video unboxing.', open: 'Foto memperlihatkan botol tanpa tutup.',
    temuan: 'Tidak cocok: tutup terlihat masuk kardus di detik 0:14.', yakin: 'high', hitung: 'Terima Rp89.000. Refund 30% Rp26.700. Banding Rp0 kalau menang.', saran: 'Ajukan banding', code: 'MISSING_ITEM', pdf: true },
  'R-03': { video: 'detik 0:07–0:11', frames: '5 potongan gambar diambil.', foto: '1 video unboxing, 0:11.', open: 'Video unboxing 0:11 memperlihatkan kap lampu retak.',
    temuan: 'Cocok: lampu utuh waktu dipacking, retak waktu dibuka.', yakin: 'high', hitung: 'Terima Rp149.000. Refund 30% Rp44.700. Banding Rp0 kalau menang, tapi kecil peluangnya.', saran: 'Terima retur', code: 'ITEM_DAMAGED' },
  'R-04': { video: 'foto katalog', frames: 'Foto katalog dibuka.', foto: '2 foto, tanpa video unboxing.', open: '2 foto memperlihatkan sarung bantal di bawah lampu kuning.',
    temuan: 'Barang sama, warna beda karena lampu.', yakin: 'medium', hitung: 'Terima Rp64.000. Refund 30% Rp19.200. Banding Rp0 kalau menang.', saran: 'Tawarkan refund sebagian', code: 'DIFFERENT_COLOR' },
  'R-02': { video: 'detik 0:04–0:08', frames: '5 potongan gambar diambil.', foto: '1 foto, tanpa video unboxing.', open: 'Foto memperlihatkan sandal rumah.',
    temuan: 'Cocok: label ukuran 40 terlihat di video packing.', yakin: 'high', hitung: 'Terima Rp0 kalau barang kembali utuh. Refund 30% Rp16.500.', saran: 'Terima retur', code: 'WRONG_SIZE' },
  'R-05': { video: 'foto serah terima kurir', frames: 'Foto serah terima dibuka.', foto: 'Pembeli tidak melampirkan foto.', open: 'Pembeli tidak melampirkan foto.',
    temuan: 'Tidak cocok: kurir mencatat paket diletakkan di depan pintu.', yakin: 'high', hitung: 'Terima Rp112.000. Refund 30% Rp33.600. Banding Rp0 kalau menang.', saran: 'Ajukan banding', code: 'NONRECEIPT', pdf: true },
  'R-06': { video: 'detik 0:12–0:18', frames: '4 potongan gambar diambil.', foto: '2 foto, tanpa video unboxing.', open: '2 foto memperlihatkan retak halus di pinggir mangkuk.',
    temuan: 'Belum jelas: pinggir mangkuk tertutup bungkus di video packing.', yakin: 'low', hitung: 'Terima Rp72.000. Refund 30% Rp21.600. Banding Rp0 kalau menang, tapi bukti lemah.', saran: 'Tawarkan refund sebagian', code: 'ITEM_DAMAGED' },
  'R-07': { video: null, frames: '', foto: '1 foto, tanpa video unboxing.', open: 'Foto memperlihatkan 5 gelas di dalam kardus.',
    temuan: 'Tidak bisa dibandingkan: tidak ada video packing.', yakin: 'medium', hitung: 'Terima Rp96.000. Refund 1 gelas Rp16.000. Banding Rp0 kalau menang, tanpa bukti packing.', saran: 'Refund harga 1 gelas', code: 'MISSING_ITEM' },
  'R-08': { video: 'video unboxing pembeli', frames: 'Video pembeli dibuka.', foto: '1 video unboxing, 0:19.', open: 'Video unboxing 0:08 memperlihatkan jahitan ujung sobek.',
    temuan: 'Cocok: sobek di jahitan pabrik, terlihat sejak paket dibuka.', yakin: 'high', hitung: 'Terima Rp45.000. Refund 30% Rp13.500. Banding kecil peluangnya.', saran: 'Terima retur', code: 'ITEM_DAMAGED' }
};

// Langkah analisis (tahap 1 sampai 3), dimulai `start` ms dari sekarang. mode: ok | running | fail
export function analysisSteps(c, now, start, mode = 'ok') {
  const d = TD[c.id];
  const at = sec => new Date(now + start + sec * 1000).toISOString();
  const born = (c.history && c.history.length ? c.history[c.history.length - 1].at : at(0));
  const S = (stage, step, kind, label, sec, tool, params, result, extra = {}) => ({
    round: 1, stage, step, attempt: 1, kind, status: 'done', started_at: at(sec), finished_at: at(sec + 1), label, tool,
    params_ringkas: params, result_ringkas: result, payload_hash: null, ...extra
  });
  const out = [
    S(1, 1, 'read', 'Ambil detail retur', 0, 'returns.get_return_detail', `return_sn ${c.return_sn}`, `Alasan: ${c.reason}. Diajukan ${fmtDate(born)}.`),
    S(1, 2, 'read', 'Ambil data pesanan', 1, 'orders.get_order_detail', `order_sn ${c.order_sn}`, `${c.item.name}, ${rp(c.item.price)}.`),
    S(1, 3, 'read', 'Ambil daftar bukti pembeli', 2, 'returns.get_return_detail', `return_sn ${c.return_sn}, bagian bukti`, d.foto),
    S(2, 1, 'read', 'Buka foto pembeli', 4, 'evidence.open_media', `order_sn ${c.order_sn}, sumber pembeli`, d.open)
  ];
  const noVideo = d.video === null;
  const videoStep = (status, result) => S(2, 2, 'read', noVideo ? 'Cari video packing' : `Buka video packing, ${d.video}`, 6,
    noVideo ? 'evidence.find_packing_media' : 'evidence.extract_frames', noVideo ? `order_sn ${c.order_sn}` : `order_sn ${c.order_sn}, ${d.video}`, result,
    { status, finished_at: status === 'running' ? null : at(7), ...(noVideo ? { catatan: 'tidak ada video packing' } : {}) });
  if (mode === 'running') return [...out, videoStep('running', null)];
  if (mode === 'fail') return [...out, videoStep('failed', 'Video tidak bisa dibaca. Berkasnya mungkin rusak atau terpotong.')];
  const yakin = { high: 'Keyakinan tinggi.', medium: 'Keyakinan sedang.', low: 'Keyakinan rendah.' }[d.yakin];
  out.push(videoStep(noVideo ? 'skipped' : 'done', noVideo ? 'Tidak ada video packing untuk pesanan ini.' : d.frames));
  out.push(S(2, 3, 'analyze', 'Catat temuan dan tingkat keyakinan', 9, 'vision.compare_evidence', noVideo ? 'bukti pembeli saja' : 'bukti pembeli, potongan video packing',
    `${d.temuan} ${yakin}`, { confidence: d.yakin }));
  out.push(S(3, 1, 'analyze', 'Cocokkan aturan retur', 11, 'policy.check', `alasan ${d.code}, nilai ${rp(c.item.price)}`, 'Masih dalam batas waktu jawab.'));
  out.push(S(3, 2, 'analyze', 'Hitung rugi tiap pilihan', 12, 'options.calculate', `nilai ${rp(c.item.price)}, refund 30%`, d.hitung));
  out.push(S(3, 3, 'analyze', 'Tentukan saran', 13, 'options.recommend', 'tiga pilihan beserta rugi', `Saran: ${d.saran}.`));
  return out;
}

// Langkah yang masih harus dijalankan untuk kasus yang sedang dicek (dipakai fixtureApi.watchCase). Tiap item: perubahan satu langkah.
export function remainingPlan(c) {
  const d = TD[c.id];
  const steps = analysisSteps(c, Date.now(), 0, 'ok');
  return steps.filter(s => (s.stage === 2 && s.step >= 2) || s.stage === 3).map(s => ({ ...s, started_at: null, finished_at: null }));
}

export function decisionStep(round, label, extra = {}) {
  return { round, stage: 4, step: 1, attempt: 1, kind: 'decision', status: 'waiting', started_at: null, finished_at: null, label, tool: null,
    params_ringkas: null, result_ringkas: null, payload_hash: null, ...extra };
}

export const WRITE = {
  confirm: [['returns.confirm', c => `return_sn ${c.return_sn}`, 'Terima retur', c => `Retur diterima. Dana ${rp(c.item.price)} kembali ke pembeli.`]],
  offer: [['returns.offer', (c, a) => `return_sn ${c.return_sn}, amount ${a}`, 'Kirim tawaran refund', (c, a) => `Tawaran ${rp(a)} terkirim ke pembeli.`]],
  dispute: [['returns.dispute', c => `return_sn ${c.return_sn}, reason barang dikirim sesuai pesanan`, 'Ajukan banding', () => 'Banding diajukan.'],
    ['returns.upload_proof', c => `return_sn ${c.return_sn}, files paket-bukti-${c.return_sn}.pdf, 2 potongan video packing`, 'Kirim berkas bukti', () => '3 berkas bukti terkirim.']],
  accept_offer: [['returns.accept_offer', c => `return_sn ${c.return_sn}`, 'Terima tawaran balik', (c, a) => `Tawaran balik ${rp(a)} diterima.`]]
};

export function writeSteps(c, round, aksi, amount, hash, at, status = 'done') {
  return WRITE[aksi].map(([tool, params, label, result], i) => ({
    round, stage: 5, step: i + 1, attempt: 1, kind: 'write', status: status === 'done' || i === 0 ? status : 'queued', started_at: at, finished_at: at, tool,
    label: aksi === 'offer' || aksi === 'accept_offer' ? `${label} ${rp(amount)}` : label, params_ringkas: params(c, amount),
    result_ringkas: status === 'done' ? result(c, amount) : (i === 0 ? 'Marketplace tidak menjawab dalam 10 detik. Tidak ada yang berubah di marketplace.' : null),
    payload_hash: hash, ...(status !== 'done' && i > 0 ? { status_text: 'Belum dimulai' } : {})
  }));
}

// Trace awal tiap kasus, dari data kasus dan Riwayat keputusan contoh.
export function makeTrace(cases, audit, now) {
  const at = ms => new Date(now + ms).toISOString();
  const byCase = {};
  const min = m => m * 60000;
  const hashOf = (id, ep) => ((audit.find(a => a.case_id === id && a.endpoints.includes(ep) && a.result === 'sent')) || {}).payload_hash || null;
  for (const c of cases) {
    const born = c.history && c.history.length ? Date.parse(c.history[c.history.length - 1].at) - now : -min(60);
    const start = born + min(1);
    let steps;
    if (c.id === 'R-02') {
      steps = analysisSteps(c, now, -min(1), 'running');
    } else {
      steps = analysisSteps(c, now, start, 'ok');
      const decideAt = start + 14000;
      if (c.status === 'needs_decision' && c.verdict?.confidence !== 'low') {
        steps.push(decisionStep(1, 'Menunggu persetujuanmu', { started_at: at(decideAt) }));
      } else if (c.id === 'R-05') {
        const when = Date.parse(c.appeal.submitted_at) - now;
        steps.push({ ...decisionStep(1, 'Kamu menyetujui: Ajukan banding', { started_at: at(when - 60000), finished_at: at(when) }), status: 'done', gate: 'G2', params_ringkas: 'gerbang G2, pilihan dispute', result_ringkas: 'Disetujui oleh Dewi Wulandari.' });
        steps.push(...writeSteps(c, 1, 'dispute', null, hashOf(c.id, 'returns.dispute'), at(when)));
        steps.push({ round: 1, stage: 6, step: 1, attempt: 1, kind: 'wait', status: 'running', started_at: at(when), finished_at: null, label: 'Menunggu keputusan banding', tool: null,
          params_ringkas: null, result_ringkas: `Perkiraan keputusan keluar ${fmtDate(c.appeal.expected_at, false)} (5–7 hari kerja).`, payload_hash: null });
      } else if (c.id === 'R-08') {
        const when = Date.parse(c.outcome.at) - now;
        steps.push({ ...decisionStep(1, 'Kamu menyetujui: Terima retur', { started_at: at(when - 60000), finished_at: at(when) }), status: 'done', gate: 'G1', params_ringkas: 'gerbang G1, pilihan accept', result_ringkas: 'Disetujui oleh Dewi Wulandari.' });
        steps.push(...writeSteps(c, 1, 'confirm', c.item.price, hashOf(c.id, 'returns.confirm'), at(when)));
        steps.push({ round: 1, stage: 6, step: 1, attempt: 1, kind: 'wait', status: 'done', started_at: at(when), finished_at: at(when + 2000), label: 'Retur selesai di marketplace', tool: null,
          params_ringkas: null, result_ringkas: `Dana ${rp(c.item.price)} dikembalikan penuh ke pembeli.`, payload_hash: null });
      }
    }
    byCase[c.id] = steps;
  }
  return byCase;
}

export const GATE_OF = { accept: 'G1', partial: 'G1', dispute: 'G2', accept_offer: 'G3' };
