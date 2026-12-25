#!/bin/bash
# One row in the macOS Go job's summary. Lint and tests run concurrently,
# so write each row in one call and return the command's own status.
set -eu
case "$1 $2" in
  'go run') label=go-rules ;;
  'bin/govulncheck -C') label='govulncheck (lint tools)' ;;
  'bin/govulncheck ./...') label='govulncheck (daemon)' ;;
  *) label="${1##*/} $2" ;;
esac
SECONDS=0
status=0
"$@" || status=$?
printf '| %s | %ds | %d |\n' "$label" "$SECONDS" "$status" >> "$GITHUB_STEP_SUMMARY"
exit "$status"
