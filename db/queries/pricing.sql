-- name: CountMonthlyChecks :one
SELECT COUNT(*)::bigint AS used,
       date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date AS month_start
FROM monthly_check_usage
WHERE shop_id = $1
  AND month_start = date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta')::date;
