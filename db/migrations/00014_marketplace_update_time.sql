-- +goose Up

-- update_time terakhir dari marketplace untuk retur ini. Sinkron melewati get_return_detail
-- untuk retur yang update_time dan statusnya tidak berubah. 0 = belum diketahui (ambil detailnya).
ALTER TABLE cases ADD COLUMN marketplace_update_time bigint NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE cases DROP COLUMN marketplace_update_time;
