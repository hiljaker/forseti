#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
	cp .env.example .env
fi
set -a
# shellcheck disable=SC1091
. ./.env
set +a

if command -v docker >/dev/null 2>&1; then
	docker compose up -d postgres >/dev/null
	for _ in $(seq 1 30); do
		if docker compose exec -T postgres pg_isready -h 127.0.0.1 -U "${POSTGRES_USER:-forsetti}" -d postgres >/dev/null 2>&1; then
			break
		fi
		sleep 1
	done
	docker compose exec -T postgres pg_isready -h 127.0.0.1 -U "${POSTGRES_USER:-forsetti}" -d postgres >/dev/null
fi

if [ -z "${TEST_DATABASE_URL:-}" ]; then
	echo "TEST_DATABASE_URL is required (sumber .env)" >&2
	exit 1
fi

echo "running 100k load scenario (fresh temporary database)"
go test -tags=load ./test/load -count=1 -v -timeout 20m
