-- +goose Up

-- Identitas Google terverifikasi yang terikat ke satu toko (bukan toko contoh).
-- google_sub adalah subject ID token Google: stabil walau email/ nama berubah.
ALTER TABLE shops ADD COLUMN google_sub TEXT UNIQUE;

-- +goose Down
ALTER TABLE shops DROP COLUMN google_sub;
