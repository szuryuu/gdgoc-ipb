-- demo-reset: kembalikan kasus demo ke kondisi awal tanpa menghapus analysis_cache.
-- Mock sudah di-restart di luar skrip ini sehingga state in-memory mock juga bersih.
-- Jalankan via: make demo-reset

-- Hapus semua approval dan item terkait (cascade).
TRUNCATE approvals CASCADE;

-- Kembalikan semua pekerjaan analisis ke antrean (bukan truncate: hanya kasus 'checking' yang diproses).
TRUNCATE agent_runs;

-- Hapus langkah trace analisis (stage 1-4) supaya linimasa bersih; stage 5-6 (write ke marketplace)
-- ikut dihapus karena mock sudah bersih. Biarkan analysis_cache utuh.
TRUNCATE case_trace;

-- Reset kasus yang masih REQUESTED ke checking; kasus ACCEPTED/CLOSED/SELLER_DISPUTE tetap.
UPDATE cases
    SET status = 'checking', suggestion = NULL, analysis = NULL, check_error = NULL
WHERE marketplace_status = 'REQUESTED';

-- Buat run baru langsung setelah reset supaya kasus tidak terjebak checking tanpa antrean.
-- ON CONFLICT DO UPDATE memastikan run yang sudah ada (mis. setelah restart) dikembalikan ke queued.
INSERT INTO agent_runs (shop_id, case_id)
SELECT shop_id, id FROM cases WHERE marketplace_status = 'REQUESTED' AND status = 'checking'
ON CONFLICT (shop_id, case_id) DO UPDATE
    SET status = 'queued', attempt = 0, next_at = NULL, error = NULL, started_at = NULL, finished_at = NULL;
