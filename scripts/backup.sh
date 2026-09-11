#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
mkdir -p backups
OFFER_BACKUP="backups/offer-$(date -u +%Y%m%dT%H%M%SZ).dump"
OFFER_DOCKER_ARGS=()
if [[ -n "${OFFER_DOCKER_CONTEXT:-}" ]]; then OFFER_DOCKER_ARGS+=(--context "$OFFER_DOCKER_CONTEXT"); fi
docker "${OFFER_DOCKER_ARGS[@]}" compose exec -T db pg_dump -U offer -d offer -Fc > "$OFFER_BACKUP"
test -s "$OFFER_BACKUP"
printf '%s\n' "$OFFER_BACKUP"
