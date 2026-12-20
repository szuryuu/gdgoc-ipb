-- +goose Up
-- Video observation has its own model call so usage reporting remains auditable per model.
ALTER TABLE model_calls DROP CONSTRAINT model_calls_kind_check;
ALTER TABLE model_calls ADD CONSTRAINT model_calls_kind_check CHECK (kind IN ('observe', 'observe_video', 'explain'));

-- +goose Down
ALTER TABLE model_calls DROP CONSTRAINT model_calls_kind_check;
ALTER TABLE model_calls ADD CONSTRAINT model_calls_kind_check CHECK (kind IN ('observe', 'explain'));
