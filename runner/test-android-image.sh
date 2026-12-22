#!/usr/bin/env bash
# Manual check (needs Docker; not in CI because it builds an image): the runner from compose.kvm.yml has the
# emulator's system libraries and a persistent Android SDK directory the runner user can write.
# Run on any host: it does not need /dev/kvm (the device entry is dropped).
# Uso: runner/test-android-image.sh
set -euo pipefail
cd "$(dirname "$0")"
P="gh-test-android-$$"
export REPO=test-android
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

if as_runner 'touch /home/runner/.android/probe'
then echo "PASS: runner user writes the Android SDK volume"; else echo "FAIL: /home/runner/.android not writable by runner"; fails=1; fi

if as_runner 'test -f /home/runner/.android/probe'
then echo "PASS: Android SDK volume persists across jobs"; else echo "FAIL: /home/runner/.android lost between containers"; fails=1; fi
exit "$fails"
