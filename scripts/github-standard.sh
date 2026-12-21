#!/usr/bin/env bash
# Applies the standard of docs/github-standard.md to one repository. Idempotent.
#
# Usage: scripts/github-standard.sh <owner/repo> [extra required check]...
#   DIRECT_PUSH=1     no pull request and no required checks on the default branch, for
#                     repositories that receive direct pushes (a Homebrew tap, a synced fork)
#   TAG_PATTERN=...   release tags to protect (default: v*.*.*)
#   COPILOT_REVIEW=0  leave the Copilot review rule out
#   NO_QUALITY=1      do not require the quality check, where other jobs already cover it
#   DRY_RUN=1         print the requests instead of sending them
# Needs gh (authenticated as an admin of the repository) and jq.
set -euo pipefail

repo=${1:?usage: github-standard.sh <owner/repo> [extra required check]...}
shift
api=repos/$repo

RELEASE_APP=5995609 # actor id of the release app; its token pushes the release commit and tag
GITHUB_ACTIONS=15368 # required checks must come from GitHub Actions, not from any app

send() { # send <method> <path> [json body]
  if [[ ${DRY_RUN:-0} == 1 ]]; then
    echo "$1 $2 ${3:-}"
  elif [[ -n ${3:-} ]]; then
    gh api -X "$1" "$2" --input - <<<"$3" >/dev/null
  else
    gh api -X "$1" "$2" >/dev/null
  fi
}

# Features a plan or a private repository does not have answer 4xx; they are reported, not fatal
try() { send "$@" || echo "skipped (not available here): $1 $2"; }

upsert_ruleset() { # upsert_ruleset <json body>, matched by name
  local id
  id=$(gh api "$api/rulesets" --jq ".[] | select(.name == $(jq .name <<<"$1")) | .id")
  if [[ -n $id ]]; then send PUT "$api/rulesets/$id" "$1"; else send POST "$api/rulesets" "$1"; fi
}

visibility=$(gh api "$api" --jq .visibility)

# One pull request is one commit on the default branch, named by the PR title, so
# semantic-release reads each change exactly once
send PATCH "$api" '{
  "allow_squash_merge": true, "allow_merge_commit": false, "allow_rebase_merge": false,
  "squash_merge_commit_title": "PR_TITLE", "squash_merge_commit_message": "COMMIT_MESSAGES",
  "allow_auto_merge": true, "allow_update_branch": true, "delete_branch_on_merge": true,
  "has_issues": true, "has_wiki": false, "has_projects": false
}'

send PUT "$api/actions/permissions/workflow" \
  '{"default_workflow_permissions": "read", "can_approve_pull_request_reviews": false}'

# Workflows from other people's fork pull requests never run on their own: public repositories
# wait for approval on every outside contributor, private ones do not run them at all
if [[ $visibility == public ]]; then
  send PUT "$api/actions/permissions/fork-pr-contributor-approval" \
    '{"approval_policy": "all_external_contributors"}'
else
  send PUT "$api/actions/permissions/fork-pr-workflows-private-repos" \
    '{"run_workflows_from_fork_pull_requests": false}'
fi

send PUT "$api/vulnerability-alerts"
send PUT "$api/automated-security-fixes"
if [[ $visibility == public ]]; then
  try PUT "$api/private-vulnerability-reporting"
  try PATCH "$api" '{"security_and_analysis": {
    "secret_scanning": {"status": "enabled"},
    "secret_scanning_push_protection": {"status": "enabled"}}}'
fi

bypass=$(jq -n --argjson app "$RELEASE_APP" \
  '[{actor_id: $app, actor_type: "Integration", bypass_mode: "always"}]')

rules='[{"type": "deletion"}, {"type": "non_fast_forward"}]'
quality=quality
if [[ ${NO_QUALITY:-0} == 1 ]]; then quality=; fi
if [[ ${DIRECT_PUSH:-0} != 1 ]]; then
  rules=$(jq -n --argjson base "$rules" --argjson actions "$GITHUB_ACTIONS" \
    --argjson copilot "${COPILOT_REVIEW:-1}" '
    $base + [
      {type: "required_linear_history"},
      {type: "pull_request", parameters: {
        allowed_merge_methods: ["squash"], required_approving_review_count: 0,
        dismiss_stale_reviews_on_push: false, require_code_owner_review: false,
        require_last_push_approval: false, required_review_thread_resolution: false}},
      {type: "required_status_checks", parameters: {
        strict_required_status_checks_policy: true, do_not_enforce_on_create: false,
        required_status_checks: [$ARGS.positional[] | {context: ., integration_id: $actions}]}}
    ] + if $copilot == 1 then [{type: "copilot_code_review", parameters: {
        review_on_push: true, review_draft_pull_requests: true}}] else [] end' \
    --args pr-checks ${quality:+"$quality"} "$@")
fi

upsert_ruleset "$(jq -n --argjson rules "$rules" --argjson bypass "$bypass" '{
  name: "main", target: "branch", enforcement: "active", bypass_actors: $bypass, rules: $rules,
  conditions: {ref_name: {include: ["~DEFAULT_BRANCH"], exclude: []}}}')"

# A published version never moves and never disappears; only the release app creates one
upsert_ruleset "$(jq -n --argjson bypass "$bypass" --arg tags "refs/tags/${TAG_PATTERN:-v*.*.*}" '{
  name: "release tags", target: "tag", enforcement: "active", bypass_actors: $bypass,
  rules: [{type: "creation"}, {type: "deletion"}, {type: "update"}, {type: "non_fast_forward"}],
  conditions: {ref_name: {include: [$tags], exclude: []}}}')"

echo "$repo: standard applied"
