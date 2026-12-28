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

# Uso: cache_slot <project>. Picks the first free slot and exports CACHE_VOLUME=<project>-cache-<arch>-<n>.
# The lock stays held while this shell lives, so each running replica has its own caches (parallel jobs must not
# install into one SDK or Gradle cache) and a restarted one gets a cached slot back.
# perl instead of flock(1): macOS has no flock(1). The lock belongs to the fd, so it outlives the perl process.
cache_slot() {
  local i arch="${RUNNER_PLATFORM:-linux/amd64}"
  for i in $(seq 1 16); do
    exec {CACHE_LOCK}>"${TMPDIR:-/tmp}/$1-cache-$i.lock"
    if perl -MFcntl=:flock -e 'open(my $f, ">&=", $ARGV[0]) or die; exit !flock($f, LOCK_EX | LOCK_NB)' "$CACHE_LOCK"; then
      export CACHE_VOLUME="$1-cache-${arch##*/}-$i"; return 0
    fi
    exec {CACHE_LOCK}>&-
  done
  return 1
}
