#!/usr/bin/env bash
# Manual check (needs Docker; not in CI because dind is privileged): two jobs at once, each with its own runner
# and dind. A bind mount of the workspace must reach the job's dind, both jobs must be able to publish the same
# port, and the runner must carry the labels the dispatcher reads back.
# Uso: runner/test-workspace.sh
set -euo pipefail
cd "$(dirname "$0")"
fails=0
check() { if [ "$2" = "$3" ]; then echo "PASS: $1"; else echo "FAIL: $1 (got: ${2:0:200})"; fails=1; fi; }
compose() {
  local p="$1"; shift
  CACHE_VOLUME="$p-cache" DISPATCHER_REPO=test DISPATCHER_SLOT="${p##*-}" DISPATCHER_CREATED=2026-01-01T00:00:00Z \
    DISPATCHER_RUNNER_ID=7 docker compose -p "$p" -f compose.yml "$@"
}
A="gh-test-ws-$$-1"; B="gh-test-ws-$$-2"
trap 'for p in "$A" "$B"; do compose "$p" down -v --remove-orphans >/dev/null 2>&1; done' EXIT

compose "$A" build -q runner >/dev/null
for p in "$A" "$B"; do
  compose "$p" up -d dind >/dev/null 2>&1
  for _ in $(seq 60); do compose "$p" exec -T dind docker info >/dev/null 2>&1 && break; sleep 1; done
  compose "$p" exec -T dind chown 1001:1001 /home/runner/work
  # Same shape as a job step: write in the workspace as the runner user, mount it into a sibling container
  got="$(compose "$p" run --rm --no-deps -T --entrypoint bash runner -c \
    "mkdir -p work/r && cd /home/runner/work && echo $p > f && docker run --rm -q -v /home/runner/work/f:/p:ro alpine:3.21 cat /p" 2>&1 | tail -1)" || true
  check "$p: workspace bind mount visible to its dind" "$got" "$p"
  got="$(compose "$p" run --rm --no-deps -T --entrypoint bash runner -c \
    'docker run -d -q -p 5432:5432 alpine:3.21 sleep 60 >/dev/null && echo ok' 2>&1 | tail -1)" || true
  check "$p: publishes port 5432" "$got" ok
done

id="$(compose "$B" run -d --no-deps --entrypoint sleep runner 60 2>/dev/null | tail -1)"
got="$(docker inspect -f '{{with .Config.Labels}}{{index . "dispatcher.repo"}} {{index . "dispatcher.slot"}} {{index . "dispatcher.created"}} {{index . "dispatcher.runner-id"}}{{end}}' "$id")"
check "runner carries the dispatcher labels" "$got" "test 2 2026-01-01T00:00:00Z 7"
got="$(docker inspect -f '{{index .Config.Labels "dispatcher.repo"}}{{index .Config.Labels "dispatcher.runner-id"}}' "$(compose "$B" ps -q dind)")"
check "dind has the repo label and no runner id" "$got" test
exit "$fails"
