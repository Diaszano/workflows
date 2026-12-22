# shellcheck shell=bash
# Sourced by run.sh and test-workspace.sh. The workspace is a volume shared by the runner and the dind at the
# same path, so `docker run -v $GITHUB_WORKSPACE/...` in a job resolves in the dind. Before each job: empty it
# (a fresh workspace per job, as before) and hand it to the runner user.
# Uso: prepare_work <project> <compose args (-f ...)>
prepare_work() {
  local p="$1"; shift
  if [ -z "${RUNNER_UID:-}" ]; then
    RUNNER_UID="$(docker compose -p "$p" "$@" run --rm --no-deps -T --entrypoint id runner -u runner 2>/dev/null)" || return 1
  fi
  docker compose -p "$p" "$@" exec -T dind sh -c \
    "mkdir -p /home/runner/work && find /home/runner/work -mindepth 1 -delete && chown ${RUNNER_UID} /home/runner/work"
}
