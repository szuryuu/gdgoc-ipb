-- +goose Up

-- Keep the accepted demo-upload reservation attached to its case so a failure
-- before Gemini can return both counters without touching later uploads.
ALTER TABLE cases ADD COLUMN demo_upload_day date;
ALTER TABLE cases ADD COLUMN demo_upload_reserved boolean NOT NULL DEFAULT false;
ALTER TABLE cases ADD COLUMN demo_upload_gemini_started boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE cases DROP COLUMN demo_upload_gemini_started;
ALTER TABLE cases DROP COLUMN demo_upload_reserved;
ALTER TABLE cases DROP COLUMN demo_upload_day;
