#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${DEMO_BASE_URL:-http://localhost:8080}"
PASSWORD="${DEMO_PASSWORD:-forsetti-demo}"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

require_command() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "$1 is required" >&2
		exit 1
	fi
}
require_command curl
require_command jq

login() {
	local cookie_file="$1"
	local email="$2"
	curl -fsS -c "$cookie_file" \
		-H 'Content-Type: application/json' \
		-d "{\"organization_slug\":\"nus\",\"email\":\"${email}\",\"password\":\"${PASSWORD}\"}" \
		"${BASE_URL}/v1/auth/login" >/dev/null
}

status_of() {
	local cookie_file="$1"
	local method="$2"
	local path="$3"
	shift 3
	curl -sS -o /dev/null -w '%{http_code}' -b "$cookie_file" -X "$method" "$@" "${BASE_URL}${path}"
}

echo "== health =="
curl -fsS "${BASE_URL}/healthz" | jq .
curl -fsS "${BASE_URL}/readyz" | jq .

login "$WORK_DIR/analyst.cookies" "analyst@example.test"
login "$WORK_DIR/supervisor.cookies" "supervisor@example.test"
login "$WORK_DIR/admin.cookies" "admin@example.test"

echo "== dashboard summary =="
summary="$(curl -fsS -b "$WORK_DIR/analyst.cookies" "${BASE_URL}/v1/reports/summary")"
echo "$summary" | jq '{expected_minor, matched_minor, pending_minor, match_rate, exception_count, bank_awaiting_minor}'
expected_minor="$(jq -r '.expected_minor' <<<"$summary")"
matched_minor="$(jq -r '.matched_minor' <<<"$summary")"
exception_count="$(jq -r '.exception_count' <<<"$summary")"
if [ "${expected_minor:-0}" -le 0 ] || [ "${matched_minor:-0}" -le 0 ] || [ "${exception_count:-0}" -le 0 ]; then
	echo "demo data belum lengkap; jalankan make migrate-up dan make seed-demo terlebih dahulu" >&2
	exit 1
fi

echo "== exception queue =="
exceptions="$(curl -fsS -b "$WORK_DIR/analyst.cookies" "${BASE_URL}/v1/exceptions?status=open&limit=10")"
exception_total="$(jq '.data | length' <<<"$exceptions")"
if [ "$exception_total" -le 0 ]; then
	echo "tidak ada exception terbuka pada seed demo" >&2
	exit 1
fi
exception_id="$(jq -r '.data[0].id' <<<"$exceptions")"
curl -fsS -b "$WORK_DIR/analyst.cookies" "${BASE_URL}/v1/exceptions/${exception_id}" |
	jq '{id, layer, type, severity, status, amount_minor, currency}'

echo "== reconciliation runs =="
runs="$(curl -fsS -b "$WORK_DIR/analyst.cookies" "${BASE_URL}/v1/reconciliation-runs?limit=5")"
jq '{count: (.data | length), latest: (.data[0] | {id, layer, status, match_rate, exception_count})}' <<<"$runs"

echo "== bank report =="
curl -fsS -b "$WORK_DIR/analyst.cookies" "${BASE_URL}/v1/reports/bank-status" |
	jq '{total_accounts, accounts: [.bank_accounts[] | {bank_name, bank_credit_minor, net_bank_credit_minor}]}'

echo "== RBAC checks =="
analyst_approvals="$(status_of "$WORK_DIR/analyst.cookies" GET "/v1/approvals")"
if [ "$analyst_approvals" != "403" ]; then
	echo "analyst GET /v1/approvals status = ${analyst_approvals}, want 403" >&2
	exit 1
fi
analyst_join_requests="$(status_of "$WORK_DIR/analyst.cookies" GET "/v1/join-requests")"
if [ "$analyst_join_requests" != "403" ]; then
	echo "analyst GET /v1/join-requests status = ${analyst_join_requests}, want 403" >&2
	exit 1
fi
admin_join_requests="$(status_of "$WORK_DIR/admin.cookies" GET "/v1/join-requests")"
if [ "$admin_join_requests" != "200" ]; then
	echo "admin GET /v1/join-requests status = ${admin_join_requests}, want 200" >&2
	exit 1
fi
supervisor_approvals="$(status_of "$WORK_DIR/supervisor.cookies" GET "/v1/approvals")"
if [ "$supervisor_approvals" != "200" ]; then
	echo "supervisor GET /v1/approvals status = ${supervisor_approvals}, want 200" >&2
	exit 1
fi
echo "analyst approvals=403 analyst join-requests=403 admin join-requests=200 supervisor approvals=200"

echo "demo OK"
