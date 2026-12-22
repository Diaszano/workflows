#!/usr/bin/env bash
# Two run.sh on one host must get different Android SDK volumes, and a slot is reused once its run.sh exits.
# Needs flock (util-linux): runs as is on Linux; elsewhere it runs itself in an ubuntu container.
set -euo pipefail
cd "$(dirname "$0")"
if ! command -v flock >/dev/null; then
  exec docker run --rm -v "$PWD:/r:ro" -w /r ubuntu:24.04 bash /r/test-sdk-slot.sh
fi
# shellcheck source=SCRIPTDIR/prepare-work.sh
. ./prepare-work.sh
export TMPDIR; TMPDIR="$(mktemp -d)"
out="$TMPDIR/out"
holder() { android_sdk_volume gh-x && echo "$ANDROID_SDK_VOLUME" >> "$out" && sleep 3; }
holder & holder & sleep 1
first_two="$(sort "$out" | tr '\n' ' ')"
wait
android_sdk_volume gh-x
fails=0
if [ "$first_two" = "gh-x-android-sdk-1 gh-x-android-sdk-2 " ]; then echo "PASS: parallel run.sh get distinct SDK volumes"
else echo "FAIL: parallel slots were: $first_two"; fails=1; fi
if [ "$ANDROID_SDK_VOLUME" = gh-x-android-sdk-1 ]; then echo "PASS: a freed slot is reused"
else echo "FAIL: after exit got $ANDROID_SDK_VOLUME"; fails=1; fi
exit "$fails"
