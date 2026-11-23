#!/bin/sh
# Tira screenshots de todas as telas do painel (claro, escuro e celular).
#
#   ./ferramentas/capturas.sh
#
# Precisa do painel no ar e da senha dele:
#   PAINEL_SENHA='...' ./ferramentas/capturas.sh
set -eu

RAIZ=$(cd "$(dirname "$0")/.." && pwd)
SAIDA=${SAIDA:-$RAIZ/docs/capturas}
URL=${PAINEL_URL:-http://127.0.0.1:8099}
SENHA=${PAINEL_SENHA:-}

if [ -z "$SENHA" ]; then
  printf 'senha do painel: '
  stty -echo 2>/dev/null || true
  read -r SENHA
  stty echo 2>/dev/null || true
  echo
fi

mkdir -p "$SAIDA"
echo "construindo a imagem do chromium headless (só na primeira vez)…"
docker build -q -t painel-capturas "$RAIZ/ferramentas/capturas" >/dev/null

echo "capturando de $URL para $SAIDA"
docker run --rm \
  --network host \
  -e PAINEL_URL="$URL" \
  -e PAINEL_SENHA="$SENHA" \
  -e SAIDA=/capturas \
  -e TZ="${TZ:-America/Sao_Paulo}" \
  -v "$SAIDA:/capturas" \
  painel-capturas

ls -1 "$SAIDA"
