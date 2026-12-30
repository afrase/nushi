#!/bin/sh
# What a change can affect, for CI's jobs to skip what it can't (ADR 0129):
# go=true when Go's jobs must run, app=true when the app's must, code=true
# when either, one per line for $GITHUB_OUTPUT. No change asks for a Mac:
# its checks run nightly and by hand (mac.yml).
#
#   tools/ci-changes.sh <event> <base> <head>
#   tools/ci-changes.sh --self-test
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

self_test() {
	failed=0
	check() { # <want> <path>...
		want=$1
		shift
		go=false app=false
		for path do select_path "$path"; done
		got="$go $app"
		if [ "$got" != "$want" ]; then
			echo "ci-changes: $*: got $got, want $want" >&2
			failed=1
		fi
	}
	check "false false" ""
	check "false false" "docs/adr/0129-x.md"
	check "false false" "README.md"
	check "false false" "site/index.html"
	check "false false" "site/style.css" "docs/images/chat.png"
	check "true true" "site/index.html" "Makefile"
	check "true true" "sites/x"
	check "false false" "AGENTS.md" "CLAUDE.md" "LICENSE"
	check "true false" "internal/git/git.go"
	check "true false" "internal/claude/claude.go" "internal/claude/meta.go" "internal/features/chats/agent.go"
	check "true false" "cmd/nushid/main.go"
	check "true false" "cmd/nushi-relay/main.go"
	check "true false" "cmd/nushid/shell_linux.go"
	check "true false" "internal/keychain/keychain_windows_test.go"
	check "true false" "internal/keychain/keychain_darwin.go"
	check "true false" "internal/features/servers/testdata/input.json"
	check "true false" "go.mod"
	check "true false" "go.sum"
	check "true false" ".golangci.yml"
	check "true false" "relay/relay.go" "docs/remote.md"
	check "true false" "noiseconn/noiseconn.go"
	check "true true" "noiseconn/testdata/vectors.json"
	check "true true" "internal/e2e/testdata/agents.json"
	check "true true" "internal/e2e/testdata/agents.json" "internal/knownagents/knownagents.go"
	check "true true" "internal/filewatch/testdata/artifacts.json"
	check "true true" "internal/textfind/testdata/fold_vectors.json"
	check "true false" "internal/e2e/testdata/other.json"
	check "false true" "app/README.md"
	check "false true" "app/lib/chat_view.dart"
	check "false true" "app/lib/browser/browser_page_macos.dart"
	check "false true" "app/test/timings.tsv"
	check "false true" "app/test/goldens/linux/panel.png"
	check "false true" "app/test/goldens/panel.png"
	check "false true" "app/fonts/example.ttf"
	check "false true" "app/linux/runner/window.cc"
	check "false true" "app/windows/runner/web_views.cpp"
	check "false true" "app/windows/runner/CMakeLists.txt"
	check "false true" "app/pubspec.yaml"
	check "false true" "pubspec.lock"
	check "false true" "pubspec.yaml"
	check "false true" "analysis_options.yaml"
	check "false true" "packages/markdown/pubspec.yaml"
	check "false true" "packages/noise/lib/noise.dart"
	check "true true" "app/macos/Runner/Placement.swift"
	check "true true" "app/macos/Runner.xcodeproj/project.pbxproj"
	check "true true" ".github/workflows/ci.yml"
	check "true true" "Makefile"
	check "true true" "tools/test-shards/main.go"
	check "true true" "tools/stress/plan.go"
	check "true true" "tools/ci-go.sh"
	check "true true" "tools/sign-app.sh"
	check "true true" "tools/package-linux.sh"
	check "true true" "tools/windows-installer-smoke.ps1"
	check "true true" "proto/nushi/v1/nushi.proto"
	check "true true" "buf.yaml"
	check "true true" "packaging/homebrew/nushi.rb"
	check "true true" "somewhere/new"
	check "true true" "internal/x.go" "app/lib/x.dart"
	[ "$failed" = 0 ] || return 1
	diff_tests
	echo "ci-changes: self-test ok"
}

# Exercise real pushes and a diverged PR. Keep this independent of the
# history (and depth) of the checkout running --self-test.
diff_tests() (
	set -e
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
	unset GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT GIT_TEMPLATE_DIR
	export HOME="$tmp" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
	cd "$tmp"
	git init -q
	git config user.name Test
	git config user.email test@example.invalid
	commit() {
		git add -A
		git commit -qm sample
	}
	# The whole output, so a job can't come to depend on a line nobody tests.
	expect() {
		want=$1
		shift
		got=$(main "$@" 2>/dev/null)
		got=$(printf '%s' "$got" | tr '\n' ' ')
		if [ "$got" != "$want" ]; then
			echo "ci-changes: $*: got $got, want $want" >&2
			exit 1
		fi
	}
	all='go=true app=true code=true'
	none='go=false app=false code=false'
	go_only='go=true app=false code=true'
	app_only='go=false app=true code=true'
	mkdir -p docs internal/claude internal/features/chats internal/e2e app/macos app/test
	for file in docs/chats.md internal/claude/claude.go internal/features/chats/agent.go internal/e2e/chat_test.go; do
		echo old >"$file"
	done
	touch app/test/chat_test.dart
	commit
	git branch start
	touch Makefile
	commit
	git branch target
	git checkout -q -b view start
	touch "app/test/view[\$(touch unexpected)]_test.dart"
	commit
	# A PR is judged from its merge base, not by what its target gained.
	expect "$app_only" pull_request target HEAD
	[ ! -e unexpected ]
	# Go that also has tests on the Mac, with its docs.
	git checkout -q -b go start
	for file in docs/chats.md internal/claude/claude.go internal/features/chats/agent.go internal/e2e/chat_test.go; do
		echo new >"$file"
	done
	touch internal/claude/limit_test.go internal/features/chats/ended.go
	commit
	expect "$go_only" pull_request target HEAD
	echo newer >docs/chats.md
	commit
	expect "$none" push HEAD~ HEAD
	# A rewritten branch, though only docs differ.
	old=$(git rev-parse HEAD)
	echo newest >docs/chats.md
	git commit -qa --amend -m sample
	expect "$all" push "$old" HEAD
	touch internal/claude/edge_darwin.go
	commit
	expect "$go_only" push HEAD~ HEAD
	git rm -q internal/claude/edge_darwin.go
	commit
	expect "$go_only" push HEAD~ HEAD
	touch app/macos/Edge.swift
	commit
	expect "$all" push HEAD~ HEAD
	# A rename counts at both paths, so Go moved to docs is still Go.
	git mv internal/claude/claude.go docs/claude.md
	commit
	expect "$go_only" push HEAD~ HEAD
	ln -s missing app/test/link_test.dart
	commit
	expect "$all" push HEAD~ HEAD
	git rm -q app/test/link_test.dart
	commit
	expect "$all" push HEAD~ HEAD
	touch "app/test/a
b.dart"
	commit
	expect "$all" push HEAD~ HEAD
	expect "$all" workflow_dispatch a b
	expect "$all" release a b
	expect "$all" push 0000000000000000000000000000000000000000 HEAD
	expect "$all" push '' HEAD
	expect "$all" push deadbeefdeadbeef HEAD
	expect "$all" pull_request deadbeefdeadbeef HEAD
	expect "$all" push HEAD HEAD
)

if [ "${1-}" = --self-test ]; then
	set -e
	self_test
	exit
fi
[ $# = 3 ] || {
	echo "usage: tools/ci-changes.sh <event> <base> <head> | --self-test" >&2
	exit 2
}
main "$@"
