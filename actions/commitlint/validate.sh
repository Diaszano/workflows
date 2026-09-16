#!/usr/bin/env bash
set -euo pipefail

mode="${1:-pr-title}"
action_path="${ACTION_PATH:-.}"

find_commitlint_config() {
  for cfg in \
    commitlint.config.js \
    commitlint.config.cjs \
    commitlint.config.mjs \
    commitlint.config.ts \
    .commitlintrc \
    .commitlintrc.json \
    .commitlintrc.yaml \
    .commitlintrc.yml \
    .commitlintrc.js \
    .commitlintrc.cjs; do
    if [[ -f "$cfg" ]]; then
      echo "$cfg"
      return 0
    fi
  done

  if [[ -f "package.json" ]] && grep -q '"commitlint"' package.json; then
    echo "package.json"
    return 0
  fi

  return 1
}

config_arg=()
if ! cfg_file="$(find_commitlint_config)"; then
  fallback_cfg="${action_path}/commitlint.config.js"
  config_arg=("--config" "$fallback_cfg")
  echo "No repo-specific commitlint config found. Using default config-conventional."
else
  echo "Using repository commitlint config: $cfg_file"
fi

run_commitlint() {
  npx --yes --package=@commitlint/cli --package=@commitlint/config-conventional commitlint "${config_arg[@]}" "$@"
}

case "$mode" in
  pr-title)
    title="${PR_TITLE:-}"
    if [[ -z "$title" ]]; then
      echo "::error::PR_TITLE is empty. Nothing to validate."
      exit 1
    fi
    echo "Validating PR title: $title"
    printf '%s\n' "$title" | run_commitlint
    echo "PR title is valid according to Conventional Commits."
    ;;

  commits)
    from_sha="${FROM_SHA:-}"
    to_sha="${TO_SHA:-HEAD}"
    zero_sha="0000000000000000000000000000000000000000"

    echo "Validating commits between '$from_sha' and '$to_sha'..."

    if [[ -z "$from_sha" || "$from_sha" == "$zero_sha" ]]; then
      root_sha="$(git rev-list --max-parents=0 "$to_sha" | tail -n 1)"
      echo "Single root commit detected at $root_sha"
      git show --quiet --format=%B "$root_sha" | run_commitlint

      if [[ "$root_sha" != "$to_sha" ]]; then
        run_commitlint --from "$root_sha" --to "$to_sha" --verbose
      fi
    else
      run_commitlint --from "$from_sha" --to "$to_sha" --verbose
    fi
    echo "All commits in range are valid according to Conventional Commits."
    ;;

  *)
    echo "::error::Unknown mode '$mode'. Expected 'pr-title' or 'commits'."
    exit 2
    ;;
esac
