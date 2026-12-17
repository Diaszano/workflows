#!/usr/bin/env bash
# Usage: HEAD_REF=<branch> TITLE=<pull request title> check.sh < commit-subjects
set -euo pipefail

types='feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert'
branch="^($types|hotfix)/[a-z0-9]+(-[a-z0-9]+)*$"
subject="^($types)(\([a-z0-9._-]+\))?!?: [^ ].*$"

bad=0
fail() {
  echo "::error::$1"
  bad=1
}
# Dependabot writes its own titles and they run long (a URL as the package name, a group suffix)
max=100
[[ "$HEAD_REF" == dependabot/* ]] && max=200
conventional() { [[ "$1" =~ $subject && ${#1} -le $max ]]; }

# Dependabot names its own branches
if [[ "$HEAD_REF" != dependabot/* && ! "$HEAD_REF" =~ $branch ]]; then
  fail "Invalid branch name \"$HEAD_REF\". Expected <type>/<kebab-case-description>, e.g. feat/add-login."
fi

conventional "$TITLE" || fail "PR title is not a Conventional Commit of at most $max characters: $TITLE"

while IFS= read -r line; do
  conventional "$line" || fail "Not a Conventional Commit of at most $max characters: $line"
done

exit "$bad"
