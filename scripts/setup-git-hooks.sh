#!/usr/bin/env sh
set -eu

root=$(git rev-parse --show-toplevel)
cd "$root"

if [ ! -d .githooks ]; then
  echo ".githooks directory not found" >&2
  exit 1
fi

chmod +x .githooks/*
git config --local core.hooksPath .githooks

echo "git hooks installed: .githooks"
