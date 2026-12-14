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
