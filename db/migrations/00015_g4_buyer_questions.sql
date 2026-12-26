-- +goose Up

-- G4: seller may ask the buyer once before choosing one of the three options.
ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'not_checked', 'checking', 'check_failed', 'needs_decision', 'awaiting_buyer', 'waiting_buyer',
    'appeal_in_progress', 'done'
));

ALTER TABLE cases
    ADD COLUMN buyer_thread jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN buyer_reply_status text NOT NULL DEFAULT 'none',
    ADD COLUMN pending_question text,
    ADD COLUMN buyer_question_sent_at timestamptz;

ALTER TABLE cases ADD CONSTRAINT cases_buyer_reply_status_check CHECK (
    buyer_reply_status IN ('none', 'waiting', 'answered', 'timeout')
);

ALTER TABLE mock.shop_state
    ADD COLUMN buyer_questions jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE agent_runs ADD COLUMN kind text NOT NULL DEFAULT 'check';
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('check', 'reeval_after_reply'));

CREATE TABLE buyer_reply_receipts (
    shop_id text NOT NULL,
    return_sn text NOT NULL,
    dedupe_key text NOT NULL,
    source text NOT NULL CHECK (source IN ('mock', 'webhook', 'manual')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (shop_id, return_sn, dedupe_key),
    FOREIGN KEY (shop_id, return_sn) REFERENCES cases (shop_id, return_sn) ON DELETE CASCADE
);

CREATE INDEX cases_buyer_reply_timeout_idx ON cases (buyer_question_sent_at)
    WHERE status = 'awaiting_buyer' AND buyer_reply_status = 'waiting';

-- +goose Down
DROP INDEX cases_buyer_reply_timeout_idx;
DROP TABLE buyer_reply_receipts;
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs DROP COLUMN kind;
ALTER TABLE mock.shop_state DROP COLUMN buyer_questions;
ALTER TABLE cases DROP CONSTRAINT cases_buyer_reply_status_check;
ALTER TABLE cases DROP COLUMN buyer_reply_status;
ALTER TABLE cases DROP COLUMN buyer_thread;
ALTER TABLE cases DROP CONSTRAINT cases_status_check;
ALTER TABLE cases ADD CONSTRAINT cases_status_check CHECK (status IN (
    'not_checked', 'checking', 'check_failed', 'needs_decision', 'waiting_buyer',
    'appeal_in_progress', 'done'
));
