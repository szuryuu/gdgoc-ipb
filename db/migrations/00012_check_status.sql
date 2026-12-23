-- +goose Up

-- Kasus marketplace yang sengaja belum dipilih untuk diperiksa tidak boleh terlihat checking.
ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'not_checked', 'checking', 'check_failed', 'needs_decision', 'waiting_buyer',
    'appeal_in_progress', 'done'
));

-- State persisten untuk menampilkan langkah dan alasan antrean tanpa mengarang timer di browser.
ALTER TABLE agent_runs ADD COLUMN check_state text NOT NULL DEFAULT '';
ALTER TABLE agent_runs ADD COLUMN check_step text NOT NULL DEFAULT 'received';
ALTER TABLE agent_runs ADD COLUMN recovery_attempts integer NOT NULL DEFAULT 0;

-- Baris lama yang sedang checking tetapi tidak mempunyai pekerjaan aktif adalah kasus yang
-- belum pernah masuk antrean (misalnya ANALYZE_ONLY). Worker startup akan mengubahnya lagi.

-- +goose Down
ALTER TABLE agent_runs DROP COLUMN recovery_attempts;
ALTER TABLE agent_runs DROP COLUMN check_step;
ALTER TABLE agent_runs DROP COLUMN check_state;
ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'checking', 'check_failed', 'needs_decision', 'waiting_buyer', 'appeal_in_progress', 'done'
));
