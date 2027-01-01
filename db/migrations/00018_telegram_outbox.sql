-- +goose Up
CREATE TABLE telegram_outbox (
    id          bigserial PRIMARY KEY,
    shop_id     text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    case_id     text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('new_return', 'deadline')),
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'cancelled')),
    attempts    smallint NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
    next_at     timestamptz NOT NULL DEFAULT now(),
    claimed_at  timestamptz,
    sent_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (shop_id, case_id) REFERENCES cases (shop_id, id) ON DELETE CASCADE,
    UNIQUE (shop_id, case_id, kind)
);
CREATE INDEX telegram_outbox_pending_idx ON telegram_outbox (next_at, id) WHERE status IN ('pending', 'sending');

-- +goose Down
DROP TABLE telegram_outbox;
