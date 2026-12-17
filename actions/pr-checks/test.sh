#!/usr/bin/env bash
# Self-check of check.sh: each case is <expected exit> <branch> <title> <commit subject>
set -uo pipefail
cd "$(dirname "$0")" || exit

failed=0
expect() {
  HEAD_REF=$2 TITLE=$3 ./check.sh <<<"$4" >/dev/null
  local got=$?
  if [[ $got -ne $1 ]]; then
    echo "FAIL: expected $1, got $got: $2 | $3 | $4"
    failed=1
  fi
}

ok='feat: add login'
expect 0 feat/add-login "$ok" "$ok"
expect 0 hotfix/proj-12-total 'fix(api)!: drop v1 [PROJ-12]' 'chore(release): 1.2.0 [skip ci]'
expect 0 dependabot/npm_and_yarn/foo-1.2.3 'build(deps): bump foo' 'build(deps): bump foo'
expect 1 feature/add-login "$ok" "$ok"
expect 1 feat/Add_Login "$ok" "$ok"
expect 1 main "$ok" "$ok"
expect 1 feat/add-login 'Add login' "$ok"
expect 1 feat/add-login "$ok" 'wip'
expect 1 feat/add-login "$ok" 'feat:  two spaces'
expect 1 feat/add-login "$ok" "feat: $(printf 'x%.0s' {1..100})"
long="chore(deps): bump $(printf 'x%.0s' {1..100})"
expect 0 dependabot/pre_commit/hooks-1 "$long" "$long"
expect 1 dependabot/pre_commit/hooks-1 'Bump foo' 'Bump foo'

[[ $failed -eq 0 ]] && echo 'pr-checks: all cases pass'
exit "$failed"
