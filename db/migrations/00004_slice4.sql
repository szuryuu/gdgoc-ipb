-- +goose Up

-- Slice 4: G1 end-to-end (confirm + offer via marketplace tiruan).
--
-- 'sending' adalah status sementara selama panggilan marketplace berlangsung; melindungi dari
-- dua klik approve bersamaan (hanya satu UPDATE berhasil karena status berubah dari pending/failed).
-- Status 'sent', 'failed', 'expired', 'cancelled' sudah ada dari slice awal.

ALTER TABLE approvals
    DROP CONSTRAINT approvals_status_check,
    ADD CONSTRAINT approvals_status_check CHECK (
        status IN ('pending', 'sending', 'sent', 'failed', 'expired', 'cancelled')
    );

-- Index untuk lookup approval per toko + kasus (dipakai saat membatalkan approval lama).
CREATE INDEX IF NOT EXISTS approvals_shop_case_idx ON approvals (shop_id, case_id);

-- +goose Down
ALTER TABLE approvals
    DROP CONSTRAINT approvals_status_check,
    ADD CONSTRAINT approvals_status_check CHECK (
        status IN ('pending', 'sent', 'failed', 'expired', 'cancelled')
    );
DROP INDEX IF EXISTS approvals_shop_case_idx;
