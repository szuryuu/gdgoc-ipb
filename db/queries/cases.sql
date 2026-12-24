-- name: GetShop :one
SELECT * FROM shops WHERE id = $1;

-- name: LockShopForSync :one
SELECT case_seq FROM shops WHERE id = $1 FOR UPDATE;

-- name: NextCaseSeq :one
UPDATE shops SET case_seq = case_seq + 1 WHERE id = $1 RETURNING case_seq;

-- Status dari marketplace REQUESTED tidak menimpa status/outcome hasil pemeriksaan aplikasi.
-- name: UpdateCaseFromSync :execrows
UPDATE cases SET
    order_sn           = sqlc.arg(order_sn),
    title              = sqlc.arg(title),
    reason             = sqlc.arg(reason),
    reason_code        = sqlc.arg(reason_code),
    item_name          = sqlc.arg(item_name),
    item_price         = sqlc.arg(item_price),
    thumb_url          = sqlc.narg(thumb_url),
    buyer_masked       = sqlc.arg(buyer_masked),
    deadline_at        = sqlc.narg(deadline_at),
    marketplace_status = sqlc.arg(marketplace_status),
    status             = CASE WHEN sqlc.arg(marketplace_status) = 'REQUESTED' THEN status ELSE sqlc.arg(status) END,
    outcome            = CASE WHEN sqlc.arg(marketplace_status) = 'REQUESTED' THEN outcome ELSE sqlc.narg(outcome)::jsonb END,
    evidence           = sqlc.arg(evidence),
    marketplace_update_time = sqlc.arg(marketplace_update_time),
    synced_at          = sqlc.arg(synced_at)
WHERE shop_id = sqlc.arg(shop_id) AND return_sn = sqlc.arg(return_sn);

-- Status marketplace terakhir yang tersinkron per retur; sinkron melewati detail retur yang tidak berubah.
-- name: ListCaseSyncState :many
SELECT return_sn, marketplace_status, marketplace_update_time FROM cases WHERE shop_id = $1;

-- name: InsertCase :exec
INSERT INTO cases (shop_id, id, seq, return_sn, order_sn, title, reason, reason_code, item_name, item_price,
                   thumb_url, status, marketplace_status, deadline_at, outcome, buyer_masked, history, evidence,
                   created_at, synced_at, marketplace_update_time)
VALUES (sqlc.arg(shop_id), sqlc.arg(id), sqlc.arg(seq), sqlc.arg(return_sn), sqlc.arg(order_sn), sqlc.arg(title),
        sqlc.arg(reason), sqlc.arg(reason_code), sqlc.arg(item_name), sqlc.arg(item_price), sqlc.narg(thumb_url),
        sqlc.arg(status), sqlc.arg(marketplace_status), sqlc.narg(deadline_at), sqlc.narg(outcome)::jsonb,
        sqlc.arg(buyer_masked), sqlc.arg(history), sqlc.arg(evidence), sqlc.arg(created_at), sqlc.arg(synced_at), sqlc.arg(marketplace_update_time));

-- name: ListCases :many
SELECT c.id, c.return_sn, c.order_sn, c.title, c.reason, c.item_name, c.item_price, c.thumb_url, c.status, c.deadline_at,
       (CASE WHEN c.status = 'needs_decision'
                  AND jsonb_typeof(c.analysis) = 'object'
                  AND c.analysis ? 'verdict' AND c.analysis ? 'options'
                  AND COALESCE(c.analysis->'verdict'->>'confidence', '') <> 'low'
             THEN c.suggestion ELSE NULL::jsonb END) AS suggestion,
       c.outcome, c.quota_blocked, COALESCE(r.check_state, '') AS check_state, r.next_at AS check_retry_at,
       COALESCE(ac.rules_version, '') AS rules_version, COALESCE(ac.prompt_version, '') AS prompt_version
FROM cases c
LEFT JOIN agent_runs r ON r.shop_id = c.shop_id AND r.case_id = c.id
LEFT JOIN analysis_cache ac ON ac.content_hash = r.input_hash
WHERE c.shop_id = $1
ORDER BY c.seq;

-- name: GetCaseThumbURL :one
SELECT thumb_url FROM cases WHERE shop_id = $1 AND id = $2;

-- name: GetCase :one
SELECT * FROM cases WHERE shop_id = $1 AND id = $2;

-- name: GetCaseSteps :many
SELECT idx, label, tool, status, ms FROM case_steps WHERE shop_id = $1 AND case_id = $2 ORDER BY idx;
