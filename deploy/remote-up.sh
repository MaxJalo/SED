#!/bin/sh
# Поднимает или обновляет боевой контур на сервере.
# Запускать из любой папки: sh deploy/remote-up.sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$ROOT"

if [ ! -f .env ]; then
  echo "Нет файла .env. Скопируйте deploy/env.production.example и заполните его." >&2
  exit 1
fi

COMPOSE="docker compose --env-file .env -f deploy/docker-compose.production.yml"

$COMPOSE pull
$COMPOSE up -d --remove-orphans

echo "Жду готовности API..."
i=0
while [ "$i" -lt 30 ]; do
  if docker compose --env-file .env -f deploy/docker-compose.production.yml exec -T api wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1; then
    echo "API отвечает."
    $COMPOSE ps
    exit 0
  fi
  i=$((i + 1))
  sleep 2
done

echo "API не ответил за 60 секунд. Смотрите: docker compose -f deploy/docker-compose.production.yml logs api" >&2
exit 1
