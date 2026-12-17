#!/usr/bin/env bash
# input validation contract regression (schemathesis + business-code hook)
#
# Prerequisite: a local Mosavi-Api-Service is already running (go run .), and uvx is needed (it ships with uv, so schemathesis needs no installation)
# Usage:
#   ./test/schemathesis/run.sh                     # full run (excluding user/terminate)
#   BASE_URL=http://127.0.0.1:2445 N=50 ./test/schemathesis/run.sh
#   ./test/schemathesis/run.sh --include-path /api/v1/feedback   # append filter arguments
#
# Reports are written to test/schemathesis/report/ (gitignored); failed cases can be replayed
# one at a time with `st replay <id>` from the output.
set -euo pipefail
cd "$(dirname "$0")"

BASE_URL="${BASE_URL:-http://127.0.0.1:2445}"
N="${N:-25}"
PUBKEY="$(printf 'a%.0s' $(seq 1 64))"

SCHEMATHESIS_HOOKS=st_hooks exec uvx schemathesis run \
  "$BASE_URL/swagger/api/v1/doc.json" \
  --url "$BASE_URL" \
  -H "pubkey: $PUBKEY" \
  -H "Timestamp: $(date +%s)" \
  --exclude-path /api/v1/user/terminate \
  -c not_a_server_error,business_code_contract \
  -m all -n "$N" --no-shrink \
  --report junit,ndjson --report-dir "${REPORT_DIR:-./report}" \
  "$@"
