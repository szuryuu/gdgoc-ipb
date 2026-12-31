#!/bin/sh
# Pemakaian model hari ini: jumlah panggilan dan token (dari tabel model_calls),
# plus perkiraan biaya dari GEMINI_PRICE_IN_PER_M dan GEMINI_PRICE_OUT_PER_M (USD per 1 juta token; 0 = tidak dihitung).
# Perlu .env dan postgres lewat docker compose (make dev/test).
set -eu
cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
  echo "belum ada .env; jalankan make env dulu" >&2
  exit 1
fi

row=$(docker compose exec -T postgres psql -U saksiretur -d saksiretur -t -A -F'|' -c \
  "SELECT COALESCE(COUNT(*),0), COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0) FROM model_calls WHERE at >= date_trunc('day', now());")
calls=$(printf '%s' "$row" | cut -d'|' -f1)
in=$(printf '%s' "$row" | cut -d'|' -f2)
out=$(printf '%s' "$row" | cut -d'|' -f3)
calls=${calls:-0}; in=${in:-0}; out=${out:-0}

echo "panggilan model hari ini (UTC): $calls"
echo "token masuk: $in | token keluar: $out"

in_price=$(sed -n 's/^GEMINI_PRICE_IN_PER_M=//p' .env | head -1)
out_price=$(sed -n 's/^GEMINI_PRICE_OUT_PER_M=//p' .env | head -1)
in_price=${in_price:-0}; out_price=${out_price:-0}

cost=$(awk -v i="$in" -v o="$out" -v ip="$in_price" -v op="$out_price" \
  'BEGIN { printf "%.6f", i/1000000*ip + o/1000000*op }')
echo "perkiraan biaya hari ini (USD): $cost  (masuk $in_price / keluar $out_price per 1 juta token)"
