#!/usr/bin/env bash
# Two replicas on one host must get different cache volumes, and a slot is reused once its holder exits.
set -euo pipefail
cd "$(dirname "$0")"
# shellcheck source=SCRIPTDIR/prepare-work.sh
. ./prepare-work.sh
export TMPDIR; TMPDIR="$(mktemp -d)"
out="$TMPDIR/out"
holder() { cache_slot gh-x && echo "$CACHE_VOLUME" >> "$out" && sleep 3; }
holder & holder & sleep 1
first_two="$(sort "$out" | tr '\n' ' ')"
wait
cache_slot gh-x
fails=0
if [ "$first_two" = "gh-x-cache-amd64-1 gh-x-cache-amd64-2 " ]; then echo "PASS: parallel replicas get distinct volumes"
else echo "FAIL: parallel slots were: $first_two"; fails=1; fi
if [ "$CACHE_VOLUME" = gh-x-cache-amd64-1 ]; then echo "PASS: a freed slot is reused"
else echo "FAIL: after exit got $CACHE_VOLUME"; fails=1; fi
exit "$fails"
