#!/usr/bin/env bash
# demo-warm: buat satu toko demo dan tunggu semua kasusnya selesai dianalisis.
# Jalankan setelah mock dan app berjalan (make demo-warm sudah menunggu keduanya siap).
# Setelah selesai, toko demo baru akan pakai cache analisis (0 panggilan model).

set -euo pipefail

APP="${APP_URL:-http://localhost:8080}"
COOKIE_JAR="$(mktemp)"
trap 'rm -f "$COOKIE_JAR"' EXIT

echo "→ Membuat toko demo awal..."
STATUS=$(curl -s -o /dev/null -w "%{http_code}" -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -X POST -H "X-Requested-With: returjaga" "$APP/api/session/demo")
if [ "$STATUS" != "200" ]; then
  echo "✗ Gagal membuat sesi demo (HTTP $STATUS)." >&2
  exit 1
fi

echo "→ Memicu sinkron kasus..."
curl -s -o /dev/null -b "$COOKIE_JAR" "$APP/api/cases"

echo "→ Menunggu analisis selesai (maks 120 detik)..."
for i in $(seq 1 120); do
  BODY=$(curl -s -b "$COOKIE_JAR" "$APP/api/cases")
  CHECKING=$(echo "$BODY" | python3 -c "
import sys, json
try:
    data = json.load(sys.stdin)
    cases = data.get('cases', [])
    print(sum(1 for c in cases if c.get('status') == 'checking'))
except Exception:
    print(-1)
" 2>/dev/null)
  if [ "$CHECKING" = "0" ]; then
    echo "✓ Cache analisis hangat ($i detik). Toko demo baru akan pakai cache ini."
    exit 0
  fi
  sleep 1
done

echo "✗ Analisis belum selesai dalam 120 detik. Periksa log app." >&2
exit 1
