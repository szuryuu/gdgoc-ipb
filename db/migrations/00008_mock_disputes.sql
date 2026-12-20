-- +goose Up
-- G2: state banding dan berkas bukti per toko di mock, supaya tetap ada saat mock restart.
ALTER TABLE mock.shop_state
    ADD COLUMN IF NOT EXISTS disputes JSONB NOT NULL DEFAULT '{}'::jsonb,  -- return_sn → {k, reason, at, result, result_at}
    ADD COLUMN IF NOT EXISTS proofs   JSONB NOT NULL DEFAULT '{}'::jsonb;  -- return_sn → {k, files, at}

-- +goose Down
ALTER TABLE mock.shop_state
    DROP COLUMN IF EXISTS disputes,
    DROP COLUMN IF EXISTS proofs;
