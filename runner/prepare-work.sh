# shellcheck shell=bash
# Sourced by run.sh and test-workspace.sh. The workspace is a volume shared by the runner and the dind at the
# same path, so `docker run -v $GITHUB_WORKSPACE/...` in a job resolves in the dind. Each job gets its own
# directory in it: several run.sh for one repo share the dind and the volume, and must not touch each other.
# Uso: prepare_work <project> <job workdir> <compose args (-f ...)>
prepare_work() {
  local p="$1" dir="$2"; shift 2
  if [ -z "${RUNNER_UID:-}" ]; then
    RUNNER_UID="$(docker compose -p "$p" "$@" run --rm --no-deps -T --entrypoint id runner -u runner 2>/dev/null)" || return 1
  fi
  # Workdirs older than a day were left by a killed run.sh (no job runs that long).
  docker compose -p "$p" "$@" exec -T dind sh -c \
    "find /home/runner/work -mindepth 1 -maxdepth 1 -type d -mmin +1440 -exec rm -rf {} + ; mkdir -p '$dir' && chown ${RUNNER_UID} '$dir'"
}

# Uso: drop_work <project> <job workdir> <compose args (-f ...)>
drop_work() {
  local p="$1" dir="$2"; shift 2
  docker compose -p "$p" "$@" exec -T dind rm -rf "$dir"
}
