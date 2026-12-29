#!/bin/bash
# On main, accept only a successful Mac job from this repository's CI on
# the PR head we just merged. The run's head_sha is the PR tip, *not* the
# merge tree GitHub checked out. Check the tree recorded by the job too.
# A miss, an API error or an older workflow leaves CI to run the Mac job.
set -euo pipefail

read -r _ base tip extra < <(git rev-list --parents -n1 HEAD)
[[ -n $tip && -z $extra && $base == "$1" ]] || exit 1
tree=$(git rev-parse 'HEAD^{tree}')
repo=$GITHUB_REPOSITORY
runs=$(gh api "repos/$repo/actions/workflows/ci.yml/runs?event=pull_request&status=success&head_sha=$tip" |
    jq -r --arg repo "$repo" --arg tip "$tip" '
        .workflow_runs[] | select(.head_repository.full_name == $repo and
            .head_sha == $tip and .event == "pull_request" and .conclusion == "success") |
        .id | select(type == "number")')
for id in $runs; do
    if gh api "repos/$repo/actions/runs/$id/jobs?per_page=100" |
        jq -e --arg tree "$tree" '
            any(.jobs[]; .name == "Mac checks" and .conclusion == "success" and
                any(.steps[]?; .name == ("PR tree " + $tree) and .conclusion == "success"))' >/dev/null; then
        echo "Mac checks passed for the same tree ($tree) in PR run $id."
        exit 0
    fi
done
exit 1
