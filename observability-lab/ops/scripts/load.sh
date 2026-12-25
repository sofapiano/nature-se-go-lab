#!/usr/bin/env bash
# Нагрузка через k6 в контейнере: локально ставить ничего не нужно.
set -euo pipefail
cd "$(dirname "$0")/../.."

PROJECT="${PROJECT:-shop-demo}"
RATE="${RATE:-5}"
DURATION="${DURATION:-2m}"

published() { # service [container_port]
  local svc="$1" target="${2:-}"
  docker compose -p "$PROJECT" -f docker-compose.yml config --format json 2>/dev/null \
    | jq -r --arg s "$svc" --arg t "$target" '
        .services[$s].ports[]?
        | select($t == "" or (.target|tostring) == $t)
        | (.published|tostring)' \
    | head -1
}

gw="$(published gateway 8080)"
kc="$(published keycloak 8080)"
[[ -n "$gw" && -n "$kc" ]] || { echo "не нашёл порты gateway/keycloak в docker-compose.yml" >&2; exit 1; }

GATEWAY_URL="${GATEWAY_URL:-http://host.docker.internal:${gw}}"
KEYCLOAK_URL="${KEYCLOAK_URL:-http://host.docker.internal:${kc}}"

echo "нагрузка: ${RATE} покупок/с, длительность ${DURATION}, gateway=${GATEWAY_URL}"
docker run --rm -i \
  --add-host=host.docker.internal:host-gateway \
  -e GATEWAY_URL="$GATEWAY_URL" \
  -e KEYCLOAK_URL="$KEYCLOAK_URL" \
  -e RATE="$RATE" \
  -e DURATION="$DURATION" \
  -v "$PWD/ops/load:/scripts:ro" \
  grafana/k6:0.52.0 run /scripts/k6.js