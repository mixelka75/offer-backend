#!/usr/bin/env bash
# Выкладка на сервер (devbox, /opt/offer-backend). Запускает GitHub Actions по SSH ключом из
# /root/.ssh/authorized_keys с restrict,command="/bin/bash /opt/offer-backend/deploy/server-deploy.sh",
# так что этим ключом можно только выложить коммит из main, и ничего больше.
#
# Запрос: SSH_ORIGINAL_COMMAND="deploy <sha>", вручную: deploy/server-deploy.sh <sha>.
# stdin: две строки, пользователь и токен GHCR. Нужны, только если образа sha-<sha> ещё нет локально.
#
# Всё тело внутри main(): git reset ниже переписывает этот файл, а bash читает скрипт по ходу выполнения.
set -Eeuo pipefail

main() {
  local repo_dir=/opt/offer-backend
  local image=ghcr.io/mixelka75/offer-backend
  local prod_tag=offer-backend:prod
  local keep_images=3

  local req=${SSH_ORIGINAL_COMMAND:-deploy ${1:-}}
  if [[ ! $req =~ ^deploy\ ([0-9a-f]{40})$ ]]; then
    echo "usage: deploy <40-char commit sha>" >&2
    exit 2
  fi
  local sha=${BASH_REMATCH[1]}
  local ref=$image:sha-$sha

  exec 9>/run/lock/offer-deploy.lock
  flock -w 600 9 || { echo "another deploy is still running" >&2; exit 1; }

  cd "$repo_dir"
  compose() { docker compose -f compose.yaml -f deploy/compose.server.yaml "$@"; }

  log "git pull → ${sha:0:12}"
  git fetch --quiet --prune origin main
  if ! git merge-base --is-ancestor "$sha" origin/main; then
    echo "commit $sha is not on origin/main" >&2
    exit 1
  fi
  git reset --quiet --hard "$sha"
  git log -1 --format='%h %s (%an, %ar)'

  if ! docker image inspect "$ref" >/dev/null 2>&1; then
    log "docker pull $ref"
    local user="" token=""
    IFS= read -r -t 10 user || true
    IFS= read -r -t 10 token || true
    if [[ -z $user || -z $token ]]; then
      echo "$ref is not present locally and no GHCR credentials were given on stdin" >&2
      exit 1
    fi
    # Токен живёт только во временном конфиге на время pull.
    DOCKER_CFG=$(mktemp -d)
    printf '%s' "$token" | DOCKER_CONFIG=$DOCKER_CFG docker login ghcr.io -u "$user" --password-stdin >/dev/null
    DOCKER_CONFIG=$DOCKER_CFG docker pull "$ref"
    rm -rf "$DOCKER_CFG"
    DOCKER_CFG=""
  fi

  # Откатываться на то, что крутится сейчас (в первый раз это ещё образ, собранный на сервере).
  local prev="" running
  running=$(compose ps -q api 2>/dev/null || true)
  if [[ -n $running ]]; then
    prev=$(docker inspect --format '{{.Image}}' "$running" 2>/dev/null || true)
  fi

  log "docker compose up"
  docker tag "$ref" "$prod_tag"
  if ! compose up -d --no-build --wait --wait-timeout 180; then
    echo "new version did not become healthy, last api logs:" >&2
    compose logs --no-color --tail=80 api >&2 || true
    if [[ -n $prev ]]; then
      log "rollback to $prev"
      docker tag "$prev" "$prod_tag"
      compose up -d --no-build --wait --wait-timeout 180 || true
    fi
    exit 1
  fi
  compose ps
  # Выход в интернет для сети offer мимо XRAY хоста; нужен, если сеть пересоздали.
  bash deploy/network-route.sh || echo "warning: direct egress rule was not applied" >&2

  # Оставляем несколько последних образов для ручного отката: docker tag <старый> offer-backend:prod.
  docker images "$image" --format '{{.Tag}}' | tail -n +$((keep_images + 1)) | while IFS= read -r t; do
    docker image rm "$image:$t" >/dev/null 2>&1 || true
  done

  log "deployed ${sha:0:12}"
  exit 0
}

log() { printf '\n==> %s\n' "$*"; }

DOCKER_CFG=""
trap 'if [[ -n $DOCKER_CFG ]]; then rm -rf "$DOCKER_CFG"; fi' EXIT

main "$@"
# shellcheck disable=SC2317  # страховка: ничего ниже этой строки bash уже не прочитает
exit
