// Data contoh yang bentuknya sama persis dengan docs/API.md.
// Semua toko, pembeli, pesanan, dan retur di sini rekaan.
import { mediaUrl as m } from './media.js';
import { makeTrace } from './fixtures-trace.js';
import { rp } from './ui.js';

export const STANDARD_STEPS = [
  ['Ambil detail retur', 'returns.get_return_detail', 300],
  ['Ambil detail pesanan', 'orders.get_order_detail', 200],
  ['Cari video packing', 'evidence.find_packing_media', 100],
  ['Ambil potongan video', 'evidence.extract_frames', 900],
  ['Bandingkan bukti', 'vision.compare_evidence', 2100],
  ['Cek kebijakan retur', 'policy.check', 100],
  ['Hitung tiga pilihan', 'options.calculate', 500]
];

const doneSteps = () => STANDARD_STEPS.map(([label, tool, ms]) => ({ label, tool, status: 'done', ms }));
// Bentuk sama dengan API (slice 3b/4): tiap frame punya sumber video dan URL media.
const frames = (refs, source = 'seller') => ['0:02', '0:06', '0:09', '0:14', '0:17', '0:21', '0:25', '0:29']
  .map((t, i) => ({ t, source, referenced: refs.includes(i), media: m(source === 'buyer' ? 'lampcrack' : 'boxcap') }));

export function makeFixtures(now = Date.now()) {
  const at = min => new Date(now + min * 60000).toISOString();

  const cases = [
    {
      id: 'R-03', return_sn: '2612110172', order_sn: '261208LM2X9Q4C',
      title: 'Pembeli bilang kap lampunya retak', reason: 'Barang rusak',
      item: { name: 'Lampu meja LED', price: 149000 }, thumb: m('lampcrack'),
      status: 'needs_decision', deadline_at: at(95), outcome: null, revision: 2,
      buyer: { masked: 'r***i' },
      suggestion: { option: 'accept', label: 'Terima retur', reason: 'Video unboxing pembeli lengkap dan lampunya memang retak' },
      comparison: { label: 'Cocok: rusak di jalan', tone: 'match' },
      evidence: {
        buyer: { label: 'Video unboxing pembeli', meta: '0:11 / 0:40', media: m('lampcrack'), caption: 'Kata pembeli: kap lampunya retak', sub: 'Paket masih tersegel saat mulai direkam', referenced: true },
        seller: { label: 'Video packing kamu', meta: '0:09 / 0:24', media: m('lampok'), caption: 'Detik 0:09: lampu utuh dibungkus bubble wrap', sub: 'Tidak ada retak sebelum dikirim', referenced: true },
        frames: frames([2]),
        note: 'Waktu packing lampunya masih utuh, waktu dibuka pembeli sudah retak. Kemungkinan besar rusak di ekspedisi.'
      },
      verdict: {
        title: 'Terima retur', confidence: 'high',
        text: 'Video unboxing pembeli lengkap dan lampunya memang retak, padahal waktu packing masih utuh. Banding kecil peluangnya. Kasus ini dicatat supaya packing barang pecah belah bisa diperbaiki.',
        facts: [{ value: 'Kuat', label: 'bukti pembeli' }, { value: rp(149000), label: 'rugi' }, { value: 'Hari ini', label: 'selesai' }]
      },
      options: [
        { key: 'accept', title: 'Terima retur', loss: 149000, evidence: 'Tanpa bukti, hari ini', note: 'Kasus langsung selesai hari ini.', recommended: true },
        { key: 'partial', title: 'Tawarkan refund 30%', loss: 44700, evidence: 'Lemah, 1–2 hari kerja', note: 'Bukti pembeli kuat, jadi kemungkinan besar tawaran ditolak.', recommended: false, default_amount: 44700 },
        { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: 'Lemah, 5–7 hari kerja', note: `${rp(149000)} kalau banding ditolak, dan kemungkinan besar ditolak.`, recommended: false }
      ],
      findings: [
        { side: 'buyer', text: 'Di video unboxing, kap lampu sudah retak sejak paket dibuka', source: 'video pembeli 0:11', clarity: 'high' },
        { side: 'seller', text: 'Di video packing detik 0:09 lampunya utuh dan dibungkus bubble wrap', source: 'video packing 0:09', clarity: 'high' },
        { side: 'neutral', text: 'Retur diajukan 2 jam setelah barang diterima', source: 'data retur', clarity: 'high' }
      ],
      steps: doneSteps(), history: [{ at: at(-180), text: 'Pembeli mengajukan retur.', tool: null }], offer: null
    },
    {
      id: 'R-01', return_sn: '2612110187', order_sn: '261209HC4P7R1D',
      title: 'Pembeli bilang tutup botolnya tidak ada', reason: 'Barang tidak lengkap',
      item: { name: 'Botol minum 1 L + tutup', price: 89000 }, thumb: m('bottle'),
      status: 'needs_decision', deadline_at: at(320), outcome: null, revision: 3,
      buyer: { masked: 'n***a' },
      suggestion: { option: 'dispute', label: 'Ajukan banding', reason: 'Di video packing detik 0:14 tutupnya jelas ikut masuk kardus' },
      comparison: { label: 'Tidak cocok', tone: 'mismatch' },
      evidence: {
        buyer: { label: 'Foto dari pembeli', meta: 'foto 1 dari 1', media: m('bottle'), caption: 'Kata pembeli: tutupnya tidak ada', sub: 'Foto hanya menampilkan botol', referenced: false },
        seller: { label: 'Video packing kamu', meta: '0:14 / 0:31', media: m('boxcap'), caption: 'Detik 0:14: tutup dimasukkan ke kardus', sub: 'Botol dan tutup masuk paket yang sama', referenced: true },
        frames: frames([3, 5]),
        note: 'Detik yang ditandai biru dipakai sebagai bukti. Di detik 0:21 kardus ditutup dengan tutup botol masih di dalam.'
      },
      verdict: {
        title: 'Ajukan banding', confidence: 'high',
        text: 'Di video packing detik 0:14 tutupnya jelas ikut masuk kardus. Foto pembeli tidak menunjukkan isi paket waktu dibuka, jadi peluang banding kamu bagus.',
        facts: [{ value: 'Kuat', label: 'bukti kamu' }, { value: 'Rp0', label: 'rugi kalau menang' }, { value: '5–7 hari kerja', label: 'lama proses' }]
      },
      options: [
        { key: 'accept', title: 'Terima retur', loss: 89000, evidence: 'Tanpa bukti, hari ini', note: 'Kasus langsung selesai, tapi kamu tanggung seluruh nilai barang.', recommended: false },
        { key: 'partial', title: 'Tawarkan refund 30%', loss: 26700, evidence: 'Sedang, 1–2 hari kerja', note: 'Kalau pembeli menolak, kamu masih bisa ajukan banding.', recommended: false, default_amount: 26700 },
        { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: 'Kuat, 5–7 hari kerja', note: `${rp(89000)} kalau banding ditolak. Dananya ditahan sampai ada keputusan.`, recommended: true }
      ],
      findings: [
        { side: 'seller', text: 'Di video packing detik 0:14 tutupnya ikut dikemas', source: 'video packing 0:14', clarity: 'high', at: '0:14', video: 'seller' },
        { side: 'buyer', text: 'Foto pembeli cuma memperlihatkan botol, tanpa video unboxing', source: 'foto pembeli', clarity: 'medium' },
        { side: 'neutral', text: 'Retur diajukan sehari setelah barang diterima', source: 'data retur', clarity: 'high' }
      ],
      steps: doneSteps(), history: [{ at: at(-300), text: 'Pembeli mengajukan retur.', tool: null }], offer: null
    },
    {
      id: 'R-04', return_sn: '2612110204', order_sn: '261209SB7T3K8W',
      title: 'Pembeli bilang warnanya beda dari foto', reason: 'Warna tidak sesuai',
      item: { name: 'Sarung bantal katun, sage', price: 64000 }, thumb: m('pillowwarm'),
      status: 'needs_decision', deadline_at: at(545), outcome: null, revision: 1,
      buyer: { masked: 's***a' },
      suggestion: { option: 'partial', label: 'Tawarkan refund 30%', reason: 'Kemungkinan cuma beda karena lampu' },
      comparison: { label: 'Beda karena lampu', tone: 'unclear' },
      evidence: {
        buyer: { label: 'Foto dari pembeli', meta: 'foto 1 dari 2', media: m('pillowwarm'), caption: 'Kata pembeli: warnanya cokelat, bukan hijau sage', sub: 'Difoto di bawah lampu kuning', referenced: false },
        seller: { label: 'Foto katalog kamu', meta: 'cahaya siang', media: m('pillowsage'), caption: 'Warna sage di foto katalog', sub: 'Kain dan motif sama dengan foto pembeli', referenced: false },
        frames: [],
        note: 'Barangnya sama. Warnanya kelihatan beda karena foto pembeli diambil di bawah lampu kuning.'
      },
      verdict: {
        title: 'Tawarkan refund sebagian', confidence: 'medium',
        text: 'Kemungkinan cuma beda karena lampu. Tapi bukti kamu juga belum cukup kuat untuk banding, jadi refund sebagian paling cepat selesai.',
        facts: [{ value: 'Kurang jelas', label: 'bukti kedua pihak' }, { value: rp(19200), label: 'rugi' }, { value: '1–2 hari', label: 'lama proses' }]
      },
      options: [
        { key: 'accept', title: 'Terima retur', loss: 64000, evidence: 'Tanpa bukti, hari ini', note: 'Barang dikirim balik ke kamu, dana penuh kembali ke pembeli.', recommended: false },
        { key: 'partial', title: 'Tawarkan refund 30%', loss: 19200, evidence: 'Sedang, 1–2 hari kerja', note: 'Pembeli tetap pegang barangnya dan dapat sebagian dana.', recommended: true, default_amount: 19200 },
        { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: 'Lemah, 5–7 hari kerja', note: `${rp(64000)} kalau banding ditolak. Soal warna susah dibuktikan.`, recommended: false }
      ],
      findings: [
        { side: 'neutral', text: 'Kain, motif, dan jahitannya sama dengan foto katalog', source: 'foto pembeli dan katalog', clarity: 'high' },
        { side: 'seller', text: 'Foto pembeli diambil di bawah lampu kuning', source: 'foto pembeli', clarity: 'medium' },
        { side: 'buyer', text: 'Deskripsi produk tidak menyebut warna bisa beda di cahaya tertentu', source: 'deskripsi produk', clarity: 'medium' }
      ],
      steps: doneSteps(), history: [{ at: at(-240), text: 'Pembeli mengajukan retur.', tool: null }], offer: null
    },
    {
      id: 'R-06', return_sn: '2612110219', order_sn: '261210MK5R2V7J',
      title: 'Pembeli bilang mangkuknya retak', reason: 'Barang rusak',
      item: { name: 'Mangkuk keramik 18 cm', price: 72000 }, thumb: m('bowlcrack'),
      status: 'needs_decision', deadline_at: at(700), outcome: null, revision: 1,
      buyer: { masked: 'a***i' },
      ask: { reason: 'Bukti yang ada belum cukup untuk memastikan klaim pembeli.', draft_question: 'Halo kak, boleh kirim foto atau video yang menunjukkan kondisi mangkuk saat dibuka? Ini membantu kami memproses retur lebih cepat. Makasih.', max_chars: 500 },
      buyer_thread: [], buyer_reply_status: 'none',
      suggestion: { option: 'partial', label: 'Tawarkan refund 30%', reason: 'Buktinya belum cukup untuk memastikan penyebab retaknya' },
      comparison: { label: 'Belum jelas', tone: 'unclear' },
      evidence: {
        buyer: { label: 'Foto dari pembeli', meta: 'foto 2 dari 2', media: m('bowlcrack'), caption: 'Kata pembeli: ada retak di pinggir mangkuk', sub: 'Tidak ada video unboxing', referenced: true },
        seller: { label: 'Video packing kamu', meta: '0:18 / 0:20', media: m('boxok'), caption: 'Detik 0:18: kardus ditutup rapat', sub: 'Mangkuk sudah terbungkus, pinggirnya tidak terlihat', referenced: false },
        frames: frames([]),
        note: 'Di video packing pinggir mangkuk tertutup bungkus, jadi retak sebelum dikirim tidak bisa dipastikan ada atau tidak.'
      },
      verdict: {
        title: 'Belum jelas, tawarkan refund sebagian', confidence: 'low',
        text: 'Retaknya halus dan tidak terlihat di video packing, tapi pembeli juga tidak merekam unboxing. Bisa cacat produksi, bisa benturan. Lihat sendiri potongan videonya sebelum memutuskan.',
        facts: [{ value: 'Lemah', label: 'bukti kedua pihak' }, { value: rp(21600), label: 'rugi' }, { value: '1–2 hari', label: 'lama proses' }]
      },
      options: [
        { key: 'accept', title: 'Terima retur', loss: 72000, evidence: 'Tanpa bukti, hari ini', note: 'Kasus langsung selesai, dana penuh kembali ke pembeli.', recommended: false },
        { key: 'partial', title: 'Tawarkan refund 30%', loss: 21600, evidence: 'Lemah, 1–2 hari kerja', note: 'Paling aman kalau penyebab retaknya tidak bisa dipastikan.', recommended: true, default_amount: 21600 },
        { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: 'Lemah, 5–7 hari kerja', note: `${rp(72000)} kalau banding ditolak. Video packing tidak memperlihatkan pinggir mangkuk.`, recommended: false }
      ],
      findings: [
        { side: 'buyer', text: 'Foto pembeli memperlihatkan retak halus di pinggir mangkuk', source: 'foto pembeli 2', clarity: 'medium' },
        { side: 'seller', text: 'Kardus di foto pembeli tidak penyok', source: 'foto pembeli 1', clarity: 'medium' },
        { side: 'neutral', text: 'Pinggir mangkuk tertutup bungkus di video packing', source: 'video packing 0:12', clarity: 'low' }
      ],
      steps: doneSteps(), history: [{ at: at(-120), text: 'Pembeli mengajukan retur.', tool: null }], offer: null
    },
    {
      id: 'R-07', return_sn: '2612110226', order_sn: '261210GL8Q1N4S',
      title: 'Pembeli bilang gelasnya cuma 5', reason: 'Barang tidak lengkap',
      item: { name: 'Set gelas kaca isi 6', price: 96000 }, thumb: m('glasses5'),
      status: 'needs_decision', deadline_at: at(1500), outcome: null, revision: 1,
      buyer: { masked: 'd***o' },
      suggestion: { option: 'partial', label: 'Refund harga 1 gelas', reason: 'Tidak ada video packing untuk pesanan ini' },
      comparison: { label: 'Tidak bisa dibandingkan', tone: 'none' },
      evidence: {
        buyer: { label: 'Foto dari pembeli', meta: 'foto 1 dari 1', media: m('glasses5'), caption: 'Kata pembeli: isinya 5, bukan 6', sub: 'Tidak ada video unboxing', referenced: false },
        seller: null,
        frames: [],
        note: 'Tanpa video packing, isi paket waktu dikirim tidak bisa dibuktikan.'
      },
      verdict: {
        title: 'Refund harga 1 gelas', confidence: 'medium',
        text: 'Tidak ada video packing untuk pesanan ini, jadi kamu tidak punya bukti isi paket. Banding kecil peluangnya. Refund seharga satu gelas paling murah.',
        facts: [{ value: 'Tidak ada', label: 'bukti kamu' }, { value: rp(16000), label: 'rugi' }, { value: '1–2 hari', label: 'lama proses' }]
      },
      options: [
        { key: 'accept', title: 'Terima retur', loss: 96000, evidence: 'Tanpa bukti, hari ini', note: 'Seluruh set dikirim balik, dana penuh kembali ke pembeli.', recommended: false },
        { key: 'partial', title: 'Refund harga 1 gelas', loss: 16000, evidence: 'Tanpa bukti, 1–2 hari kerja', note: 'Pembeli tetap pegang 5 gelas dan dapat ganti satu gelas.', recommended: true, default_amount: 16000 },
        { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: 'Tanpa bukti, 5–7 hari kerja', note: `${rp(96000)} kalau banding ditolak, dan tanpa video packing kemungkinan besar ditolak.`, recommended: false }
      ],
      findings: [
        { side: 'buyer', text: 'Foto pembeli memperlihatkan 5 gelas di dalam kardus', source: 'foto pembeli', clarity: 'medium' },
        { side: 'neutral', text: 'Tidak ada video packing yang tersambung ke nomor pesanan ini', source: 'data packing', clarity: 'high' }
      ],
      steps: doneSteps(), history: [{ at: at(-60), text: 'Pembeli mengajukan retur.', tool: null }], offer: null
    },
    {
      id: 'R-02', return_sn: '2612110195', order_sn: '261210SD4N6P1M',
      title: 'Pembeli bilang ukurannya kekecilan', reason: 'Salah ukuran',
      item: { name: 'Sandal rumah, ukuran 40', price: 55000 }, thumb: m('sandal'),
      status: 'checking', deadline_at: at(1680), outcome: null, revision: 1,
      buyer: { masked: 'm***t' },
      suggestion: null,
      comparison: { label: 'Sedang dicek', tone: 'pending' },
      evidence: {
        buyer: { label: 'Foto dari pembeli', meta: 'foto 1 dari 1', media: m('sandal'), caption: 'Kata pembeli: ukurannya kekecilan', sub: 'Belum dicocokkan', referenced: false },
        seller: { label: 'Video packing kamu', meta: '0:27', media: null, caption: 'Sedang diputar ulang', sub: 'Video 0:27', referenced: false },
        frames: [], note: ''
      },
      verdict: null, options: [], findings: [],
      steps: STANDARD_STEPS.map(([label, tool]) => ({ label, tool, status: 'queued', ms: null })),
      history: [{ at: at(-20), text: 'Pembeli mengajukan retur.', tool: null }], offer: null,
      _after: {
        suggestion: { option: 'accept', label: 'Terima retur', reason: 'Label di video packing menunjukkan ukuran 40, sama dengan pesanan' },
        comparison: { label: 'Cocok: ukuran sesuai pesanan', tone: 'mismatch' },
        evidence: {
          buyer: { label: 'Foto dari pembeli', meta: 'foto 1 dari 1', media: m('sandal'), caption: 'Kata pembeli: ukurannya kekecilan', sub: 'Tidak ada foto label ukuran', referenced: false },
          seller: { label: 'Video packing kamu', meta: '0:06 / 0:27', media: m('sandalpack'), caption: 'Detik 0:06: label ukuran 40 terlihat', sub: 'Sama dengan ukuran di pesanan', referenced: true },
          frames: frames([1]),
          note: 'Pembeli memesan ukuran 40 dan yang dikirim ukuran 40. Kemungkinan pembeli salah memilih ukuran.'
        },
        verdict: {
          title: 'Terima retur', confidence: 'high',
          text: 'Yang dikirim sesuai pesanan, jadi ini bukan salah kirim. Barangnya kembali utuh dan bisa dijual lagi, jadi menerima retur paling cepat dan tidak merugikan.',
          facts: [{ value: 'Kuat', label: 'bukti kamu' }, { value: 'Rp0', label: 'rugi kalau barang kembali utuh' }, { value: '3–5 hari', label: 'barang kembali' }]
        },
        options: [
          { key: 'accept', title: 'Terima retur', loss: 0, evidence: 'Kuat, 3–5 hari', note: 'Dana kembali ke pembeli setelah barangnya kamu terima.', recommended: true },
          { key: 'partial', title: 'Tawarkan refund 30%', loss: 16500, evidence: 'Kuat, 1–2 hari kerja', note: 'Pembeli tetap pegang sandal yang tidak muat.', recommended: false, default_amount: 16500 },
          { key: 'dispute', title: 'Ajukan banding', loss: 0, evidence: 'Kuat, 5–7 hari kerja', note: 'Bisa menang, tapi prosesnya lama untuk barang yang bisa dijual lagi.', recommended: false }
        ],
        findings: [
          { side: 'seller', text: 'Label ukuran 40 terlihat di video packing detik 0:06', source: 'video packing 0:06', clarity: 'high' },
          { side: 'neutral', text: 'Ukuran di pesanan juga 40', source: 'detail pesanan', clarity: 'high' }
        ]
      }
    },
    {
      id: 'R-05', return_sn: '2612090133', order_sn: '261205RB2C8H5T',
      title: 'Pembeli bilang paketnya tidak sampai', reason: 'Barang tidak diterima',
      item: { name: 'Rak bumbu 2 susun', price: 112000 }, thumb: m('door'),
      status: 'appeal_in_progress', deadline_at: null, outcome: null, revision: 4,
      buyer: { masked: 'h***o' },
      suggestion: { option: 'dispute', label: 'Ajukan banding', reason: 'Ada foto serah terima dari kurir' },
      comparison: { label: 'Tidak cocok', tone: 'mismatch' },
      evidence: {
        buyer: { label: 'Klaim pembeli', meta: '', media: null, caption: 'Kata pembeli: paket tidak sampai', sub: 'Pembeli tidak melampirkan foto', referenced: false },
        seller: { label: 'Bukti serah terima kurir', meta: '7 Des, 14.20', media: m('door'), caption: 'Paket diletakkan di depan pintu', sub: 'Foto dari aplikasi kurir', referenced: true },
        frames: [], note: ''
      },
      verdict: {
        title: 'Ajukan banding', confidence: 'high',
        text: 'Kurir mencatat paket terkirim lengkap dengan foto serah terima di alamat pembeli.',
        facts: [{ value: 'Kuat', label: 'bukti kamu' }]
      },
      appeal: { submitted_at: at(-4380), files: 3, expected_at: at(5700) },
      options: [], findings: [
        { side: 'seller', text: 'Foto serah terima memperlihatkan paket di depan pintu alamat pembeli', source: 'aplikasi kurir', clarity: 'high' }
      ],
      steps: doneSteps().concat([
        { label: 'Dikirim setelah kamu setuju', tool: 'returns.dispute', status: 'done', ms: 400 },
        { label: 'Dikirim setelah kamu setuju', tool: 'returns.upload_proof', status: 'done', ms: 400 }
      ]),
      history: [
        { at: at(-4380), text: 'Kamu mengajukan banding.', tool: 'returns.dispute' },
        { at: at(-4380), text: 'Bukti diunggah.', tool: 'returns.upload_proof' },
        { at: at(-7300), text: 'Kurir mencatat paket terkirim dengan foto serah terima.', tool: null }
      ],
      offer: null
    },
    {
      id: 'R-08', return_sn: '2612080121', order_sn: '261204KK3P9L2E',
      title: 'Pembeli bilang kaus kakinya sobek', reason: 'Barang rusak',
      item: { name: 'Kaus kaki katun isi 3', price: 45000 }, thumb: m('socks'),
      status: 'done', deadline_at: null,
      outcome: { type: 'accepted', amount: 45000, at: at(-2900) }, revision: 3,
      buyer: { masked: 'p***a' },
      suggestion: { option: 'accept', label: 'Terima retur', reason: 'Sobekan terlihat jelas di video unboxing' },
      comparison: { label: 'Cocok: cacat produksi', tone: 'match' },
      evidence: {
        buyer: { label: 'Video unboxing pembeli', meta: '0:08 / 0:19', media: m('socks'), caption: 'Kata pembeli: jahitan ujungnya sobek', sub: 'Sobek di jahitan, bukan bekas pakai', referenced: true },
        seller: null, frames: [], note: ''
      },
      verdict: {
        title: 'Terima retur', confidence: 'high',
        text: 'Sobekannya di jahitan pabrik dan terlihat sejak paket dibuka.',
        facts: [{ value: 'Kuat', label: 'bukti pembeli' }, { value: rp(45000), label: 'rugi' }]
      },
      options: [], findings: [
        { side: 'buyer', text: 'Jahitan ujung sobek terlihat sejak paket dibuka', source: 'video pembeli 0:08', clarity: 'high' }
      ],
      steps: doneSteps().concat([{ label: 'Dikirim setelah kamu setuju', tool: 'returns.confirm', status: 'done', ms: 400 }]),
      history: [
        { at: at(-2900), text: 'Kamu menerima retur. Dana penuh dikembalikan ke pembeli.', tool: 'returns.confirm' },
        { at: at(-3100), text: 'Pembeli mengajukan retur.', tool: null }
      ],
      offer: null
    }
  ];
  for (const c of cases) {
    c.ask ??= null;
    c.buyer_thread ??= [];
    c.buyer_reply_status ??= 'none';
  }

  const audit = [
    { id: 'aud_04', at: at(-2900), case_id: 'R-08', item: 'Kaus kaki katun isi 3', action: 'Terima retur', endpoints: ['returns.confirm'], amount: 45000, approved_by: 'Dewi Wulandari', result: 'sent', payload_hash: '49d26fe4787f74c86dbe6419b24bff62c5402dbcedb3b64f62403b7131615233' },
    { id: 'aud_03', at: at(-2960), case_id: 'R-08', item: 'Kaus kaki katun isi 3', action: 'Terima retur', endpoints: ['returns.confirm'], amount: 45000, approved_by: 'Dewi Wulandari', result: 'expired', payload_hash: 'd0f3f0da4a935351f83d809a0518c64e502a9d97855f157e5134603058925170' },
    { id: 'aud_02', at: at(-4380), case_id: 'R-05', item: 'Rak bumbu 2 susun', action: 'Ajukan banding', endpoints: ['returns.dispute', 'returns.upload_proof'], amount: null, approved_by: 'Dewi Wulandari', result: 'sent', payload_hash: '012dd8bcfcef7ad3759b0724e3fe6b8e1046bf54c7510714be2b34f4e42cd73c' },
    { id: 'aud_01', at: at(-4395), case_id: 'R-05', item: 'Rak bumbu 2 susun', action: 'Ajukan banding', endpoints: ['returns.dispute', 'returns.upload_proof'], amount: null, approved_by: 'Dewi Wulandari', result: 'failed', payload_hash: 'c9102c5b0935a9cae441bd7241a538540645e11da30af2b945b31664a8940f55' }
  ];

  const session = {
    user: { name: 'Dewi Wulandari', email: 'dewi@rumahrapi.test', initials: 'DW' },
    shop: { id: 'shop_demo_1', name: 'Rumah Rapi', initials: 'RR', marketplace: 'shopee', connected: true, demo: false },
    telegram: { connected: true }
  };

  return { cases, audit, session, trace: makeTrace(cases, audit, now) };
}
