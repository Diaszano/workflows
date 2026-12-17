#!/usr/bin/env bash
# Self-check of promote.sh against a fake registry: one file per tag holding "<digest> <version>"
set -uo pipefail
cd "$(dirname "$0")" || exit

bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
cat >"$bin/docker" <<'FAKE'
#!/usr/bin/env bash
shift 2 # buildx imagetools
if [[ $1 == create ]]; then
  echo "$*" >"$STATE/created"
  exit 0
fi
ref=${*: -1}
file=$STATE/${ref##*:}
[[ -f $file ]] || { echo "ERROR: $ref: not found" >&2; exit 1; }
read -r digest version <"$file"
[[ $digest == broken ]] && { echo "ERROR: 500 from the registry" >&2; exit 1; }
if [[ $2 == --format ]]; then
  echo "{\"linux/amd64\":{\"config\":{\"Labels\":{\"org.opencontainers.image.version\":\"$version\"}}}}"
else
  echo "Digest:    $digest"
fi
FAKE
cat >"$bin/trivy" <<'FAKE'
#!/usr/bin/env bash
echo "$*" >>"$STATE/scanned"
exit "${TRIVY_EXIT:-0}"
FAKE
chmod +x "$bin/docker" "$bin/trivy"

new=sha256:$(printf 'a%.0s' {1..64})
old=sha256:$(printf 'b%.0s' {1..64})
image=ghcr.io/acme/app
failed=0

# check <name> <expected exit> <expected created tags> [<tag>=<digest>,<version> ...]
check() {
  local name=$1 want=$2 created=$3 state got out
  shift 3
  state=$(mktemp -d)
  for entry in "$@"; do
    echo "${entry#*=}" | tr , ' ' >"$state/${entry%%=*}"
  done
  STATE=$state PATH=$bin:$PATH SOURCE=$image@$new VERSION=1.2.3 PLATFORMS=linux/amd64,linux/arm64 \
    TAGS=$(printf "$image:%s\n" v1.2.3 1.2.3 1.2 1 latest) ./promote.sh >/dev/null 2>&1
  got=$?
  out=$(grep -o "$image:[^ ]*" "$state/created" 2>/dev/null | sed "s|$image:||" | xargs)
  if [[ $got -ne $want || $out != "$created" ]]; then
    echo "FAIL $name: exit $got (want $want), created '$out' (want '$created')"
    failed=1
  fi
  # Every platform is scanned before anything else, unless the scan itself stops the run
  if [[ -z ${TRIVY_EXIT:-} && $(wc -l <"$state/scanned") -ne 2 ]]; then
    echo "FAIL $name: not every platform was scanned"
    failed=1
  fi
  rm -rf "$state"
}

check 'first publish' 0 'v1.2.3 1.2.3 1.2 1 latest'
check 'alias on an older version moves' 0 'v1.2.3 1.2.3 1.2 1 latest' "latest=$old,1.2.2" "1=$old,1.1.9"
check 'alias on a newer version stays' 0 'v1.2.3 1.2.3 1.2' "latest=$old,1.10.0" "1=$old,1.10.0"
check 'already published' 0 '' "v1.2.3=$new,1.2.3" "1.2.3=$new,1.2.3" "1.2=$new,1.2.3" "1=$new,1.2.3" "latest=$new,1.2.3"
check 'version tag on another digest' 1 '' "1.2.3=$old,1.2.3"
check 'registry error' 1 '' "latest=broken,x"
check 'alias without a version label' 1 '' "latest=$old,"
TRIVY_EXIT=1 check 'vulnerable image' 1 ''

exit $failed
