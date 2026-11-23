#!/bin/sh
# Teste de interface contra o painel que está no ar.
#   PANEL_PASSWORD='...' ./tools/uitest.sh
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
URL=${PANEL_URL:-http://127.0.0.1:8099}
PASSWORD=${PANEL_PASSWORD:-}
if [ -z "$PASSWORD" ]; then
  printf 'senha do painel: '
  stty -echo 2>/dev/null || true; read -r PASSWORD; stty echo 2>/dev/null || true; echo
fi
docker build -q -t painel-uitest "$ROOT/tools/uitest" >/dev/null
docker run --rm --network host \
  -e PANEL_URL="$URL" -e PANEL_PASSWORD="$PASSWORD" -e TEST_PORT="${TEST_PORT:-25570}" \
  painel-uitest
