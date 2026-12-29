#!/bin/sh
# What a change can affect, for CI's jobs to skip what it can't (ADR 0129):
# go=true when Go's jobs must run, app=true when the app's must, code=true
# when either, mac=true for the combined Mac job, one per line for
# $GITHUB_OUTPUT. Run at the root of CI's checkout (the merge for a PR).
#
#   tools/ci-changes.sh <event> <base> <head>
#   tools/ci-changes.sh --self-test
#   tools/ci-changes.sh --mac-runtime  (package folders for ci-go.sh)
#
# A pull request's change is its whole branch (from its merge base with the
# base), a push's what it pushed (before..after). Anything else runs
# everything: another event (the release's call, a run by hand), a push
# that made its branch or rewrote it, no change at all, or any error.
set -u

# A blobless checkout has the index's blobs, not the previous versions.
export GIT_NO_LAZY_FETCH=1
# Match whole lines in the lists of files and packages below.
nl='
'

# Also used by ci-go.sh. These need Mac tests even without a Darwin file:
# /private/tmp, the sleep clock, the process tree and the file watcher.
mac_runtime() {
	printf '%s\n' internal/claude internal/features/schedule internal/agentproc internal/features/servers
}

# Search the index, not files opened by path: never follow a symlink or
# read an old blob. A missing blob can print an error with status 0 or 1
# (matches or no matches). Send names to the caller on fd 3, and check
# that stderr was empty as well as checking the status.
matches() {
	errors=$(git grep --cached --no-textconv -l "$@" 2>&1 >&3 || [ "$?" = 1 ]) || return 1
	[ -z "$errors" ]
} 3>&1

# Approximate ci-go.sh's Darwin vs Linux inputs without setting up Go or
# loading any dependencies. Select whole packages for native files, build
# constraints and cgo. Also catch new runtime branches in changed files.
mac_inputs() {
	native=$(git ls-files -- '*_darwin*.go' '*.[chmsCS]' '*.cc' '*.cpp' '*.mm') || return 1
	tagged=$(matches -E -e '^[[:space:]]*//(go:build|[[:space:]]*\+build).*(darwin|!.*linux|cgo)' \
		-e '#cgo|^[[:space:]]*(import[[:space:](]+)?"C"' -e "\`C\`" -- '*.go') || return 1
	packages=$(printf '%s\n' "$native" "$tagged" | sed -n 's|/[^/]*$||p') || return 1
	packages="${nl}$(mac_runtime)${nl}${packages}${nl}"
	# Simple OS tags can disambiguate unsuffixed files in a mixed package.
	other=$(matches -E '^//go:build[[:space:]]+(linux|windows)[[:space:]]*$' -- '*.go') || return 1
	runtime=$(matches -F --all-match -e 'GOOS' -e '"darwin' -- '*.go') || return 1
	# Same test markers as tools/test-shards, including newly added files.
	tests=$(matches -F -e 'matchesGoldenFile(' -e 'Platform.isMacOS' -e '/System/Library/' -- 'app/test/*_test.dart') || return 1
	mac_files="${nl}${runtime}${nl}${tests}${nl}"
}

# Mark the Mac for changes to a Mac package's shared code, tests or
# fixtures. An explicitly Linux or Windows file never builds on Darwin.
go_path() {
	stem=${1%.*}
	stem=${stem%_test}
	case $stem in *_amd64 | *_arm64) stem=${stem%_*} ;; esac
	case $stem in
	*_linux | *_windows) return ;;
	*_darwin) mac=true; return ;;
	esac
	case $nl$other$nl in *"$nl$1$nl"*) return ;; esac
	case $1 in
	*/testdata/*) dir=${1%%/testdata/*} ;;
	*) dir=${1%/*} ;;
	esac
	case $packages in *"$nl$dir$nl"*) mac=true ;; esac
	case $mac_files in *"$nl$1$nl"*) mac=true ;; esac
	# A deletion (including a rename) can remove the only constraint.
	case $2:$1 in D:*.go | D:*.[chmsCS] | D:*.cc | D:*.cpp | D:*.mm) mac=true ;; esac
}

# The native edge (tools/native-edge), plugins, bundle assets and shared
# golden/font setup need a Mac. Ordinary widget changes and Linux's own
# baselines have Linux comparisons. A removed test's markers are unknown.
app_path() {
	case $1 in
	app/linux/* | app/windows/* | app/test/goldens/linux/* | app/test/web/*) return ;;
	*_linux.dart | *_windows.dart | *_linux_test.dart | *_windows_test.dart) return ;;
	*/pubspec.yaml | */pubspec.lock | */pubspec_overrides.yaml | app/.metadata | app/assets/* | app/fonts/*) mac=true ;;
	*/macos/* | *.swift | *_macos.dart | *_macos_test.dart | app/lib/main.dart | app/lib/native/*) mac=true ;;
	app/test/goldens/* | app/test/flutter_test_config.dart | app/test/golden_*.dart | app/test/render_fonts.dart) mac=true ;;
	# loadFonts, the viewport, and the measurement the Apple emoji test checks.
	app/test/fake_daemon.dart | app/test/harness.dart | app/test/tile_mark_test.dart | \
	app/lib/projects/tile_mark.dart | app/lib/projects/project_tile.dart) mac=true ;;
	app/test/*_test.dart)
		case $mac_files in *"$nl$1$nl"*) mac=true ;; esac
		if [ "$2" = D ]; then mac=true; fi
		;;
	esac
}

# Keep go and app independent of mac. Go fixtures the app reads still
# select both. Only exempt known non-Mac tools; CI, packaging, the Makefile
# and anything we don't recognise select all jobs.
select_path() {
	case $1 in
	"" | docs/* | site/* | LICENSE) return ;;
	*/*) ;;
	*.md) return ;;
	esac
	case $1 in
	noiseconn/testdata/* | internal/e2e/testdata/agents.json | \
	internal/filewatch/testdata/artifacts.json | internal/textfind/testdata/*) go=true app=true ;;
	cmd/* | internal/* | relay/* | noiseconn/*) go=true; go_path "$@" ;;
	go.mod | go.sum | .golangci.yml) go=true mac=true ;;
	app/macos/*) go=true app=true mac=true ;;
	pubspec.yaml | pubspec.lock) app=true mac=true ;;
	app/* | packages/* | analysis_options.yaml) app=true; app_path "$@" ;;
	proto/* | buf.yaml | buf.gen.yaml) go=true app=true ;;
	tools/linux-channels.sh | tools/linux-smoke.sh | tools/package-linux.sh | \
	tools/package-windows.sh | tools/windows-installer-smoke.ps1) go=true app=true ;;
	tools/check/* | tools/claude-record/* | tools/dartcheck/* | tools/design-check/* | tools/fakemodel/* | tools/flutter-ui/* | \
	tools/golden-diff/* | tools/native-edge/* | tools/settings-list/* | tools/stress/* | tools/twins/* | tools/webbuild/*)
		go=true app=true
		go_path "$@"
		;;
	*) go=true app=true mac=true ;;
	esac
}

# say prints the outputs for go, app and mac.
say() {
	echo "go=$1"
	echo "app=$2"
	if [ "$1" = true ] || [ "$2" = true ]; then echo "code=true"; else echo "code=false"; fi
	echo "mac=$3"
}

# everything is the safe answer, with why on stderr (the job's log).
everything() {
	echo "ci-changes: everything runs: $1" >&2
	say true true true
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
	mac_inputs || everything "cannot identify Mac inputs"
	go=false app=false mac=false
	while IFS="	" read -r entry path; do
		# Raw modes must be regular (100...) or absent (000...), never links.
		case $entry in
		:[01]00???\ [01]00???\ *\ [AMD]) ;;
		*) everything "non-regular file or unexpected diff" ;;
		esac
		case $path in '' | \"*) everything "unusual path" ;; esac
		select_path "$path" "${entry##* }"
	done <<EOF
$changes
EOF
	say "$go" "$app" "$mac"
}

self_test() {
	mac_inputs || return 1
	failed=0
	check() { # <want> <path>...
		want=$1
		shift
		go=false app=false mac=false
		for path do select_path "$path" M; done
		got="$go $app $mac"
		if [ "$got" != "$want" ]; then
			echo "ci-changes: $*: got $got, want $want" >&2
			failed=1
		fi
	}
	check "false false false" "docs/adr/0129-x.md"
	check "false false false" "README.md"
	check "false false false" "site/index.html"
	check "false false false" "site/style.css" "docs/images/chat.png"
	check "true true true" "site/index.html" "Makefile"
	check "true true true" "sites/x"
	check "false false false" "AGENTS.md" "CLAUDE.md" "LICENSE"
	check "false true false" "app/README.md"
	check "true false false" "internal/git/git.go"
	check "true false true" "cmd/nushid/main.go"
	check "true false false" "cmd/nushi-relay/main.go"
	check "true false false" "cmd/nushid/shell_linux.go"
	check "true false false" "internal/keychain/keychain_windows_test.go"
	check "true false false" "internal/keychain/secret_linux_arm64_test.go"
	check "true false true" "internal/keychain/keychain.go"
	check "true false true" "internal/new/extra_darwin_arm64_test.go"
	check "true false true" "internal/features/terminals/command.go"
	check "true false true" "internal/claude/main_test.go"
	check "true false true" "internal/agentproc/pipe_unix_test.go"
	check "true false true" "internal/features/schedule/schedule.go"
	check "true false true" "internal/features/servers/testdata/input.json"
	check "true false true" "internal/browser/browser.go"
	check "true false true" "go.mod"
	check "true false true" "go.sum"
	check "true false true" ".golangci.yml"
	check "true false false" "relay/relay.go" "docs/remote.md"
	check "true false false" "noiseconn/noiseconn.go"
	check "true true false" "noiseconn/testdata/vectors.json"
	check "true true false" "internal/e2e/testdata/agents.json"
	check "true true false" "internal/e2e/testdata/agents.json" "internal/knownagents/knownagents.go"
	check "true true false" "internal/filewatch/testdata/artifacts.json"
	check "true true false" "internal/textfind/testdata/fold_vectors.json"
	check "true false false" "internal/e2e/testdata/other.json"
	check "false true false" "app/lib/chat_view.dart"
	check "false true false" "app/test/timings.tsv"
	check "false true false" "app/test/goldens/linux/panel.png"
	check "false true true" "app/test/goldens/panel.png"
	check "false true true" "app/test/emoji_tile_test.dart"
	check "false true true" "app/test/main_views_test.dart"
	check "false true true" "app/test/flutter_test_config.dart"
	check "false true true" "app/test/golden_tolerance.dart"
	check "false true true" "app/test/fake_daemon.dart"
	check "false true true" "app/lib/projects/tile_mark.dart"
	check "false true true" "app/fonts/example.ttf"
	check "false true true" "app/lib/main.dart"
	check "false true true" "app/lib/native/native.dart"
	check "false true true" "app/lib/browser/browser_page_macos.dart"
	check "false true true" "packages/example/lib/edge_macos.dart"
	check "false true false" "app/lib/native/native_linux.dart"
	check "false true false" "app/test/fonts_windows_test.dart"
	check "false true false" "app/linux/runner/window.cc"
	check "false true true" "app/pubspec.yaml"
	check "false true true" "pubspec.lock"
	check "false true true" "pubspec.yaml"
	check "false true true" "packages/markdown/pubspec.yaml"
	check "false true false" "packages/noise/lib/noise.dart"
	check "false true false" "app/windows/runner/web_views.cpp"
	check "false true false" "app/windows/runner/CMakeLists.txt"
	check "true true true" "app/macos/Runner/Placement.swift"
	check "true true true" "app/macos/Runner.xcodeproj/project.pbxproj"
	check "true true true" ".github/workflows/ci.yml"
	check "true true true" "Makefile"
	check "true true true" "tools/test-shards/main.go"
	check "true true true" "tools/ci-go.sh"
	check "true true true" "tools/check-bundle.sh"
	check "true true true" "tools/sign-app.sh"
	check "true true true" "tools/mermaid/mermaid.lock"
	check "true true true" "tools/new-task.sh"
	check "true true false" "tools/stress/plan.go"
	check "true true false" "tools/design-check/main.go"
	check "true true false" "tools/package-linux.sh"
	check "true true false" "tools/windows-installer-smoke.ps1"
	check "true true false" "proto/nushi/v1/nushi.proto"
	check "true true true" "packaging/homebrew/nushi.rb"
	check "true true true" "somewhere/new"
	check "true true false" "internal/x.go" "app/lib/x.dart"
	check "true true true" "app/lib/x.dart" "internal/keychain/keychain.go"
	check "false false false" ""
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
	all='go=true app=true code=true mac=true'
	app_mac='go=false app=true code=true mac=true'
	go_mac='go=true app=false code=true mac=true'
	mkdir -p internal/dock internal/panel internal/port app/test/goldens/linux
	echo 'package dock' >internal/dock/edge_darwin.go
	printf '//go:build darwin\n\npackage panel\n' >internal/panel/edge.go
	printf 'package port\nimport "C"\n' >internal/port/edge.go
	commit
	git branch start
	touch Makefile
	commit
	git branch target
	git checkout -q start
	touch app/test/goldens/linux/new.png "app/test/view[\$(touch unexpected)]_test.dart"
	commit
	expect 'go=false app=true code=true mac=false' pull_request target HEAD
	[ ! -e unexpected ]
	expect "$all" push target HEAD
	for pkg in dock panel port; do
		echo "package $pkg" >"internal/$pkg/shared_test.go"
		commit
		expect "$go_mac" push HEAD~ HEAD
	done
	printf '//go:build windows\n\npackage dock\n' >internal/dock/other.go
	echo 'package dock' >internal/dock/edge_linux.go
	commit
	expect 'go=true app=false code=true mac=false' push HEAD~ HEAD
	git rm -q internal/dock/edge_linux.go
	commit
	expect 'go=true app=false code=true mac=false' push HEAD~ HEAD
	git rm -q internal/panel/edge.go
	commit
	expect "$go_mac" push HEAD~ HEAD
	echo 'package panel' >internal/panel/shared.go
	commit
	expect 'go=true app=false code=true mac=false' push HEAD~ HEAD
	echo 'final image = matchesGoldenFile("goldens/new.png");' >app/test/new_test.dart
	commit
	expect "$app_mac" push HEAD~ HEAD
	git rm -q app/test/new_test.dart
	commit
	expect "$app_mac" push HEAD~ HEAD
	git mv app/test/goldens/linux/new.png app/test/goldens/new.png
	commit
	expect "$app_mac" push HEAD~ HEAD
	git mv app/test/goldens/new.png app/test/goldens/linux/new.png
	commit
	expect "$app_mac" push HEAD~ HEAD
	# A broken index must not let a missing constraint look like no match.
	missing=$(echo 'not stored' | git hash-object --stdin)
	git update-index --add --cacheinfo "100644,$missing,internal/dock/lost.go"
	expect "$all" push HEAD~ HEAD
	git update-index --force-remove internal/dock/lost.go
	ln -s missing app/test/link_test.dart
	commit
	expect "$all" push HEAD~ HEAD
	touch "app/test/a${nl}b.dart"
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

if [ "${1-}" = --mac-runtime ]; then
	mac_runtime
	exit
fi
if [ "${1-}" = --self-test ]; then
	set -e
	self_test
	exit
fi
[ $# = 3 ] || {
	echo "usage: tools/ci-changes.sh <event> <base> <head> | --self-test | --mac-runtime" >&2
	exit 2
}
main "$@"
