#!/bin/bash
# Fetches the Mac app that CI packaged on main from a release's own commit,
# for the release to stamp and sign (release.yml's reuse job). Fails, and
# the release then builds the app itself, when there is none or on any
# doubt. It waits for nothing and runs nothing from the package.
#
# Only runs GitHub says ran on main at exactly this commit count: mac.yml's,
# nightly or by hand, or ci.yml's for a push, which kept an app until
# 2026-12-30. Their workflow is then the commit's own and their caches
# main's, as the release's are. A pull
# request's never does, even for the same tree: GitHub doesn't say which
# merge it built, and a commit since removed can have filled its caches.
#
# Run in a checkout of the commit, with a token for gh that reads Actions.
# Usage: tools/release-mac-package.sh <commit> <Flutter version> <new folder>
set -euo pipefail
sha=$1 flutter=$2 out=$3
repo=$GITHUB_REPOSITORY
zip=Nushi-0.0.0-ci.zip
[ "$(git rev-parse HEAD)" = "$sha" ]
if ! grep -Fqx "  NUSHI_FLUTTER_VERSION: $flutter" .github/workflows/ci.yml; then
    echo "CI at $sha doesn't build with Flutter $flutter."
    exit 1
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# runs <workflow> <event>...: the ids of its passing runs on main at $sha.
runs() {
    gh api "repos/$repo/actions/workflows/$1/runs?branch=main&status=success&head_sha=$sha&per_page=100" |
        jq -r --arg repo "$repo" --arg sha "$sha" '
            .workflow_runs[] | select(.head_sha == $sha and .head_branch == "main" and
                .conclusion == "success" and (.event | IN($ARGS.positional[])) and
                .repository.full_name == $repo and .head_repository.full_name == $repo) |
            .id | numbers' --args "${@:2}"
}

# artifact <run>: the id and SHA-256 of the one app its Mac job kept, on
# the release's kind of runner, in the step that keeps it: a later step's,
# or an earlier attempt's, has another time (5 s for the clocks). mac.yml
# calls ci.yml, so its job's name has a prefix.
artifact() {
    gh api "repos/$repo/actions/runs/$1/jobs?per_page=100" >"$tmp/jobs" &&
        gh api "repos/$repo/actions/runs/$1/artifacts?name=mac-app&per_page=100" >"$tmp/artifacts" &&
        jq -nr --argjson run "$1" --arg sha "$sha" --slurpfile jobs "$tmp/jobs" --slurpfile artifacts "$tmp/artifacts" '
            def one: if length == 1 then .[0] else error("\(length) match") end;
            ([$jobs[0].jobs[] | select((.name | test("^(mac / )?Mac checks$")) and
                .conclusion == "success" and .labels == ["macos-26"])] | one |
                [.steps[] | select(.name == "Keep the Mac app for a release" and .conclusion == "success")] | one) as $step |
            [$artifacts[0].artifacts[] | select(.name == "mac-app" and .expired == false and
                .workflow_run.id == $run and .workflow_run.head_sha == $sha and
                (.created_at | fromdate) >= ($step.started_at | fromdate) - 5 and
                (.created_at | fromdate) <= ($step.completed_at | fromdate) + 5)] | one |
            "\(.id | numbers) \(.digest | capture("^sha256:(?<hex>[0-9a-f]{64})$").hex)"'
}

# fetch <artifact> <SHA-256>: its two files, whole, as $out. What the app
# itself may hold is tools/stamp-mac.sh's to check.
fetch() {
    rm -rf "$tmp/app" &&
        gh api "repos/$repo/actions/artifacts/$1/zip" >"$tmp/artifact.zip" &&
        [ "$(shasum -a 256 <"$tmp/artifact.zip")" = "$2  -" ] &&
        [ "$(unzip -Z1 "$tmp/artifact.zip" | sort)" = "$zip"$'\n'"$zip.sha256" ] &&
        unzip -q "$tmp/artifact.zip" -d "$tmp/app" &&
        [ "$(cat "$tmp/app/$zip.sha256")" = "$(cd "$tmp/app" && shasum -a 256 "$zip")" ] &&
        unzip -tq "$tmp/app/$zip" &&
        mv "$tmp/app" "$out"
}

ids=$(runs ci.yml push && runs mac.yml schedule workflow_dispatch)
for run in $ids; do
    if found=$(artifact "$run") && fetch "${found% *}" "${found#* }"; then
        echo "Signing the app that CI run $run packaged on main at $sha (artifact ${found% *}, SHA-256 ${found#* })."
        exit 0
    fi
    echo "CI run $run has no app to sign."
done
exit 1
