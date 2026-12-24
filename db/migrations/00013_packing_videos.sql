-- +goose Up

CREATE TABLE packing_videos (
    shop_id      text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    order_sn     text NOT NULL,
    filename     text NOT NULL DEFAULT 'packing.mp4' CHECK (filename = 'packing.mp4'),
    size_bytes   bigint NOT NULL CHECK (size_bytes > 0),
    duration_s   integer NOT NULL CHECK (duration_s > 0),
    storage_path text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (shop_id, order_sn)
);

-- +goose Down
DROP TABLE packing_videos;
