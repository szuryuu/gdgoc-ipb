-- +goose Up
ALTER TABLE cases DROP CONSTRAINT cases_buyer_reply_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_buyer_reply_status_check CHECK (
    buyer_reply_status IN ('none', 'waiting', 'answered', 'timeout', 'cancelled')
);

-- +goose Down
UPDATE cases SET buyer_reply_status = 'timeout' WHERE buyer_reply_status = 'cancelled';
ALTER TABLE cases DROP CONSTRAINT cases_buyer_reply_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_buyer_reply_status_check CHECK (
    buyer_reply_status IN ('none', 'waiting', 'answered', 'timeout')
);
