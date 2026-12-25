#!/usr/bin/env bash
# Повторяемый сценарий ночного инцидента: сбой чата Алисы -> paid без доставки ->
# заказ Боба доходит -> восстановление -> awaiting_payment, затем paid.
set -euo pipefail
cd "$(dirname "$0")/../.."

PROJECT="${PROJECT:-shop-demo}"
ALICE_ID="01900000-0000-7000-8000-000000000101"
BOB_ID="01900000-0000-7000-8000-000000000102"
ALICE_CHAT="41001"
BOB_CHAT="41002"

die() { echo "$*" >&2; exit 1; }
need() { command -v "$1" >/dev/null || die "нужен $1"; }
need curl
need jq
need docker

# Опубликованный хост-порт сервиса. Берём из config, а не из port:
# config работает и на остановленном стенде.
published() { # service [container_port]
  local svc="$1" target="${2:-}"
  docker compose -p "$PROJECT" -f docker-compose.yml config --format json 2>/dev/null \
    | jq -r --arg s "$svc" --arg t "$target" '
        .services[$s].ports[]?
        | select($t == "" or (.target|tostring) == $t)
        | (.published|tostring)' \
    | head -1
}

if [[ -z "${GATEWAY_URL:-}" ]]; then
  p="$(published gateway 8080)"
  [[ -n "$p" ]] || die "не нашёл опубликованный порт gateway:8080 в docker-compose.yml"
  GATEWAY_URL="http://localhost:${p}"
fi
if [[ -z "${KEYCLOAK_URL:-}" ]]; then
  p="$(published keycloak 8080)"
  [[ -n "$p" ]] || die "не нашёл опубликованный порт keycloak:8080 в docker-compose.yml"
  KEYCLOAK_URL="http://localhost:${p}"
fi
if [[ -z "${TELEGRAM_URL:-}" ]]; then
  p="$(published telegram)"
  [[ -n "$p" ]] || die "не нашёл опубликованный порт сервиса telegram в docker-compose.yml"
  TELEGRAM_URL="http://localhost:${p}"
fi

echo "gateway=$GATEWAY_URL keycloak=$KEYCLOAK_URL telegram=$TELEGRAM_URL"

probe() { # url name
  local url="$1" name="$2" deadline=$((SECONDS + 60))
  echo "жду $name ..."
  while ((SECONDS < deadline)); do
    if curl -fsS -o /dev/null --max-time 5 "$url"; then
      echo "  $name готов"
      return 0
    fi
    sleep 2
  done
  die "$name недоступен: $url
Подними стенд и повтори:
  docker compose -p $PROJECT -f docker-compose.yml -f ops/compose.yaml up -d --build
  docker compose -p $PROJECT ps"
}

probe "$KEYCLOAK_URL/realms/ecommerce/.well-known/openid-configuration" "Keycloak"
probe "$GATEWAY_URL/v1/products?limit=1" "Gateway"
probe "$TELEGRAM_URL/messages?chat_id=1" "Симулятор Telegram"

# UUIDv7 обязателен: request_id валидируется как UUIDv7 на границе gRPC.
uuid7() {
  local ms t r
  ms="$(date +%s%3N)"
  t="$(printf '%012x' "$ms")"
  r="$(od -An -tx1 -N10 /dev/urandom | tr -d ' \n')"
  printf '%s-%s-7%s-8%s-%s\n' "${t:0:8}" "${t:8:4}" "${r:0:3}" "${r:3:3}" "${r:6:12}"
}

token() {
  curl -fsS "$KEYCLOAK_URL/realms/ecommerce/protocol/openid-connect/token" \
    -d client_id=course-tests -d grant_type=password -d scope=openid \
    -d "username=$1" -d password=course-password | jq -r .access_token
}

api() { # method path token [body]
  local method="$1" path="$2" tok="$3" body="${4:-}"
  if [[ -n "$body" ]]; then
    curl -fsS -X "$method" "$GATEWAY_URL$path" \
      -H "Authorization: Bearer $tok" -H 'Content-Type: application/json' -d "$body"
  else
    curl -fsS -X "$method" "$GATEWAY_URL$path" -H "Authorization: Bearer $tok"
  fi
}

rule() {
  curl -fsS "$TELEGRAM_URL/rules" -H 'Content-Type: application/json' \
    -d "{\"chat_id\":\"$1\",\"mode\":\"$2\"}" >/dev/null
}

records() { # kind chat order_id
  curl -fsS "$TELEGRAM_URL/$1?chat_id=$2" \
    | jq -r --arg k "$1" --arg o "order_id=$3" '.[$k][] | select(.text | contains($o)) | .text'
}

count() { records "$@" | grep -c . || true; }

wait_for() { # kind chat order_id want timeout_sec
  local deadline=$((SECONDS + $5))
  while ((SECONDS < deadline)); do
    if [[ "$(count "$1" "$2" "$3")" -ge "$4" ]]; then return 0; fi
    sleep 1
  done
  die "timeout: $1 для заказа $3 (ждали $4, есть $(count "$1" "$2" "$3"))"
}

purchase() { # user_id token sku -> order_id
  local uid="$1" tok="$2" sku="$3" rid
  rid="$(uuid7)"
  api DELETE "/v1/users/$uid/cart" "$tok" >/dev/null
  api POST "/v1/users/$uid/cart/items" "$tok" "{\"sku\":\"$sku\",\"count\":1}" >/dev/null
  api POST "/v1/users/$uid/checkouts" "$tok" "{\"request_id\":\"$rid\"}" | jq -r .order_id
}

main() {
  local mgr alice bob sku a_order b_order statuses
  mgr="$(token carol)"
  alice="$(token alice)"
  bob="$(token bob)"
  sku="INC-$(uuid7 | tr 'a-z' 'A-Z')"

  # Мелкая сумма: антифрод отклоняет только крупные платежи.
  api POST /v1/products "$mgr" "{\"sku\":\"$sku\",\"name\":\"Hoodie\",\"price\":100}" >/dev/null
  api PUT "/v1/products/$sku/stock" "$mgr" '{"count":100}' >/dev/null
  api PUT "/v1/users/$ALICE_ID/telegram" "$alice" "{\"chat_id\":\"$ALICE_CHAT\"}" >/dev/null
  api PUT "/v1/users/$BOB_ID/telegram" "$bob" "{\"chat_id\":\"$BOB_CHAT\"}" >/dev/null

  echo "1) сбой доставки для чата Алисы ($ALICE_CHAT)"
  rule "$ALICE_CHAT" fail
  rule "$BOB_CHAT" ok

  a_order="$(purchase "$ALICE_ID" "$alice" "$sku")"
  api POST "/v1/orders/$a_order/payments" "$alice" >/dev/null
  # В HTTP-JSON статус — имя proto-enum, а не "paid".
  if [[ "$(api GET "/v1/orders/$a_order" "$alice" | jq -r .order.status)" != "ORDER_STATUS_PAID" ]]; then
    die "заказ Алисы не оплачен"
  fi
  echo "   заказ Алисы $a_order = ORDER_STATUS_PAID"

  wait_for attempts "$ALICE_CHAT" "$a_order" 1 30
  if [[ "$(count messages "$ALICE_CHAT" "$a_order")" != "0" ]]; then
    die "сообщение Алисы дошло во время сбоя — сценарий не воспроизведён"
  fi
  echo "   попытки есть, доставок нет"

  echo "2) заказ Боба во время того же сбоя"
  b_order="$(purchase "$BOB_ID" "$bob" "$sku")"
  api POST "/v1/orders/$b_order/payments" "$bob" >/dev/null
  wait_for messages "$BOB_CHAT" "$b_order" 2 30
  echo "   Боб ($b_order) получил awaiting_payment и paid"

  echo "3) восстановление доставки — без повторной оплаты"
  rule "$ALICE_CHAT" ok
  wait_for messages "$ALICE_CHAT" "$a_order" 2 90

  echo "4) порядок сообщений Алисы:"
  records messages "$ALICE_CHAT" "$a_order" | sed 's/^/   /'
  statuses="$(records messages "$ALICE_CHAT" "$a_order" | grep -o 'status=[a-z_]*' | paste -sd' ' -)"
  if [[ "$statuses" != "status=awaiting_payment status=paid" ]]; then
    die "неверный порядок доставки: $statuses"
  fi

  echo "5) попытки vs реальные доставки (Алиса):"
  echo "   attempts=$(count attempts "$ALICE_CHAT" "$a_order") messages=$(count messages "$ALICE_CHAT" "$a_order")"
  echo "OK: order_id=$a_order — сохрани его для расследования в Grafana и Jaeger"
}

main "$@"