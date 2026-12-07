#!/usr/bin/env bash
# Прямой выход в интернет для docker-сети offer на devbox.
#
# На хосте TCP/UDP из docker-бриджей заворачивается в mangle/XRAY (TPROXY), и наружу такой трафик
# не уходит. Проекты, которым нужен интернет (idei-kotyat, tv-downloads, mireapprove), исключены
# правилом RETURN по своему бриджу; здесь то же самое для offer_default (синк вакансий, OpenRouter).
#
# Запускают systemd (deploy/offer-route.service, после загрузки) и deploy/server-deploy.sh после
# compose up. Идемпотентен; правила для старых бриджей (если сеть пересоздали) удаляет.
# "remove" — убрать правило.
set -euo pipefail

network=offer_default
comment=mxl-offer-direct
ipt=(iptables -w -t mangle)
action=${1:-add}

current=""
if id=$(docker network inspect --format '{{.Id}}' "$network" 2>/dev/null); then
  name=$(docker network inspect --format '{{index .Options "com.docker.network.bridge.name"}}' "$network")
  [[ $name == "<no value>" ]] && name=""
  current=${name:-br-${id:0:12}}
fi

"${ipt[@]}" -S PREROUTING 2>/dev/null \
  | awk -v c="--comment $comment " 'index($0, c) { for (i = 1; i < NF; i++) if ($i == "-i") print $(i + 1) }' \
  | while IFS= read -r bridge; do
      if [[ $action == remove || $bridge != "$current" ]]; then
        "${ipt[@]}" -D PREROUTING -i "$bridge" -m comment --comment "$comment" -j RETURN
        echo "removed direct egress for $bridge"
      fi
    done

[[ $action == remove ]] && exit 0
if [[ -z $current ]]; then
  echo "network $network does not exist yet, nothing to do"
  exit 0
fi
if ! "${ipt[@]}" -C PREROUTING -i "$current" -m comment --comment "$comment" -j RETURN 2>/dev/null; then
  "${ipt[@]}" -I PREROUTING 1 -i "$current" -m comment --comment "$comment" -j RETURN
  echo "direct egress enabled for $network ($current)"
fi
