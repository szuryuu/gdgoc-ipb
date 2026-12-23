-- +goose Up
-- Retur demo dan daftar bukti harus tetap tersedia setelah proses mock direstart.
ALTER TABLE mock.shop_state
    ADD COLUMN IF NOT EXISTS demo_returns JSONB NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE mock.shop_state
    DROP COLUMN IF EXISTS demo_returns;
