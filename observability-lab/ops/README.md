# Стенд наблюдаемости

## Поднять
```bash
docker compose -p shop-demo -f docker-compose.yml -f ops/compose.yaml up -d --build

# pprof: на что Cart тратит CPU при checkout

## Как снято
- стенд: `docker compose -p shop-demo -f docker-compose.yml -f ops/compose.yaml up -d --build`
- терминал 1: `RATE=5 DURATION=3m ./ops/scripts/load.sh`
- терминал 2 (через ~10 с после старта нагрузки): `./ops/scripts/pprof.sh`
- артефакты: `cart-cpu.pb.gz`, `cart-cpu-top.txt`, `cart-heap.pb.gz`, `cart-goroutine.pb.gz`

## Команды анализа
    go tool pprof -top ops/pprof/cart-cpu.pb.gz        # сортировка по flat
    go tool pprof -top -cum ops/pprof/cart-cpu.pb.gz   # сортировка по cum
    go tool pprof -list 'Checkout' ops/pprof/cart-cpu.pb.gz
    go tool pprof -http=:8081 ops/pprof/cart-cpu.pb.gz # VIEW → Flame Graph

## flat vs cum
- **flat** — сэмплы, где функция сама стояла на CPU (её собственный код).
- **cum** — сэмплы, где функция была где-то в стеке (она + всё, что она вызвала).
- Обработчик checkout имеет большой cum и почти нулевой flat: он лишь
  делегирует. Реальные «тратители» CPU видны по flat: сериализация
  JSON/protobuf, копирование памяти, GC. Широкая «plateau»-вершина на
  flame graph = функция с большим flat; широкая башня = большой cum.

## Ответ на вопрос «на что Cart тратит CPU при checkout?»
(заполнить по top/flame после прогона: топ-3 по flat, топ-3 по cum,
примерная доля бизнес-логики vs сериализация/gRPC/трейсинг/GC)

## Безопасность
`/debug/pprof` живёт только на внутреннем порту 9100 и через gateway
недоступен: `curl -s -o /dev/null -w '%{http_code}\n' http://localhost:<порт-gateway>/debug/pprof/` → 404.