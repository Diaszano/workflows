#!/usr/bin/env bash
# Manual check (needs Docker; not in CI because it builds an image): the runner from compose.kvm.yml has the
# emulator's system libraries, and the cache directories are writable by the runner user and persist across jobs.
# Run on any host: it does not need /dev/kvm (the device entry is dropped).
# Uso: runner/test-android-image.sh
set -euo pipefail
cd "$(dirname "$0")"
P="gh-test-android-$$"
export REPO=test-android CACHE_VOLUME="$P"
fails=0
compose() { docker compose -p "$P" -f compose.yml -f compose.kvm.yml "$@"; }
# Without /dev/kvm on this host, drop the device so the container can start
nokvm="$(mktemp)"; trap 'compose -f "$nokvm" down -v --remove-orphans >/dev/null 2>&1; rm -f "$nokvm"' EXIT
printf 'services:\n  runner:\n    devices: !reset []\n' > "$nokvm"
as_runner() { compose -f "$nokvm" run --rm --no-deps -T --entrypoint bash -u runner runner -c "$1" 2>/dev/null; }

compose build -q runner
# The runner shares the dind network namespace, so dind must be up
compose -f "$nokvm" up -d dind >/dev/null 2>&1
if as_runner 'ldconfig -p | grep -q "libX11.so.6" && ldconfig -p | grep -q "libpulse.so.0" && ldconfig -p | grep -q "libnss3.so"'
then echo "PASS: emulator system libraries in the image"; else echo "FAIL: emulator system libraries missing"; fails=1; fi

dirs="/home/runner/android-sdk /home/runner/.android /home/runner/.local/share/mise /home/runner/.cache /home/runner/.gradle/caches /home/runner/.gradle/wrapper /home/runner/go/pkg/mod /opt/hostedtoolcache"
if as_runner "for d in $dirs; do touch \$d/probe || exit 1; done"
then echo "PASS: runner user writes the cache volumes"; else echo "FAIL: a cache directory is not writable by runner"; fails=1; fi

if as_runner "for d in $dirs; do test -f \$d/probe || exit 1; done"
then echo "PASS: cache volumes persist across jobs"; else echo "FAIL: a cache directory is lost between containers"; fails=1; fi
exit "$fails"
