#!/bin/sh
# Tira screenshots de todas as telas do painel (claro, escuro e celular).
#
#   ./tools/screenshots.sh
#
# Precisa do painel no ar e da senha dele:
#   PANEL_PASSWORD='...' ./tools/screenshots.sh
#
# VARIANTS escolhe sufixo:largura:tema por passada; SCALE é o device pixel
# ratio; OUT_DIR é onde as imagens caem.
set -eu

ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT_DIR=${OUT_DIR:-$ROOT/docs/screenshots}
URL=${PANEL_URL:-http://127.0.0.1:8099}
PASSWORD=${PANEL_PASSWORD:-}

if [ -z "$PASSWORD" ] && [ -t 0 ]; then
  printf 'senha do painel: '
  stty -echo 2>/dev/null || true
  read -r PASSWORD
  stty echo 2>/dev/null || true
  echo
fi
if [ -z "$PASSWORD" ]; then
  echo "falta a senha do painel: rode com PANEL_PASSWORD='...' $0" >&2
  exit 2
fi

mkdir -p "$OUT_DIR"
echo "construindo a imagem do chromium headless (só na primeira vez)…"
docker build -q -t painel-screenshots "$ROOT/tools/screenshots" >/dev/null

echo "capturando de $URL para $OUT_DIR"
docker run --rm \
  --network host \
  -e PANEL_URL="$URL" \
  -e PANEL_PASSWORD="$PASSWORD" \
  -e OUT_DIR=/capturas \
  -e TZ="${TZ:-America/Sao_Paulo}" \
  -e TARGET_SERVER="${TARGET_SERVER:-}" \
  -e VARIANTS="${VARIANTS:-}" \
  -e SCALE="${SCALE:-2}" \
  -v "$OUT_DIR:/capturas" \
  painel-screenshots

ls -1 "$OUT_DIR"
