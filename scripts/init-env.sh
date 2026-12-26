#!/usr/bin/env bash
# Membuat .env dari .env.example dan mengisi rahasia lokal secara acak. Tidak menimpa .env yang sudah ada.
set -euo pipefail
cd "$(dirname "$0")/.."
if [ -e .env ]; then echo ".env sudah ada, dibiarkan"; exit 0; fi
rnd() { openssl rand -hex 24; }
pw=$(rnd)
umask 077
sed -e "s/^POSTGRES_PASSWORD=\$/POSTGRES_PASSWORD=$pw/" \
    -e "s/GANTI_PASSWORD/$pw/" \
    -e "s/^MARKETPLACE_PARTNER_KEY=\$/MARKETPLACE_PARTNER_KEY=$(rnd)/" \
    -e "s/^WEBHOOK_SECRET=\$/WEBHOOK_SECRET=$(rnd)/" \
    -e "s/^INTERNAL_INGRESS_TOKEN=\$/INTERNAL_INGRESS_TOKEN=$(rnd)/" \
    -e "s/^SESSION_SECRET=\$/SESSION_SECRET=$(rnd)/" \
    .env.example > .env
echo ".env dibuat"
