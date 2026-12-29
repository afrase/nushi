#!/bin/bash
# Exercise the decision against Git commits and synthetic Actions responses.
# No credentials, user config or network.
set -euo pipefail
script=$PWD/tools/ci-mac-reuse.sh
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
cd "$scratch"
export HOME=$PWD GIT_CONFIG_NOSYSTEM=1 GITHUB_REPOSITORY=example/project
export GIT_AUTHOR_NAME=Example GIT_AUTHOR_EMAIL=dev@example.invalid
export GIT_COMMITTER_NAME=$GIT_AUTHOR_NAME GIT_COMMITTER_EMAIL=$GIT_AUTHOR_EMAIL
unset GH_TOKEN GITHUB_TOKEN GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
git init -q
tree=$(git mktree </dev/null)
base=$(git commit-tree "$tree" -m base)
tip=$(git commit-tree "$tree" -p "$base" -m branch)
merge=$(git commit-tree "$tree" -p "$base" -p "$tip" -m merge)
git update-ref HEAD "$merge"

cat > gh <<'FAKE'
#!/bin/bash
case $2 in
    repos/example/project/actions/workflows/ci.yml/runs\?*head_sha="$TIP") echo "$RUNS" ;;
    repos/example/project/actions/runs/14/jobs\?*) echo "$JOBS" ;;
    *) exit 1 ;;
esac
FAKE
chmod +x gh
export PATH=$PWD:$PATH TIP=$tip
RUNS=$(jq -n --arg tip "$tip" '{workflow_runs:[{
    id:14,event:"pull_request",conclusion:"success",head_sha:$tip,
    head_repository:{full_name:"example/project"}}]}')
JOBS=$(jq -n --arg tree "$tree" '{jobs:[{name:"Mac checks",conclusion:"success",
    steps:[{name:("PR tree " + $tree),conclusion:"success"}]}]}')
export RUNS JOBS

miss() {
    if "$script" "${1:-$base}"; then echo 'Unexpected reuse' >&2; exit 1; fi
}
"$script" "$base"
miss "$tip" # push included more than the merge
RUNS=${RUNS/example/fork} miss
RUNS=${RUNS/pull_request/push} miss
RUNS=${RUNS/success/failure} miss
RUNS=${RUNS/"$tip"/unrelated} miss
RUNS=${RUNS/14/99} miss # jobs API unavailable
JOBS=${JOBS/Mac checks/Other} miss
JOBS=${JOBS/success/skipped} miss
JOBS=${JOBS/"$tree"/different} miss
JOBS=$(jq '.jobs[0].steps[0].conclusion = "skipped"' <<<"$JOBS") miss
JOBS='{"jobs":[]}' miss
git update-ref HEAD "$tip"
miss # direct push
echo 'ci-mac-reuse: tests passed'
