-- +goose Up

-- Paket toko disimpan sebagai default data saja. Perubahan paket belum dibuka lewat UI.
ALTER TABLE shops ADD COLUMN plan_id text NOT NULL DEFAULT 'gratis';

-- Satu baris per toko, bulan kalender Asia/Jakarta, dan kasus yang pernah mulai dianalisis.
-- PK ini mencegah kasus yang sama dihitung dua kali pada bulan yang sama.
CREATE TABLE monthly_check_usage (
    shop_id    text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    month_start date NOT NULL,
    case_id    text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (shop_id, month_start, case_id),
    FOREIGN KEY (shop_id, case_id) REFERENCES cases (shop_id, id) ON DELETE CASCADE
);
CREATE INDEX monthly_check_usage_shop_month_idx ON monthly_check_usage (shop_id, month_start);

-- Kasus tetap terlihat di antrean setelah kuota habis, tetapi tidak masuk antrean analisis.
ALTER TABLE cases ADD COLUMN quota_blocked boolean NOT NULL DEFAULT false;
ALTER TABLE cases ADD COLUMN quota_blocked_month date;

-- Batas unggah kasus uji demo: satu penghitung per toko demo dan satu penghitung global per hari.
CREATE TABLE demo_upload_usage (
    shop_id text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    day     date NOT NULL,
    count   integer NOT NULL DEFAULT 0,
    PRIMARY KEY (shop_id, day)
);
CREATE TABLE demo_upload_global_usage (
    day   date PRIMARY KEY,
    count integer NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE demo_upload_global_usage;
DROP TABLE demo_upload_usage;
ALTER TABLE cases DROP COLUMN quota_blocked_month;
ALTER TABLE cases DROP COLUMN quota_blocked;
DROP TABLE monthly_check_usage;
ALTER TABLE shops DROP COLUMN plan_id;
