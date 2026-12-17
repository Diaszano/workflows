#!/usr/bin/env bash
# Scans the image SOURCE (name@sha256:...) on every platform of PLATFORMS and, only if it is
# clean, points the references of TAGS (one per line) at it. Fails closed: a finding, a missing
# scanner or a registry error stops before any tag moves.
set -euo pipefail

: "${SOURCE:?}" "${TAGS:?}" "${VERSION:?}" "${PLATFORMS:?}"
semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
[[ $SOURCE =~ @sha256:[0-9a-f]{64}$ ]] || { echo "SOURCE must be name@sha256:<digest>, got '$SOURCE'" >&2; exit 1; }
[[ $VERSION =~ $semver ]] || { echo "VERSION must be X.Y.Z, got '$VERSION'" >&2; exit 1; }
digest=${SOURCE##*@}

IFS=, read -ra platforms <<<"$PLATFORMS"
for platform in "${platforms[@]}"; do
  echo "==> Scanning $SOURCE for $platform"
  trivy image --severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 --scanners vuln \
    --platform "$platform" "$SOURCE"
done

# Prints the digest a reference points at. Returns 1 when it does not exist, 2 on any other error
current_digest() {
  local out
  if out=$(docker buildx imagetools inspect "$1" 2>&1); then
    out=$(awk '$1 == "Digest:" { print $2; exit }' <<<"$out")
    [[ $out =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "No digest read for $1" >&2; return 2; }
    echo "$out"
    return 0
  fi
  [[ ${out,,} == *"manifest unknown"* || ${out,,} == *"not found"* ]] && return 1
  echo "Could not inspect $1: $out" >&2
  return 2
}

# Prints the one version label shared by every platform of an image
current_version() {
  docker buildx imagetools inspect --format '{{json .Image}}' "$1" | jq -er '
    [.. | objects | .config?.Labels?["org.opencontainers.image.version"]? // empty] | unique
    | if length == 1 then .[0] else error("no single version label") end'
}

promote=()
while IFS= read -r ref; do
  [[ -n $ref ]] || continue
  if current=$(current_digest "$ref"); then
    [[ $current == "$digest" ]] && continue
    # A version tag never changes: only a missing one is created
    if [[ ${ref##*:} =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      echo "Refusing to move the version tag $ref away from $current" >&2
      exit 1
    fi
    have=$(current_version "$ref")
    [[ $have =~ $semver ]] || { echo "$ref carries the version '$have', not X.Y.Z" >&2; exit 1; }
    # An alias never moves back: republishing an old release leaves it on the newer one
    if [[ $have != "$VERSION" && $(printf '%s\n' "$have" "$VERSION" | sort -V | tail -n 1) == "$have" ]]; then
      echo "Keeping $ref at the newer version $have"
      continue
    fi
  else
    (($? == 1)) || exit 1
  fi
  promote+=(--tag "$ref")
done <<<"$TAGS"

if ((${#promote[@]})); then
  echo "==> Promoting $SOURCE: ${promote[*]}"
  docker buildx imagetools create "${promote[@]}" "$SOURCE"
else
  echo "Every tag already points at $digest"
fi
