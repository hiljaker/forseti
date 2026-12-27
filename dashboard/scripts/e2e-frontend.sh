#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

if [ ! -f .env ]; then
	cp .env.example .env
fi
set -a
# shellcheck disable=SC1091
. ./.env
set +a

UI_E2E_DB="${UI_E2E_DB:-forsetti_ui_e2e}"
POSTGRES_PORT="${POSTGRES_PORT:-5432}"
RABBITMQ_PORT="${RABBITMQ_PORT:-5672}"
S3_HOST_PORT="${S3_HOST_PORT:-9000}"
API_PORT="${UI_E2E_API_PORT:-18080}"
WEB_PORT="${UI_E2E_WEB_PORT:-13000}"
POSTGRES_USER="${POSTGRES_USER:-forsetti}"
POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-forsetti}"
SEED_PASSWORD="${SEED_PASSWORD:-forsetti-demo}"
UI_DB_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@localhost:${POSTGRES_PORT}/${UI_E2E_DB}?sslmode=disable"
E2E_DIR="$ROOT/dashboard/.e2e"
BIN_DIR="$E2E_DIR/bin"
API_LOG="$E2E_DIR/api.log"
WEB_LOG="$E2E_DIR/web.log"
WEB_BUILD_LOG="$E2E_DIR/web-build.log"
API_PID=""
WEB_PID=""

cleanup() {
	status=$?
	kill "$API_PID" "$WEB_PID" 2>/dev/null || true
	wait "$API_PID" "$WEB_PID" 2>/dev/null || true
	if [ "$status" -ne 0 ]; then
		echo "--- api log ---"
		tail -n 80 "$API_LOG" 2>/dev/null || true
		echo "--- next log ---"
		tail -n 80 "$WEB_LOG" 2>/dev/null || true
		echo "--- next build log ---"
		tail -n 80 "$WEB_BUILD_LOG" 2>/dev/null || true
	fi
	if [ "${UI_E2E_STOP_DEPS:-0}" = "1" ]; then
		docker compose stop postgres rabbitmq s3mock >/dev/null 2>&1 || true
	fi
	exit "$status"
}
trap cleanup EXIT INT TERM

mkdir -p "$BIN_DIR"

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

echo "recreating ${UI_E2E_DB}"
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d postgres -c "DROP DATABASE IF EXISTS ${UI_E2E_DB} WITH (FORCE)" >/dev/null
docker compose exec -T postgres psql -U "$POSTGRES_USER" -d postgres -c "CREATE DATABASE ${UI_E2E_DB}" >/dev/null

echo "building backend binaries"
go build -o "$BIN_DIR/migrate" ./cmd/migrate
go build -o "$BIN_DIR/seed" ./cmd/seed
go build -o "$BIN_DIR/api" ./cmd/api

export APP_ENV="development"
export LOG_LEVEL="${LOG_LEVEL:-warn}"
export DATABASE_URL="$UI_DB_URL"
export MIGRATE_DATABASE_URL="$UI_DB_URL"
export RABBITMQ_URL="amqp://${RABBITMQ_DEFAULT_USER:-forsetti}:${RABBITMQ_DEFAULT_PASS:-forsetti}@localhost:${RABBITMQ_PORT}/"
export S3_ENDPOINT="http://localhost:${S3_HOST_PORT}"
export S3_BUCKET="${S3_BUCKET:-forsetti-raw}"
export S3_REGION="${S3_REGION:-us-east-1}"
export S3_ACCESS_KEY="${S3_ACCESS_KEY:-forsetti}"
export S3_SECRET_KEY="${S3_SECRET_KEY:-forsetti-secret}"
export WEBHOOK_SECRET_ALPHA="${WEBHOOK_SECRET_ALPHA:-dev-alpha-webhook-secret-change-me}"
export WEBHOOK_SECRET_BETA="${WEBHOOK_SECRET_BETA:-dev-beta-webhook-secret-change-me}"
export WEBHOOK_MAX_BYTES="${WEBHOOK_MAX_BYTES:-1048576}"
# Aktifkan Origin/CSRF check dengan origin dashboard lokal; proxy harus
# meneruskan Origin dari browser agar mutasi same-origin tetap lolos.
export ALLOWED_ORIGINS="http://localhost:${WEB_PORT}"
export SEED_PASSWORD

"$BIN_DIR/migrate" up >/dev/null
# UI E2E memakai fixture SQL sendiri; jangan campur dataset demo nus.
SEED_DEMO_DATA=false "$BIN_DIR/seed" >/dev/null

echo "applying UI fixture"
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$UI_E2E_DB" <"$ROOT/dashboard/e2e/fixtures.sql" >/dev/null

echo "starting api on port ${API_PORT}"
PORT="$API_PORT" "$BIN_DIR/api" >"$API_LOG" 2>&1 &
API_PID=$!
for _ in $(seq 1 60); do
	if curl -fsS "http://localhost:${API_PORT}/readyz" >/dev/null 2>&1; then
		break
	fi
	sleep 1
done
curl -fsS "http://localhost:${API_PORT}/readyz" >/dev/null

echo "building dashboard"
(
	cd "$ROOT/dashboard"
	API_INTERNAL_URL="http://localhost:${API_PORT}" npm run build >"$WEB_BUILD_LOG" 2>&1
)

echo "starting dashboard on port ${WEB_PORT}"
(
	cd "$ROOT/dashboard"
	exec env API_INTERNAL_URL="http://localhost:${API_PORT}" ./node_modules/.bin/next start -p "$WEB_PORT" >"$WEB_LOG" 2>&1
) &
WEB_PID=$!
for _ in $(seq 1 60); do
	if curl -fsS -o /dev/null "http://localhost:${WEB_PORT}/login"; then
		break
	fi
	sleep 1
done
curl -fsS -o /dev/null "http://localhost:${WEB_PORT}/login"

echo "checking dashboard security headers"
login_headers="$(curl -fsSI "http://localhost:${WEB_PORT}/login")"
for header in "x-content-type-options: nosniff" "x-frame-options: deny" "referrer-policy: no-referrer" "strict-transport-security: max-age=31536000" "x-robots-tag: noindex"; do
	if ! grep -qi "$header" <<<"$login_headers"; then
		echo "missing security header: $header" >&2
		exit 1
	fi
done

echo "running Playwright"
(
	cd "$ROOT/dashboard"
	PLAYWRIGHT_BASE_URL="http://localhost:${WEB_PORT}" npx playwright test "$@"
)
