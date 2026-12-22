#!/usr/bin/env bash
# Applies the branch and tag rulesets of the release flow to each repository named, or to every repository of the
# org: main moves only by a merge-commit pull request that passed `release / version`, develop and main are never
# deleted or force-pushed, and a published tag is never moved or deleted. Safe to rerun: a ruleset with the same
# name is updated. DRY_RUN=1 prints the payloads.
# ACCESS_REVIEW=1 also makes the status access-review required on develop of kumi-api-docs, so a contract that widens an
# access does not merge without the owner of the access (ADR 42). It also ends direct pushes to that branch.
set -euo pipefail

ORG="${ORG:-kumi-blocks}"

ruleset_main() {
  jq -n '{name: "main: release pull requests only", target: "branch", enforcement: "active", bypass_actors: [],
    conditions: {ref_name: {include: ["refs/heads/main"], exclude: []}},
    rules: [{type: "deletion"}, {type: "non_fast_forward"},
      {type: "pull_request", parameters: {required_approving_review_count: 0, dismiss_stale_reviews_on_push: false,
        require_code_owner_review: false, require_last_push_approval: false, required_review_thread_resolution: false,
        allowed_merge_methods: ["merge"]}},
      {type: "required_status_checks", parameters: {strict_required_status_checks_policy: false,
        required_status_checks: [{context: "release / version"}]}}]}'
}

ruleset_develop() {
  jq -n '{name: "develop: no deletion or force push", target: "branch", enforcement: "active", bypass_actors: [],
    conditions: {ref_name: {include: ["refs/heads/develop"], exclude: []}},
    rules: [{type: "deletion"}, {type: "non_fast_forward"}]}'
}

ruleset_access_review() {
  jq -n '{name: "develop: a wider access needs its owner", target: "branch", enforcement: "active", bypass_actors: [],
    conditions: {ref_name: {include: ["refs/heads/develop"], exclude: []}},
    rules: [{type: "required_status_checks", parameters: {strict_required_status_checks_policy: false,
      required_status_checks: [{context: "access-review"}]}}]}'
}

ruleset_tags() {
  jq -n '{name: "tags: published versions are immutable", target: "tag", enforcement: "active", bypass_actors: [],
    conditions: {ref_name: {include: ["~ALL"], exclude: []}},
    rules: [{type: "update"}, {type: "deletion"}, {type: "non_fast_forward"}]}'
}

apply_ruleset() {
  local repo=$1 payload=$2 name id
  name=$(jq -r .name <<<"$payload")
  if [ -n "${DRY_RUN:-}" ]; then
    echo "== ${repo}: ${name}"
    jq . <<<"$payload"
    return
  fi
  id=$(gh api "repos/${ORG}/${repo}/rulesets" --jq ".[] | select(.name == \"${name}\") | .id")
  if [ -n "$id" ]; then
    gh api --method PUT "repos/${ORG}/${repo}/rulesets/${id}" --input - <<<"$payload" >/dev/null
    echo "${repo}: updated ${name}"
  else
    gh api --method POST "repos/${ORG}/${repo}/rulesets" --input - <<<"$payload" >/dev/null
    echo "${repo}: created ${name}"
  fi
}

repos=("$@")
if [ "${#repos[@]}" -eq 0 ]; then
  while IFS= read -r r; do repos+=("$r"); done < <(gh repo list "$ORG" --no-archived --limit 200 --json name --jq '.[].name')
fi
for repo in "${repos[@]}"; do
  if [ -z "${DRY_RUN:-}" ] && ! gh api "repos/${ORG}/${repo}/branches/main" >/dev/null 2>&1; then
    echo "${repo}: no main branch yet, skipped"
    continue
  fi
  for payload in "$(ruleset_main)" "$(ruleset_develop)" "$(ruleset_tags)"; do
    apply_ruleset "$repo" "$payload"
  done
  if [ -n "${ACCESS_REVIEW:-}" ] && [ "$repo" = kumi-api-docs ]; then
    apply_ruleset "$repo" "$(ruleset_access_review)"
  fi
done
