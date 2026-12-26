#!/usr/bin/env bash
# Снимает pprof-профили с живого сервиса. Запускать, ПОКА идёт нагрузка
# (ops/scripts/load.sh в соседнем терминале): без нагрузки CPU-профиль пустой.
set -euo pipefail
cd "$(dirname "$0")/../.."

PROJECT="${PROJECT:-shop-demo}"
SERVICE="${SERVICE:-cart}"
SECS="${SECS:-30}"
OUT="${OUT:-ops/pprof}"

mkdir -p "$OUT"

fetch() { # path outfile
  # -T отключает TTY: профиль — бинарный gzip, TTY его испортит.
  # 9100 — внутренний obs-порт (OBS_PORT), наружу не опубликован.
  docker compose -p "$PROJECT" -f docker-compose.yml -f ops/compose.yaml \
    exec -T "$SERVICE" wget -qO- "http://localhost:9100/debug/pprof/$1" > "$OUT/$2"
}

echo "CPU-профиль ${SERVICE}: ${SECS}s — нагрузка должна идти прямо сейчас"
fetch "profile?seconds=${SECS}" "${SERVICE}-cpu.pb.gz"
fetch heap "${SERVICE}-heap.pb.gz"
fetch goroutine "${SERVICE}-goroutine.pb.gz"

go tool pprof -top -nodecount=20 "$OUT/${SERVICE}-cpu.pb.gz" > "$OUT/${SERVICE}-cpu-top.txt"
cat "$OUT/${SERVICE}-cpu-top.txt"

echo
echo "flame graph: go tool pprof -http=:8081 $OUT/${SERVICE}-cpu.pb.gz (VIEW → Flame Graph)"