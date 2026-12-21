-- +goose Up

-- DRAF: skema awal Clockwork. Diturunkan dari PRD §12 dan bentuk data di docs/API.md.
-- Belum diperiksa pemilik backend. Selama belum ada data sungguhan, nama kolom, tipe, dan batasan boleh diubah
-- langsung di berkas ini (tidak perlu migrasi tambahan). Hal yang paling perlu dicek:
--   * tidak ada tabel users: identitas pengguna disalin ke sessions (nama, email, inisial);
--   * cases.analysis/history/offer/appeal memakai jsonb mengikuti bentuk CaseDetail di API.md, belum dinormalkan
--     (PRD §12 memecahnya jadi temuan, pilihan, bukti_pembeli, media_packing);
--   * nomor tampilan kasus (R-01, R-02, ...) diberikan aplikasi per toko, urut kedatangan (shops.case_seq);
--   * approvals menyimpan token (hash) dan daftar endpoint yang sudah dipakai: satu persetujuan bisa mengesahkan
--     beberapa panggilan (G2 = dispute + upload_proof), tiap endpoint hanya sekali.

CREATE TABLE shops (
    id                  text PRIMARY KEY,                       -- 'shop_demo_1'
    name                text NOT NULL,
    initials            text NOT NULL,
    marketplace         text NOT NULL DEFAULT 'shopee',
    marketplace_shop_id text,                                   -- shop_id di marketplace; null sebelum terhubung
    connected           boolean NOT NULL DEFAULT false,
    demo                boolean NOT NULL DEFAULT false,
    case_seq            integer NOT NULL DEFAULT 0,             -- pencacah nomor tampilan kasus
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash    text PRIMARY KEY,                             -- HMAC-SHA256(SESSION_SECRET, token) hex; token asli hanya di cookie
    shop_id       text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    user_name     text NOT NULL,
    user_email    text NOT NULL,
    user_initials text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE cases (
    shop_id            text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    id                 text NOT NULL,                           -- 'R-01'
    seq                integer NOT NULL,
    return_sn          text NOT NULL,
    order_sn           text NOT NULL,
    title              text NOT NULL,
    reason             text NOT NULL,                           -- label, mis. 'Barang tidak lengkap'
    reason_code        text NOT NULL DEFAULT '',                -- kode dari marketplace
    item_name          text NOT NULL,
    item_price         bigint NOT NULL,                         -- rupiah
    thumb_url          text,                                    -- URL di marketplace, disajikan lewat server
    status             text NOT NULL CHECK (status IN ('checking', 'check_failed', 'needs_decision', 'waiting_buyer', 'appeal_in_progress', 'done')),
    marketplace_status text NOT NULL,                           -- status mentah dari marketplace
    deadline_at        timestamptz,
    suggestion         jsonb,                                   -- {option, label, reason} atau null
    outcome            jsonb,                                   -- {type, amount, at} atau null
    revision           integer NOT NULL DEFAULT 1,
    buyer_masked       text NOT NULL DEFAULT '',
    analysis           jsonb,                                   -- comparison, evidence, verdict, options, findings; null selama checking
    history            jsonb NOT NULL DEFAULT '[]',
    offer              jsonb,
    appeal             jsonb,
    check_error        text,
    created_at         timestamptz NOT NULL,                    -- retur diajukan di marketplace
    synced_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (shop_id, id),
    UNIQUE (shop_id, return_sn),
    UNIQUE (shop_id, seq)
);

CREATE TABLE case_steps (
    shop_id text NOT NULL,
    case_id text NOT NULL,
    idx     integer NOT NULL,
    label   text NOT NULL,
    tool    text NOT NULL,
    status  text NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    ms      integer,
    PRIMARY KEY (shop_id, case_id, idx),
    FOREIGN KEY (shop_id, case_id) REFERENCES cases (shop_id, id) ON DELETE CASCADE
);

CREATE TABLE approvals (
    id                 text PRIMARY KEY,                        -- 'apr_8f2c'
    shop_id            text NOT NULL,
    case_id            text NOT NULL,
    option             text NOT NULL CHECK (option IN ('accept', 'partial', 'dispute', 'accept_offer')),
    gate               text NOT NULL CHECK (gate IN ('G1', 'G2', 'G3')),
    title              text NOT NULL,
    effect             text NOT NULL,
    irreversible       boolean NOT NULL,
    amount             bigint,
    calls              jsonb NOT NULL,                          -- [{"endpoint": "returns.dispute", "args": {...}}]
    case_revision      integer NOT NULL,
    payload_hash       text NOT NULL,                           -- sha256 hex penuh dari option, return_sn, amount, calls
    status             text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'expired', 'cancelled')),
    expires_at         timestamptz NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    decided_by         text,
    decided_at         timestamptz,
    token_hash         text UNIQUE,                             -- sha256 hex dari token sekali pakai; null sebelum disetujui
    token_expires_at   timestamptz,
    consumed_endpoints text[] NOT NULL DEFAULT '{}',            -- endpoint di calls yang sudah dijalankan
    FOREIGN KEY (shop_id, case_id) REFERENCES cases (shop_id, id) ON DELETE CASCADE
);

CREATE TABLE audit_entries (
    id           text PRIMARY KEY,                              -- 'aud_31'
    shop_id      text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    at           timestamptz NOT NULL DEFAULT now(),
    case_id      text NOT NULL,
    item         text NOT NULL,
    action       text NOT NULL,
    endpoints    text[] NOT NULL DEFAULT '{}',
    amount       bigint,
    approved_by  text NOT NULL,
    result       text NOT NULL CHECK (result IN ('sent', 'failed', 'expired', 'cancelled')),
    payload_hash text NOT NULL,
    approval_id  text REFERENCES approvals (id) ON DELETE SET NULL
);
CREATE INDEX audit_entries_shop_at_idx ON audit_entries (shop_id, at DESC);

CREATE TABLE uploads (
    id           text PRIMARY KEY,
    shop_id      text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    order_sn     text NOT NULL,
    filename     text NOT NULL,
    content_type text NOT NULL,
    size_bytes   bigint NOT NULL,
    duration_s   integer,
    storage_path text NOT NULL,                                 -- relatif terhadap MEDIA_DIR
    matched      boolean NOT NULL DEFAULT false,                -- order_sn sudah dikenal di data toko
    case_id      text,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX uploads_shop_order_idx ON uploads (shop_id, order_sn);

CREATE TABLE telegram_links (
    code         text PRIMARY KEY,                              -- 'K7Q2M9'
    shop_id      text NOT NULL REFERENCES shops (id) ON DELETE CASCADE,
    chat_id      bigint,                                        -- terisi saat bot menerima /start
    expires_at   timestamptz NOT NULL,
    connected_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX telegram_links_shop_idx ON telegram_links (shop_id);

-- +goose Down
DROP TABLE telegram_links;
DROP TABLE uploads;
DROP TABLE audit_entries;
DROP TABLE approvals;
DROP TABLE case_steps;
DROP TABLE cases;
DROP TABLE sessions;
DROP TABLE shops;
