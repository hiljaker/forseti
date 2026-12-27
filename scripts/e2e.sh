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

E2E_DB="${E2E_DATABASE_NAME:-forsetti_e2e}"
POSTGRES_PORT="${POSTGRES_PORT:-5432}"
RABBITMQ_PORT="${RABBITMQ_PORT:-5672}"
S3_HOST_PORT="${S3_HOST_PORT:-9000}"
API_HOST_PORT="${API_HOST_PORT:-8080}"

POSTGRES_USER="${POSTGRES_USER:-forsetti}"
POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-forsetti}"
DATABASE_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:${POSTGRES_PORT}/${E2E_DB}?sslmode=disable"

export APP_ENV="${APP_ENV:-development}"
export PORT="$API_HOST_PORT"
export DATABASE_URL
export MIGRATE_DATABASE_URL="$DATABASE_URL"
export E2E_DATABASE_URL="$DATABASE_URL"
export E2E_BASE_URL="http://localhost:${API_HOST_PORT}"
export RABBITMQ_URL="${RABBITMQ_URL:-amqp://forsetti:forsetti@localhost:${RABBITMQ_PORT}/}"
export S3_ENDPOINT="http://localhost:${S3_HOST_PORT}"
export S3_BUCKET="${S3_BUCKET:-forsetti-raw}"
export S3_REGION="${S3_REGION:-us-east-1}"
export S3_ACCESS_KEY="${S3_ACCESS_KEY:-forsetti}"
export S3_SECRET_KEY="${S3_SECRET_KEY:-forsetti-secret}"
export SEED_PASSWORD="${SEED_PASSWORD:-forsetti-demo}"
export WEBHOOK_SECRET_ALPHA="${WEBHOOK_SECRET_ALPHA:-dev-alpha-webhook-secret-change-me}"
export WEBHOOK_SECRET_BETA="${WEBHOOK_SECRET_BETA:-dev-beta-webhook-secret-change-me}"
export WEBHOOK_MAX_BYTES="${WEBHOOK_MAX_BYTES:-1048576}"

API_WAS_RUNNING=0
WORKER_WAS_RUNNING=0
if [ -n "$(docker compose ps -q api 2>/dev/null)" ]; then
	API_WAS_RUNNING=1
fi
if [ -n "$(docker compose ps -q worker 2>/dev/null)" ]; then
	WORKER_WAS_RUNNING=1
fi
if [ "$API_WAS_RUNNING" = "1" ] || [ "$WORKER_WAS_RUNNING" = "1" ]; then
	echo "stopping local api/worker containers to isolate e2e queue and port"
	docker compose stop api worker >/dev/null 2>&1 || true
fi

echo "starting dependencies"
docker compose up -d postgres rabbitmq s3mock

echo "waiting for postgres"
for _ in $(seq 1 30); do
	if docker compose exec -T postgres pg_isready -h 127.0.0.1 -U "$POSTGRES_USER" >/dev/null 2>&1; then
		break
	fi
	sleep 1
done
docker compose exec -T postgres pg_isready -h 127.0.0.1 -U "$POSTGRES_USER" >/dev/null

echo "waiting for rabbitmq"
for _ in $(seq 1 30); do
	if docker compose exec -T rabbitmq rabbitmq-diagnostics -q ping >/dev/null 2>&1; then
		break
	fi
	sleep 1
done
docker compose exec -T rabbitmq rabbitmq-diagnostics -q ping >/dev/null

echo "waiting for s3mock"
for _ in $(seq 1 30); do
	if curl -s -o /dev/null "http://localhost:${S3_HOST_PORT}/"; then
		break
	fi
	sleep 1
done

echo "recreating ${E2E_DB}"
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d postgres -c "DROP DATABASE IF EXISTS ${E2E_DB} WITH (FORCE)" >/dev/null
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d postgres -c "CREATE DATABASE ${E2E_DB}" >/dev/null

mkdir -p .e2e/bin
echo "building binaries"
go build -o .e2e/bin/migrate ./cmd/migrate
go build -o .e2e/bin/seed ./cmd/seed
go build -o .e2e/bin/api ./cmd/api
go build -o .e2e/bin/worker ./cmd/worker

./.e2e/bin/migrate up
./.e2e/bin/seed
# Seed harus idempotent; run kedua tidak boleh menggandakan data demo.
./.e2e/bin/seed

./.e2e/bin/api >e2e-api.log 2>&1 &
API_PID=$!
./.e2e/bin/worker >e2e-worker.log 2>&1 &
WORKER_PID=$!

cleanup() {
	status=$?
	kill "$API_PID" "$WORKER_PID" 2>/dev/null || true
	wait "$API_PID" "$WORKER_PID" 2>/dev/null || true
	if [ "$status" -ne 0 ]; then
		echo "--- api log ---"
		tail -n 100 e2e-api.log || true
		echo "--- worker log ---"
		tail -n 100 e2e-worker.log || true
		docker compose logs --no-color postgres rabbitmq s3mock >e2e-compose.log || true
	fi
	if [ "$API_WAS_RUNNING" = "1" ]; then
		docker compose start api >/dev/null 2>&1 || true
	fi
	if [ "$WORKER_WAS_RUNNING" = "1" ]; then
		docker compose start worker >/dev/null 2>&1 || true
	fi
	exit "$status"
}
trap cleanup EXIT

echo "waiting for api"
for _ in $(seq 1 60); do
	if curl -fsS "${E2E_BASE_URL}/readyz" >/dev/null 2>&1; then
		break
	fi
	sleep 1
done
curl -fsS "${E2E_BASE_URL}/readyz" >/dev/null

echo "running demo script against seeded API"
DEMO_BASE_URL="$E2E_BASE_URL" DEMO_PASSWORD="$SEED_PASSWORD" ./scripts/demo.sh

# Restart API agar in-memory login rate limiter bersih untuk test E2E yang
# melakukan login beberapa role.
kill "$API_PID" 2>/dev/null || true
wait "$API_PID" 2>/dev/null || true
./.e2e/bin/api >e2e-api.log 2>&1 &
API_PID=$!
for _ in $(seq 1 60); do
	if curl -fsS "${E2E_BASE_URL}/readyz" >/dev/null 2>&1; then
		break
	fi
	sleep 1
done
curl -fsS "${E2E_BASE_URL}/readyz" >/dev/null

echo "running e2e tests"
go test -tags=e2e ./test/e2e -count=1 -v

if [ "${E2E_STOP_DEPS:-0}" = "1" ]; then
	docker compose stop postgres rabbitmq s3mock
fi
