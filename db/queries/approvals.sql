-- name: CreateApproval :exec
INSERT INTO approvals (id, shop_id, case_id, option, gate, title, effect, irreversible, amount, calls,
                       case_revision, payload_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13);

-- Token hanya bisa diterbitkan untuk persetujuan milik toko itu yang masih menunggu dan belum kedaluwarsa.
-- name: IssueApprovalToken :execrows
UPDATE approvals
SET token_hash = sqlc.arg(token_hash), token_expires_at = sqlc.arg(token_expires_at)
WHERE id = sqlc.arg(id) AND shop_id = sqlc.arg(shop_id) AND status = 'pending' AND expires_at > sqlc.arg(now);

-- name: LockApprovalByToken :one
SELECT id, payload_hash, calls, token_expires_at, consumed_endpoints
FROM approvals
WHERE token_hash = $1
FOR UPDATE;

-- name: MarkEndpointConsumed :exec
UPDATE approvals SET consumed_endpoints = array_append(consumed_endpoints, sqlc.arg(endpoint)::text) WHERE id = sqlc.arg(id);
