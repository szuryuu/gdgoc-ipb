-- demo-reset: hapus semua toko demo dan isi state mock.
-- Dijalankan oleh: make demo-reset (setelah mock di-restart)
-- Biarkan analysis_cache utuh (hemat kuota Gemini).

-- Hapus semua toko demo (data terkait dihapus CASCADE: cases, approvals, sessions, dsb.).
DELETE FROM shops WHERE demo = true;

-- Hapus state mock yang sudah tidak ada tokonya.
DELETE FROM mock.shop_state;

-- Bersihkan batas laju demo (memudahkan pengujian ulang setelah reset).
TRUNCATE demo_rate_limits;

-- Catatan: analysis_cache sengaja TIDAK dihapus.
-- make demo-warm akan membuat toko demo baru dan menganalisisnya (dari cache bila ada).
