## [2.0.0](https://github.com/Diaszano/workflows/compare/v1.0.0...v2.0.0) (2026-12-17)

### ⚠ BREAKING CHANGES

* the per-language CI and release workflows, the dev to
  main branch policy and the commitlint, branch-policy and tag-resolver
  actions are removed. Consumers call the new actions and workflows at [@v2](https://github.com/v2).

  * feat: add the GitHub repository standard and the script that applies it

  docs/github-standard.md describes the merge method, the main and release
  tags rulesets, the Actions permissions and the security settings every
  repository follows; scripts/github-standard.sh applies them.

### Features

* unify the base around mise, pr-checks and semantic-release ([#1](https://github.com/Diaszano/workflows/issues/1)) ([05243cb](https://github.com/Diaszano/workflows/commit/05243cbe245aebb6d9cf1fbdae43253cc444e2df))
