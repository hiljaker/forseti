#!/bin/sh
set -eu

# Deploy stack home server. Dipanggil dari checkout repo di server:
#   /opt/stacks/forsetti/src/deploy/home-server/deploy.sh

STACK_DIR="${FORSETTI_STACK_DIR:-/opt/stacks/forsetti}"
SRC_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)

if [ ! -f "$STACK_DIR/.env" ]; then
	echo "deploy: $STACK_DIR/.env belum ada (salin dari deploy/home-server/app/.env.example)" >&2
	exit 1
fi

cd "$SRC_DIR"
git fetch --quiet origin main
git reset --quiet --hard origin/main

cd "$STACK_DIR"
cp "$SRC_DIR/deploy/home-server/app/compose.yaml" "$STACK_DIR/compose.yaml"

docker compose build
docker compose up -d --remove-orphans --wait --wait-timeout 180
docker image prune -f >/dev/null
docker compose ps
