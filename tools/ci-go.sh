#!/bin/bash
# Called by make test-go-ci with the same isolated Git config as make test-go.
# make lint-darwin takes its folders from --darwin-lint, after --self-test.
set -euo pipefail
export LC_ALL=C

# Compare build inputs to pick up build constraints as well as file suffixes.
inputs() {
    go list -json=ImportPath,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles ./... |
        jq -r '(.ImportPath | sub("^github.com/afrase/nushi"; ".")) as $p |
            (.GoFiles + .CgoFiles + .TestGoFiles + .XTestGoFiles)[]? | "\($p) \(.)"' |
        sort -u
}

# Write the files only Darwin builds to $1/darwin-only.
darwin_only() {
    GOOS=darwin CGO_ENABLED=1 inputs > "$1/darwin"
    GOOS=linux CGO_ENABLED=1 inputs > "$1/linux"
    comm -23 "$1/darwin" "$1/linux" > "$1/darwin-only"
}

# Linux has no Mac SDK, so it can't lint keychain's cgo for Darwin, nor
# nushid, which imports it. make lint-go checks both on a Mac.
needs_mac='^\./(cmd/nushid|internal/keychain) '

darwin_lint() {
    dir=$(mktemp -d)
    trap 'rm -rf "$dir"' EXIT
    export GOARCH=arm64
    darwin_only "$dir"
    # Without cgo a file that needs it is left out, not reported.
    GOOS=darwin CGO_ENABLED=0 inputs > "$dir/no-cgo"
    unseen=$(comm -23 "$dir/darwin" "$dir/no-cgo" | sed -E "\\#$needs_mac#d")
    folders=$(sed -E "\\#$needs_mac#d; s/ .*//" "$dir/darwin-only" | sort -u)
    if [[ -n "$unseen" ]]; then
        printf 'ci-go: lint-darwin would skip these cgo files. Add their folders to needs_mac:\n%s\n' "$unseen" >&2
        exit 1
    fi
    # golangci-lint without folders would lint everything.
    if [[ -z "$folders" ]]; then echo 'ci-go: no Darwin-only files found' >&2; exit 1; fi
    echo "$folders"
}

self_test() {
    script="$PWD/tools/ci-go.sh"
    dir=$(mktemp -d)
    trap 'rm -rf "$dir"' EXIT
    cd "$dir"
    export GOWORK=off GOFLAGS=
    file() { # <path> [<line before the package clause>] [<line after it>]
        mkdir -p "${1%/*}"
        printf '%s\n\npackage sample\n\n%s\n' "${2-}" "${3-}" > "$1"
    }
    printf 'module github.com/afrase/nushi\n\ngo 1.26\n' > go.mod
    file internal/plain/plain.go
    file internal/port/port.go
    file internal/port/port_linux.go
    file internal/suffix/edge_darwin.go
    file internal/tag/edge.go '//go:build !linux && !windows'
    file internal/tested/tested.go
    file internal/tested/edge_darwin_test.go
    file internal/keychain/keychain_darwin.go '' 'import "C"'
    file cmd/nushid/edge_darwin.go
    want=$'./internal/suffix\n./internal/tag\n./internal/tested'
    got=$("$script" --darwin-lint)
    if [[ "$got" != "$want" ]]; then
        printf 'ci-go: got\n%s\nwant\n%s\n' "$got" "$want" >&2
        exit 1
    fi
    file internal/later/later.go
    file internal/later/edge_darwin.go '' 'import "C"'
    if got=$("$script" --darwin-lint 2>&1) || [[ "$got" != *"./internal/later edge_darwin.go"* ]]; then
        printf 'ci-go: a new cgo file was not reported:\n%s\n' "$got" >&2
        exit 1
    fi
    echo 'ci-go: self-test ok'
}

case "${1-}" in
--darwin-lint) darwin_lint; exit ;;
--self-test) self_test; exit ;;
esac

case "$RUNNER_OS" in
Linux)
    set -- -race ./...
    ;;
macOS)
    # Run whole packages so shared tests exercise the Darwin implementation too.
    darwin_only "$RUNNER_TEMP"
    # The last four need a Mac without a Darwin file: /private/tmp, the sleep
    # clock, the process tree and the file watcher.
    packages=$(
        {
            cut -d ' ' -f 1 "$RUNNER_TEMP/darwin-only"
            printf './internal/%s\n' claude features/schedule agentproc features/servers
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
