#!/usr/bin/env bash
# Manual check (needs Docker; not in CI because dind is privileged): a job that bind-mounts a workspace
# file (`docker run -v $GITHUB_WORKSPACE/...`) must see its content through the dind daemon.
# Uso: runner/test-workspace.sh
set -euo pipefail
cd "$(dirname "$0")"
P="gh-test-workspace-$$"
export REPO=test-workspace
compose() { docker compose -p "$P" -f compose.yml "$@"; }
trap 'compose down -v --remove-orphans >/dev/null 2>&1' EXIT

compose up -d dind >/dev/null
# shellcheck source=SCRIPTDIR/prepare-work.sh
. ./prepare-work.sh
prepare_work "$P" -f compose.yml
for _ in $(seq 30); do compose exec -T dind docker info >/dev/null 2>&1 && break; sleep 1; done
compose exec -T dind docker pull -q alpine:3.21 >/dev/null

token="ws-$$-$RANDOM"
err="$(mktemp)"
# Same shape as a job step: write in the workspace as the runner user, mount it into a sibling container.
got="$(compose run --rm --no-deps -T --entrypoint bash -u runner runner -c \
  "mkdir -p /home/runner/work/r/r && echo $token > /home/runner/work/r/r/f && docker run --rm -v /home/runner/work/r/r/f:/p:ro alpine:3.21 cat /p" 2>"$err")" || true
if [ "$got" = "$token" ]; then echo "PASS: workspace bind mount visible to dind"
else echo "FAIL: workspace bind mount (got: ${got:0:200})"; tail -5 "$err"; exit 1; fi
