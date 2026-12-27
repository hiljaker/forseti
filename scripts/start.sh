#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

require_command() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "$1 is required" >&2
		exit 1
	fi
}

port_busy() {
	lsof -nP -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
}

pick_port() {
	local start="$1"
	local exclude="${2:-}"
	local port="$start"
	local limit=$((start + 50))
	while [ "$port" -lt "$limit" ]; do
		if [ "$port" != "$exclude" ] && ! port_busy "$port"; then
			printf '%s\n' "$port"
			return 0
		fi
		port=$((port + 1))
	done
	return 1
}

for cmd in docker go npm curl lsof; do
	require_command "$cmd"
done
if ! docker compose version >/dev/null 2>&1; then
	echo "docker compose plugin is required" >&2
	exit 1
fi

if [ ! -f .env ]; then
	cp .env.example .env
	echo "created .env from .env.example"
fi

set -a
# shellcheck disable=SC1091
. ./.env
set +a

API_PORT_BASE="${API_PORT:-${PORT:-8080}}"
DASHBOARD_PORT_BASE="${DASHBOARD_PORT:-3000}"
if ! API_PORT="$(pick_port "$API_PORT_BASE")"; then
	echo "no free port for API starting at $API_PORT_BASE" >&2
	exit 1
fi
if ! DASHBOARD_PORT="$(pick_port "$DASHBOARD_PORT_BASE" "$API_PORT")"; then
	echo "no free port for dashboard starting at $DASHBOARD_PORT_BASE" >&2
	exit 1
fi
if [ "$API_PORT" != "$API_PORT_BASE" ]; then
	echo "API port $API_PORT_BASE is in use; using $API_PORT"
fi
if [ "$DASHBOARD_PORT" != "$DASHBOARD_PORT_BASE" ]; then
	echo "dashboard port $DASHBOARD_PORT_BASE is in use; using $DASHBOARD_PORT"
fi

API_URL="${API_URL:-http://localhost:${API_PORT}}"
DASHBOARD_URL="${DASHBOARD_URL:-http://localhost:${DASHBOARD_PORT}}"
DEPENDENCIES=(postgres rabbitmq s3mock otel-collector)

api_pid=""
worker_pid=""
dashboard_pid=""

cleanup() {
	trap - EXIT INT TERM
	echo
	echo "== stopping Forsetti =="
	for pid in "$dashboard_pid" "$api_pid" "$worker_pid"; do
		if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
			kill "$pid" 2>/dev/null || true
		fi
	done
	wait 2>/dev/null || true
	docker compose stop "${DEPENDENCIES[@]}" >/dev/null 2>&1 || true
	echo "stopped"
}
trap cleanup EXIT
trap 'cleanup; exit 0' INT TERM

echo "== build =="
mkdir -p bin
go build -o bin/ ./cmd/api ./cmd/worker ./cmd/migrate ./cmd/seed

echo "== start dependencies =="
docker compose up -d --wait "${DEPENDENCIES[@]}"

echo "== migrate =="
./bin/migrate up

echo "== seed demo =="
./bin/seed

echo "== start API and worker =="
./bin/worker &
worker_pid=$!
API_ALLOWED_ORIGINS="${ALLOWED_ORIGINS:-}"
if [ -n "$API_ALLOWED_ORIGINS" ]; then
	API_ALLOWED_ORIGINS="${API_ALLOWED_ORIGINS},http://localhost:${DASHBOARD_PORT}"
fi
PORT="$API_PORT" ALLOWED_ORIGINS="$API_ALLOWED_ORIGINS" ./bin/api &
api_pid=$!

if [ ! -d dashboard/node_modules ]; then
	echo "== install dashboard dependencies =="
	(cd dashboard && npm ci)
fi

echo "== start dashboard =="
(cd dashboard && API_INTERNAL_URL="$API_URL" PORT="$DASHBOARD_PORT" exec ./node_modules/.bin/next dev -p "$DASHBOARD_PORT") &
dashboard_pid=$!

for _ in {1..60}; do
	if ! kill -0 "$api_pid" 2>/dev/null; then
		echo "API exited before becoming ready" >&2
		exit 1
	fi
	if curl -fsS "${API_URL}/readyz" >/dev/null 2>&1; then
		break
	fi
	sleep 1
done
if ! curl -fsS "${API_URL}/readyz" >/dev/null 2>&1; then
	echo "API not ready at ${API_URL}/readyz" >&2
	exit 1
fi

for _ in {1..60}; do
	if ! kill -0 "$dashboard_pid" 2>/dev/null; then
		echo "dashboard exited before becoming ready" >&2
		exit 1
	fi
	if curl -fsS -o /dev/null "${DASHBOARD_URL}/login" 2>/dev/null; then
		break
	fi
	sleep 1
done
if ! curl -fsS -o /dev/null "${DASHBOARD_URL}/login" 2>/dev/null; then
	echo "dashboard not ready at ${DASHBOARD_URL}/login" >&2
	exit 1
fi

echo
echo "Forsetti is running:"
echo "  API        ${API_URL}"
echo "  Dashboard  ${DASHBOARD_URL}/login"
echo "  Demo login analyst@example.test / ${SEED_PASSWORD:-forsetti-demo} (organization: nus)"
echo "Press Ctrl-C to stop."
echo

while kill -0 "$api_pid" 2>/dev/null && kill -0 "$worker_pid" 2>/dev/null && kill -0 "$dashboard_pid" 2>/dev/null; do
	sleep 1
done

echo "one of the processes stopped unexpectedly" >&2
exit 1
