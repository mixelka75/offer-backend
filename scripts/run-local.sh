#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -f .env ]]; then set -a; source .env; set +a; fi
export DATABASE_URL="${DATABASE_URL:-postgres://offer:offer_local_only@127.0.0.1:55432/offer?sslmode=disable}"
export LISTEN_ADDR="${LISTEN_ADDR:-127.0.0.1:8080}"
OFFER_GO_BIN="$(command -v go || true)"
if [[ -z "$OFFER_GO_BIN" ]]; then OFFER_GO_BIN=/usr/local/go/bin/go; fi
exec "$OFFER_GO_BIN" run ./cmd/server
