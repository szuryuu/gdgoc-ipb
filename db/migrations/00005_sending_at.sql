-- +goose Up

-- Slice 4 follow-up: kolom sending_at menyimpan waktu ketika approve dimulai.
-- Dipakai untuk memulihkan approval yang tertinggal di status 'sending' kalau app crash
-- di tengah panggilan marketplace (recovery: sending_at < now() - '2 minutes').

ALTER TABLE approvals ADD COLUMN sending_at timestamptz;

-- +goose Down
ALTER TABLE approvals DROP COLUMN sending_at;
