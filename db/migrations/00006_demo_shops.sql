-- +goose Up

-- Pembatasan demo per IP: satu baris per jam per IP; mencegah pembuatan toko berlebihan.
CREATE TABLE demo_rate_limits (
    ip           TEXT NOT NULL,
    window_start TIMESTAMPTZ NOT NULL,     -- dibulatkan ke satu jam
    count        INT NOT NULL DEFAULT 0,
    PRIMARY KEY (ip, window_start)
);

-- State mock persisten per toko marketplace: confirmed dan offered bertahan saat mock restart.
-- Skema terpisah supaya tidak campur dengan tabel aplikasi; mock membaca/menulis langsung.
CREATE SCHEMA IF NOT EXISTS mock;

CREATE TABLE mock.shop_state (
    marketplace_shop_id TEXT PRIMARY KEY,
    confirmed           JSONB NOT NULL DEFAULT '{}'::jsonb,   -- return_sn → {k, at}
    offered             JSONB NOT NULL DEFAULT '{}'::jsonb,   -- return_sn → {k, amt, at}
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS mock.shop_state;
DROP SCHEMA IF EXISTS mock CASCADE;
DROP TABLE IF EXISTS demo_rate_limits;
