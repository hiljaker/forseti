#!/usr/bin/env bash
set -euo pipefail

check() {
	local pkg="$1"
	local min="$2"
	local profile
	profile="$(mktemp)"
	trap 'rm -f "$profile"' RETURN
	go test -coverprofile="$profile" "$pkg" >/dev/null
	local total
	total="$(go tool cover -func="$profile" | awk '/^total:/ {gsub("%", "", $3); print $3}')"
	awk -v pkg="$pkg" -v cov="$total" -v min="$min" 'BEGIN {
		printf "%s coverage %.1f%% (minimum %.0f%%)\n", pkg, cov, min
		if (cov + 0 < min + 0) {
			printf "coverage below minimum for %s\n", pkg > "/dev/stderr"
			exit 1
		}
	}'
}

check ./internal/domain 85
check ./internal/settlement 80
check ./internal/reserve 80
