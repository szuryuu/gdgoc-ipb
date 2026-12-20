-- +goose Up

-- Slice 3a: agen pemeriksa retur. Orkestrator menyimpan state dan tiap langkah supaya app yang di-restart
-- bisa melanjutkan (atau mengulang lewat cache) dengan aman. Bentuk trace: docs/API.md "trace kasus".

-- Satu baris = satu kali pemeriksaan (antrean analisis). Idempoten per kasus: barisnya dibuat sekali lewat
-- INSERT ON CONFLICT DO NOTHING, lalu diklaim pekerja lewat UPDATE ... FOR UPDATE SKIP LOCKED.
CREATE TABLE agent_runs (
    shop_id     text NOT NULL,
    case_id     text NOT NULL,
    status      text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed', 'delayed')),
    attempt     integer NOT NULL DEFAULT 0,       -- percobaan ke-n (naik setelah tertunda kuota)
    next_at     timestamptz,                      -- jadwal ulang paling awal (setelah 429)
    input_hash  text,                             -- hash isi kasus untuk cache analysis_cache
    model       text,
    error       text,
    started_at  timestamptz,
    finished_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (shop_id, case_id),
    FOREIGN KEY (shop_id, case_id) REFERENCES cases (shop_id, id) ON DELETE CASCADE
);

-- Satu catatan = satu langkah (panggilan tool, analisis model, atau keputusan manusia).
CREATE TABLE case_trace (
    shop_id        text NOT NULL,
    case_id        text NOT NULL,
    round          integer NOT NULL DEFAULT 1,
    stage          integer NOT NULL,               -- 1 ambil data, 2 periksa bukti, 3 hitung pilihan, 4 keputusan, 5 kirim, 6 tunggu
    step           integer NOT NULL,
    attempt        integer NOT NULL DEFAULT 1,
    kind           text NOT NULL CHECK (kind IN ('read', 'analyze', 'write', 'decision', 'wait')),
    status         text NOT NULL CHECK (status IN ('queued', 'running', 'waiting', 'done', 'failed', 'skipped', 'expired', 'cancelled', 'changed')),
    started_at     timestamptz,
    finished_at    timestamptz,
    label          text NOT NULL,                  -- kalimat untuk seller, tanpa nama tool
    tool           text,                           -- nama tool, hanya di detail teknis
    params_ringkas text,
    result_ringkas text,
    payload_hash   text,                           -- hanya untuk write
    gate           text,                           -- G1/G2/G3 untuk decision
    confidence     text,                           -- high/medium/low untuk langkah temuan
    status_text    text,
    catatan        text,
    input_tokens   integer,                        -- token model masuk untuk langkah analyze
    output_tokens  integer,                        -- token model keluar untuk langkah analyze
    PRIMARY KEY (shop_id, case_id, round, stage, step, attempt),
    FOREIGN KEY (shop_id, case_id) REFERENCES cases (shop_id, id) ON DELETE CASCADE
);

-- Cache analisis berdasarkan ISI kasus (bukan toko): dua toko dengan kasus identik memakai hasil yang sama.
-- analysis disimpan kanonis: evidence.*.media berisi nama berkas, diganti URL per kasus saat dimuat.
CREATE TABLE analysis_cache (
    content_hash  text PRIMARY KEY,
    analysis      jsonb NOT NULL,
    model         text NOT NULL,
    rules_version text NOT NULL,
    prompt_version text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Pencatatan pemakaian model untuk `make gemini-usage`: jumlah panggilan dan token per hari.
CREATE TABLE model_calls (
    id            bigserial PRIMARY KEY,
    shop_id       text NOT NULL,
    case_id       text NOT NULL,
    model         text NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('observe', 'observe_video', 'explain')),
    input_tokens  integer NOT NULL DEFAULT 0,
    output_tokens integer NOT NULL DEFAULT 0,
    status        text NOT NULL CHECK (status IN ('ok', 'error')),
    duration_ms   integer,
    at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX model_calls_at_idx ON model_calls (at);

-- +goose Down
DROP TABLE model_calls;
DROP TABLE analysis_cache;
DROP TABLE case_trace;
DROP TABLE agent_runs;
