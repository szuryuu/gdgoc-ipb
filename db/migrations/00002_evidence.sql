-- +goose Up

-- Daftar bukti pembeli dari marketplace (get_return_detail), bentuk [{"name": "...", "type": "image"|"video"}].
-- Nama dipakai GET /api/cases/{id}/media/{nama}; URL tidak disimpan — aplikasi mengambil berkas dari marketplace sendiri.
ALTER TABLE cases ADD COLUMN evidence jsonb NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE cases DROP COLUMN evidence;
