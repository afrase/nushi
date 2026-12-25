#!/bin/bash
# Called by make test-go-ci with the same isolated Git config as make test-go.
set -euo pipefail
export LC_ALL=C
case "$RUNNER_OS" in
Linux)
    set -- -race ./...
    ;;
macOS)
    # Run whole packages so shared tests exercise the Darwin implementation too.
    # Compare build inputs to pick up build constraints as well as file suffixes.
    inputs() {
        go list -json=ImportPath,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles ./... |
            jq -r '.ImportPath as $p | (.GoFiles + .CgoFiles + .TestGoFiles + .XTestGoFiles)[]? | "\($p) \(.)"' |
            sort -u
    }
    inputs > "$RUNNER_TEMP/darwin-files"
    GOOS=linux CGO_ENABLED=1 inputs > "$RUNNER_TEMP/linux-files"
    # Runtime branches (Claude's /private/tmp and the sleep clock) and
    # integrations with the Mac's process tree and file watcher.
    packages=$(
        {
            comm -23 "$RUNNER_TEMP/darwin-files" "$RUNNER_TEMP/linux-files" | cut -d ' ' -f 1
            printf '%s\n' github.com/afrase/nushi/internal/{claude,features/schedule,agentproc,features/servers}
        } | sort -u
    )
    set --
    while IFS= read -r pkg; do
        if [[ -n "$pkg" ]]; then set -- "$@" "$pkg"; fi
    done <<< "$packages"
    ;;
*) echo "Unexpected runner: $RUNNER_OS" >&2; exit 1 ;;
esac

events="$RUNNER_TEMP/go-events.json"
times="$RUNNER_TEMP/go-test-times.tsv"
trap 'rm -f "$events"' EXIT
status=0
go test -timeout 5m -shuffle=on -json "$@" > "$events" || status=$?
# Keep build errors, failed package output (including shuffle seeds) and
# the usual one-line package results. Never upload the raw test output.
jq -r 'select(.Action == "fail" and .Test == null) | .Package' "$events" > "$RUNNER_TEMP/go-failed"
jq -jr --rawfile failed "$RUNNER_TEMP/go-failed" '
    select(.Action == "build-output" or (.Action == "output" and
        ((.Package as $p | $failed | split("\n") | index($p)) or
         (.Test == null and (.Output | test("^(ok[ \\t]|FAIL|\\?)")))))) | .Output' "$events"
jq -r 'select(.Test and (.Action == "pass" or .Action == "fail" or .Action == "skip")) |
    [.Elapsed, .Package, .Test, .Action] | @tsv' "$events" | sort -nr > "$times"
{
    echo
    echo '### Slowest Go tests'
    echo 'Elapsed seconds, package, test and result. Parent times include subtests. Parallel tests overlap.'
    echo
    awk -F '\t' '$3 !~ /\// && $4 != "skip" && ++n <= 25 {print "    " $0}' "$times"
} | tee -a "${GO_TEST_SUMMARY:-$GITHUB_STEP_SUMMARY}"
exit "$status"
