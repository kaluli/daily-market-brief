#!/usr/bin/env bash
# Dry run: 5.000 € ficticios por agente, con las noticias guardadas en Neon y
# precios reales. Solo lee la base; no toca las carteras de la web.
# El informe queda en tmp/dryrun/informe.md.
#
#   ./scripts/fetch-prices.sh      # primero, para tener precios al día
#   ./scripts/dryrun-neon.sh -from=2026-11-01
set -e
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

for ENV_FILE in "$ROOT/.env.neon" "$ROOT/.env"; do
  if [ -f "$ENV_FILE" ]; then
    set -a
    # shellcheck disable=SC1090
    source "$ENV_FILE"
    set +a
  fi
done

if [ -z "${DATABASE_URL:-}" ]; then
  echo "Falta DATABASE_URL (revisa $ROOT/.env.neon)"
  exit 1
fi

cd "$ROOT/apps/api"
go run ./cmd/dryrun "$@"
