#!/bin/sh
# curl 8.3+ expands these variables internally, keeping the token out of argv.
set -eu
: "${MAILHELM_URL:?}" "${MAILHELM_API_KEY:?}" "${MAILHELM_FROM:?}" "${MAILHELM_TO:?}" "${MAILHELM_IDEMPOTENCY_KEY:?}"
exec curl --silent --show-error --fail-with-body --max-time 30 \
  --variable %MAILHELM_API_KEY --variable %MAILHELM_IDEMPOTENCY_KEY \
  --variable %MAILHELM_FROM --variable %MAILHELM_TO \
  --expand-header 'Authorization: Bearer {{MAILHELM_API_KEY}}' \
  --expand-header 'Idempotency-Key: {{MAILHELM_IDEMPOTENCY_KEY}}' \
  --header 'Content-Type: application/json' \
  --expand-data '{"from":"{{MAILHELM_FROM:json}}","to":["{{MAILHELM_TO:json}}"],"subject":"Hello","text":"MailHelm"}' \
  "${MAILHELM_URL%/}/api/v1/send"
