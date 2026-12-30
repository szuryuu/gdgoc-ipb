-- name: UpsertShop :one
INSERT INTO shops (id, name, initials, marketplace, marketplace_shop_id, connected, demo)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (id) DO UPDATE SET
    name = EXCLUDED.name,
    initials = EXCLUDED.initials,
    marketplace = EXCLUDED.marketplace,
    marketplace_shop_id = EXCLUDED.marketplace_shop_id,
    connected = EXCLUDED.connected,
    demo = EXCLUDED.demo
RETURNING *;

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, shop_id, user_name, user_email, user_initials, expires_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetSession :one
SELECT s.user_name, s.user_email, s.user_initials,
       sh.id AS shop_id, sh.name AS shop_name, sh.initials AS shop_initials, sh.marketplace,
       sh.marketplace_shop_id, sh.connected, sh.demo,
       EXISTS (SELECT 1 FROM telegram_links t WHERE t.shop_id = sh.id AND t.connected_at IS NOT NULL) AS telegram_connected
FROM sessions s
JOIN shops sh ON sh.id = s.shop_id
WHERE s.token_hash = sqlc.arg(token_hash) AND s.expires_at > sqlc.arg(now);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= sqlc.arg(now);

-- name: EnsureGoogleShop :execrows
INSERT INTO shops (id, name, initials, marketplace, connected, demo, google_sub)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(initials), sqlc.arg(marketplace), false, false, sqlc.arg(google_sub))
ON CONFLICT (google_sub) DO NOTHING;

-- name: GetShopByGoogleSub :one
SELECT * FROM shops WHERE google_sub = sqlc.arg(google_sub);
