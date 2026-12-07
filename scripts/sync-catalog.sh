#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
OFFER_ANDROID_ASSETS="${1:-../offer/app/src/main/assets}"
test -d "$OFFER_ANDROID_ASSETS"
cp internal/catalog/adapters/driven/embedded/catalog.json "$OFFER_ANDROID_ASSETS/catalog.json"
