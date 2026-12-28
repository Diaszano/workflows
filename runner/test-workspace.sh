#!/usr/bin/env bash
# Manual check (needs Docker; not in CI because dind is privileged): a job that bind-mounts a workspace
# file (`docker run -v $GITHUB_WORKSPACE/...`) must see its content through the dind daemon, and two jobs on the
# same dind (several run.sh for one repo) must not share or wipe each other's workspace.
# Uso: runner/test-workspace.sh
set -euo pipefail
cd "$(dirname "$0")"
P="gh-test-workspace-$$"
export REPO=test-workspace CACHE_VOLUME="$P"
compose() { docker compose -p "$P" -f compose.yml "$@"; }
trap 'compose down -v --remove-orphans >/dev/null 2>&1' EXIT

compose up -d dind >/dev/null
# shellcheck source=SCRIPTDIR/prepare-work.sh
. ./prepare-work.sh
A=/home/runner/work/job-a; B=/home/runner/work/job-b
prepare_work "$P" "$A" -f compose.yml
for _ in $(seq 30); do compose exec -T dind docker info >/dev/null 2>&1 && break; sleep 1; done
compose exec -T dind docker pull -q alpine:3.21 >/dev/null

token="ws-$$-$RANDOM"
err="$(mktemp)"
as_runner() { compose run --rm --no-deps -T --entrypoint bash -u runner runner -c "$1" 2>"$err"; }
# Same shape as a job step: write in the workspace as the runner user, mount it into a sibling container.
got="$(as_runner "mkdir -p $A/r/r && echo $token > $A/r/r/f && docker run --rm -v $A/r/r/f:/p:ro alpine:3.21 cat /p")" || true
if [ "$got" = "$token" ]; then echo "PASS: workspace bind mount visible to dind"
else echo "FAIL: workspace bind mount (got: ${got:0:200})"; tail -5 "$err"; exit 1; fi

# A second job starts while job A still runs: A's files stay.
prepare_work "$P" "$B" -f compose.yml
got="$(as_runner "cat $A/r/r/f")" || true
if [ "$got" = "$token" ]; then echo "PASS: preparing job B keeps job A's workspace"
else echo "FAIL: job B wiped job A's workspace (got: ${got:0:200})"; exit 1; fi
