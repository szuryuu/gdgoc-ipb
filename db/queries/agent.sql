-- --- agent_runs: antrean analisis, satu baris per kasus ---

-- name: EnqueueRun :execrows
INSERT INTO agent_runs (shop_id, case_id)
SELECT c.shop_id, c.id FROM cases c
WHERE c.shop_id = $1 AND c.status = 'checking' AND NOT c.quota_blocked
ON CONFLICT (shop_id, case_id) DO UPDATE SET
    status = 'queued', next_at = NULL, error = NULL
WHERE agent_runs.status = 'delayed' AND agent_runs.next_at <= now();

-- name: EnqueueRunForCase :execrows
INSERT INTO agent_runs (shop_id, case_id)
SELECT c.shop_id, c.id FROM cases c
WHERE c.shop_id = $1 AND c.id = $2 AND c.status = 'checking' AND NOT c.quota_blocked
ON CONFLICT (shop_id, case_id) DO UPDATE SET
    status = 'queued', next_at = NULL, error = NULL
WHERE agent_runs.status = 'delayed' AND agent_runs.next_at <= now();

-- name: ResetRunForCase :exec
INSERT INTO agent_runs (shop_id, case_id, kind, status, attempt, next_at, input_hash, error, started_at, finished_at, check_state, check_step, recovery_attempts)
VALUES ($1, $2, 'check', 'queued', 0, NULL, NULL, NULL, NULL, NULL, 'queued', 'recheck', 0)
ON CONFLICT (shop_id, case_id) DO UPDATE SET
    kind = 'check', status = 'queued', attempt = 0, next_at = NULL, input_hash = NULL, error = NULL, started_at = NULL, finished_at = NULL,
    check_state = 'queued', check_step = 'recheck', recovery_attempts = 0;

-- ClaimRun: klaim SATU kasus dari antrean. Memakai ctid, bukan IN (SELECT ... LIMIT 1):
-- planner PostgreSQL boleh meratakan subkueri IN dan mengabaikan LIMIT-nya, yang membuat satu
-- pernyataan mengklaim SEMUA baris sekaligus (dua kasus mulai bersama, satu menggantung running).
-- name: ClaimRun :one
UPDATE agent_runs SET status = 'running', started_at = now(), check_state = 'running'
WHERE ctid = (
    SELECT ctid FROM agent_runs
    WHERE status = 'queued' AND (next_at IS NULL OR next_at <= now())
    ORDER BY created_at LIMIT 1
    FOR UPDATE SKIP LOCKED)
RETURNING shop_id, case_id, kind, attempt;

-- name: GetRun :one
SELECT * FROM agent_runs WHERE shop_id = $1 AND case_id = $2;

-- name: FinishRun :exec
UPDATE agent_runs SET status = $3, check_state = CASE WHEN $3 = 'done' THEN 'done' ELSE check_state END,
    check_step = CASE WHEN $3 = 'done' THEN 'done' ELSE check_step END,
    input_hash = $4, model = $5, error = $6, finished_at = now()
WHERE shop_id = $1 AND case_id = $2;

-- name: DelayRun :exec
UPDATE agent_runs SET status = 'queued', attempt = attempt + 1, next_at = $3, error = $4
WHERE shop_id = $1 AND case_id = $2;

-- name: DelayRunAtAttempt :exec
UPDATE agent_runs SET status = 'delayed', attempt = $3, next_at = $4, error = $5
WHERE shop_id = $1 AND case_id = $2;

-- name: BlockRunForQuota :exec
UPDATE agent_runs SET status = 'delayed',
    next_at = ((date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '1 month') AT TIME ZONE 'Asia/Jakarta'),
    error = $3
WHERE shop_id = $1 AND case_id = $2;

-- name: FailRun :exec
UPDATE agent_runs SET status = 'failed', check_state = 'failed', check_step = 'failed', error = $3, finished_at = now()
WHERE shop_id = $1 AND case_id = $2;

-- name: CountModelCallsToday :one
SELECT COUNT(*)::bigint AS calls, COALESCE(SUM(input_tokens), 0)::bigint AS input_tokens,
       COALESCE(SUM(output_tokens), 0)::bigint AS output_tokens
FROM model_calls WHERE at >= date_trunc('day', now());

-- name: InsertModelCall :exec
INSERT INTO model_calls (shop_id, case_id, model, kind, input_tokens, output_tokens, status, duration_ms)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- --- monthly check quota ---

-- Lock toko, lalu cek dan masukkan kasus secara atomik. Kasus yang sudah punya baris
-- pada bulan ini boleh berjalan lagi tanpa menambah pemakaian.
-- name: ClaimMonthlyCheck :one
WITH shop_lock AS (
    SELECT id FROM shops WHERE id = sqlc.arg(shop_id) FOR UPDATE
), existing AS (
    SELECT 1 FROM monthly_check_usage u
    JOIN shop_lock s ON s.id = u.shop_id
    WHERE u.shop_id = sqlc.arg(shop_id)
      AND u.case_id = sqlc.arg(case_id)
      AND u.month_start = date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date
), inserted AS (
    INSERT INTO monthly_check_usage (shop_id, month_start, case_id)
    SELECT sqlc.arg(shop_id), date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date, sqlc.arg(case_id)
    WHERE (SELECT COUNT(*) FROM monthly_check_usage m
           WHERE m.shop_id = sqlc.arg(shop_id)
             AND m.month_start = date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date) < sqlc.arg(max_checks)::bigint
      AND EXISTS (SELECT 1 FROM shop_lock)
    ON CONFLICT DO NOTHING
    RETURNING 1
)
SELECT EXISTS (SELECT 1 FROM existing) OR EXISTS (SELECT 1 FROM inserted) AS allowed;

-- name: SetCaseQuotaBlocked :exec
UPDATE cases SET quota_blocked = true,
    quota_blocked_month = date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date
WHERE shop_id = $1 AND id = $2;

-- name: ReleaseQuotaBlockedCases :execrows
UPDATE cases SET quota_blocked = false, quota_blocked_month = NULL
WHERE shop_id = $1
  AND status = 'checking'
  AND quota_blocked
  AND quota_blocked_month < date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date;

-- name: SetCaseCheckError :exec
UPDATE cases SET check_error = $3
WHERE shop_id = $1 AND id = $2;

-- name: SetRunCheckState :exec
UPDATE agent_runs SET check_state = $3, check_step = $4, next_at = $5, error = $6
WHERE shop_id = $1 AND case_id = $2;

-- name: ReleaseMonthlyCheck :execrows
DELETE FROM monthly_check_usage
WHERE shop_id = $1
  AND case_id = $2
  AND month_start = date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date;

-- name: FailInterruptedRuns :many
UPDATE agent_runs SET status = 'failed', check_state = 'failed', check_step = 'failed',
    error = 'Pengecekan terputus karena server dimulai ulang.', finished_at = now()
WHERE status = 'running' AND kind = 'check'
RETURNING shop_id, case_id;

-- name: ResumeInterruptedReevaluations :execrows
UPDATE agent_runs SET status = 'queued', next_at = NULL, error = NULL, started_at = NULL,
    check_state = 'reevaluating', check_step = 'reply'
WHERE status = 'running' AND kind = 'reeval_after_reply';

-- name: MarkOrphanedCheckingCases :many
UPDATE cases c SET status = 'not_checked', suggestion = NULL, analysis = NULL, check_error = NULL, revision = revision + 1
WHERE c.status = 'checking'
  AND NOT EXISTS (
      SELECT 1 FROM agent_runs r
      WHERE r.shop_id = c.shop_id AND r.case_id = c.id
  )
RETURNING c.shop_id, c.id;

-- --- case_trace: satu catatan per langkah ---

-- name: UpsertTrace :exec
INSERT INTO case_trace (shop_id, case_id, round, stage, step, attempt, kind, status, started_at, finished_at,
                        label, tool, params_ringkas, result_ringkas, payload_hash, gate, confidence, status_text,
                        catatan, input_tokens, output_tokens)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
ON CONFLICT (shop_id, case_id, round, stage, step, attempt) DO UPDATE SET
    kind = EXCLUDED.kind, status = EXCLUDED.status, started_at = EXCLUDED.started_at, finished_at = EXCLUDED.finished_at,
    label = EXCLUDED.label, tool = EXCLUDED.tool, params_ringkas = EXCLUDED.params_ringkas,
    result_ringkas = EXCLUDED.result_ringkas, payload_hash = EXCLUDED.payload_hash, gate = EXCLUDED.gate,
    confidence = EXCLUDED.confidence, status_text = EXCLUDED.status_text, catatan = EXCLUDED.catatan,
    input_tokens = EXCLUDED.input_tokens, output_tokens = EXCLUDED.output_tokens;

-- name: ListTrace :many
SELECT * FROM case_trace WHERE shop_id = $1 AND case_id = $2
ORDER BY round, stage, step, attempt;

-- name: DeleteTrace :exec
DELETE FROM case_trace WHERE shop_id = $1 AND case_id = $2;

-- name: DeleteTraceAnalysis :exec
DELETE FROM case_trace WHERE shop_id = $1 AND case_id = $2 AND round = 1 AND stage <= 3;

-- name: DeleteCaseSteps :exec
DELETE FROM case_steps WHERE shop_id = $1 AND case_id = $2;

-- name: NextTraceStep :one
SELECT COALESCE(MAX(step), 0) + 1::integer AS step
FROM case_trace WHERE shop_id = $1 AND case_id = $2 AND round = $3 AND stage = $4;

-- --- analysis_cache ---

-- name: PutAnalysisCache :exec
INSERT INTO analysis_cache (content_hash, analysis, model, rules_version, prompt_version)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (content_hash) DO NOTHING;

-- name: GetAnalysisCache :one
SELECT * FROM analysis_cache WHERE content_hash = $1;

-- name: GetAnalysisVersions :one
SELECT ac.rules_version, ac.prompt_version
FROM agent_runs r
JOIN analysis_cache ac ON ac.content_hash = r.input_hash
WHERE r.shop_id = $1 AND r.case_id = $2;

-- --- menulis hasil pemeriksaan ke kasus ---

-- name: SetCaseAnalysis :exec
UPDATE cases SET
    status = $3, suggestion = $4, analysis = $5, check_error = $6, revision = revision + 1
WHERE shop_id = $1 AND id = $2;

-- name: ResetCaseToChecking :exec
UPDATE cases SET status = 'checking', suggestion = NULL, analysis = NULL, check_error = NULL
WHERE shop_id = $1 AND id = $2;

-- name: StartCaseCheck :exec
UPDATE cases SET status = 'checking', suggestion = NULL, analysis = NULL, check_error = NULL
WHERE shop_id = $1 AND id = $2 AND status = 'not_checked';

-- name: SetCaseNotChecked :execrows
UPDATE cases c SET status = 'not_checked', suggestion = NULL, analysis = NULL, check_error = NULL, revision = revision + 1
WHERE c.shop_id = $1 AND c.id = $2 AND c.status = 'checking'
  AND NOT EXISTS (
      SELECT 1 FROM agent_runs r
      WHERE r.shop_id = c.shop_id AND r.case_id = c.id
        AND r.status IN ('queued', 'running', 'delayed')
  );

-- name: InsertCaseStep :exec
INSERT INTO case_steps (shop_id, case_id, idx, label, tool, status, ms)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListCheckingCases :many
SELECT shop_id, id, return_sn, quota_blocked FROM cases
WHERE shop_id = $1 AND status IN ('checking', 'not_checked') ORDER BY seq;

-- name: HasTrace :one
SELECT EXISTS(SELECT 1 FROM case_trace WHERE shop_id = $1 AND case_id = $2) AS has_trace;

-- name: DeleteUnscheduledTrace :exec
DELETE FROM case_trace WHERE shop_id = $1 AND case_id = $2 AND label = 'Belum dijadwalkan';

-- name: ListCasesByRunStatus :many
SELECT r.shop_id, r.case_id FROM agent_runs r WHERE r.status = $1 ORDER BY r.created_at;

-- name: ListShopIDs :many
SELECT id FROM shops ORDER BY id;

-- name: RequeueStuckReevaluations :execrows
UPDATE agent_runs SET status = 'queued', next_at = NULL, error = NULL, started_at = NULL,
    check_state = 'reevaluating', check_step = 'reply', recovery_attempts = recovery_attempts + 1
WHERE status = 'running' AND kind = 'reeval_after_reply' AND started_at < $1;

-- name: RecoverStuckRuns :many
-- Pekerjaan running yang melewati watchdog langsung gagal. Seller memilih Cek ulang.
UPDATE agent_runs SET
    recovery_attempts = recovery_attempts + 1,
    status = 'failed', check_state = 'failed', check_step = 'failed',
    next_at = NULL, error = 'watchdog', finished_at = now()
WHERE status = 'running' AND kind = 'check' AND started_at < $1
RETURNING shop_id, case_id, status, recovery_attempts;
