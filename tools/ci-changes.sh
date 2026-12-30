#!/bin/sh
# What a change can affect, for CI's jobs to skip what it can't (ADR 0129):
# go=true when Go's jobs must run, app=true when the app's must, code=true
# when either, one per line for $GITHUB_OUTPUT. No change asks for a Mac:
# its checks run nightly and by hand (mac.yml).
#
#   tools/ci-changes.sh <event> <base> <head>
#
# A pull request's change is its whole branch (from its merge base with the
# base), a push's what it pushed (before..after). Anything else runs
# everything: another event (a run by hand), a push that made its branch
# or rewrote it, no change at all, or any error.
set -u

# A blobless checkout has no old versions of files. Names and modes are
# enough here: never fetch the rest.
export GIT_NO_LAZY_FETCH=1

# Go fixtures the app reads select both. So do CI, packaging, the Makefile,
# tools, protos and anything we don't recognise. app/macos counts as Go too.
select_path() {
	case $1 in
	"" | docs/* | site/* | LICENSE) return ;;
	*/*) ;;
	*.md) return ;;
	esac
	case $1 in
	noiseconn/testdata/* | internal/e2e/testdata/agents.json | \
	internal/filewatch/testdata/artifacts.json | internal/textfind/testdata/*) go=true app=true ;;
	cmd/* | internal/* | relay/* | noiseconn/* | go.mod | go.sum | .golangci.yml) go=true ;;
	app/macos/*) go=true app=true ;;
	app/* | packages/* | pubspec.yaml | pubspec.lock | analysis_options.yaml) app=true ;;
	*) go=true app=true ;;
	esac
}

# say prints the outputs for go and app.
say() {
	echo "go=$1"
	echo "app=$2"
	if [ "$1" = true ] || [ "$2" = true ]; then echo "code=true"; else echo "code=false"; fi
}

# everything is the safe answer, with why on stderr (the job's log).
everything() {
	echo "ci-changes: everything runs: $1" >&2
	say true true
	exit 0
}

main() {
	event=$1 base=$2 head=$3
	case $event in
	push | pull_request) ;;
	*) everything "event $event" ;;
	esac
	case $base in
	"" | *[!0]*) ;;
	*) everything "a new branch" ;;
	esac
	[ -n "$base" ] || everything "no base"
	if [ "$event" = pull_request ]; then
		base=$(git merge-base -- "$base" "$head") || everything "no merge base"
	else
		git merge-base --is-ancestor -- "$base" "$head" || everything "not a fast-forward"
	fi
	# Modes and names only. A rename counts at both paths. Git quotes
	# unusual names (including tabs and newlines); don't try to decode them.
	changes=$(git diff --no-ext-diff --no-renames --raw --no-abbrev --end-of-options "$base" "$head" --) || everything "no diff from $base"
	[ -n "$changes" ] || everything "no change"
	echo "ci-changes: $(printf '%s\n' "$changes" | wc -l | tr -d ' ') paths from $(printf %.12s "$base") to $(printf %.12s "$head")" >&2
	go=false app=false
	while IFS="	" read -r entry path; do
		# Raw modes must be regular (100...) or absent (000...), never links.
		case $entry in
		:[01]00???\ [01]00???\ *\ [AMD]) ;;
		*) everything "non-regular file or unexpected diff" ;;
		esac
		case $path in '' | \"*) everything "unusual path" ;; esac
		select_path "$path"
	done <<EOF
$changes
EOF
	say "$go" "$app"
}

[ $# = 3 ] || {
	echo "usage: tools/ci-changes.sh <event> <base> <head>" >&2
	exit 2
}
main "$@"
