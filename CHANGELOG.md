## [2.16.0](https://github.com/Diaszano/workflows/compare/v2.15.0...v2.16.0) (2026-12-28)

### Features

* **runner:** dispatch queued jobs from one process ([#29](https://github.com/Diaszano/workflows/issues/29)) ([106837d](https://github.com/Diaszano/workflows/commit/106837dbfe3d851460821459cf32fdbbaada7ff9))

## [2.15.0](https://github.com/Diaszano/workflows/compare/v2.14.1...v2.15.0) (2026-12-28)

### Features

* **runner:** run as x64 and keep caches between jobs ([#28](https://github.com/Diaszano/workflows/issues/28)) ([17126d7](https://github.com/Diaszano/workflows/commit/17126d75e1b18d22f5657e53ec09210e448e80ee))

## [2.14.1](https://github.com/Diaszano/workflows/compare/v2.14.0...v2.14.1) (2026-12-27)

### Bug Fixes

* **security:** install mise tools before CodeQL init ([#26](https://github.com/Diaszano/workflows/issues/26)) ([b217f58](https://github.com/Diaszano/workflows/commit/b217f58b84e3c6f577e7b9d9ca2ebe0a6431ad8c))

## [2.14.0](https://github.com/Diaszano/workflows/compare/v2.13.0...v2.14.0) (2026-12-27)

### Features

* **release:** accept SHA-256 commit IDs in expected-sha ([#25](https://github.com/Diaszano/workflows/issues/25)) ([a6764ce](https://github.com/Diaszano/workflows/commit/a6764ce1e27f6638c771ac70c1416f3b56e8e95f))

## [2.13.0](https://github.com/Diaszano/workflows/compare/v2.12.0...v2.13.0) (2026-12-23)

### Features

* add pre-release and Android APK workflows ([#24](https://github.com/Diaszano/workflows/issues/24)) ([da187d8](https://github.com/Diaszano/workflows/commit/da187d8db17050f01805538767adf3d956e75948))

## [2.12.0](https://github.com/Diaszano/workflows/compare/v2.11.2...v2.12.0) (2026-12-22)

### Features

* **runner:** android runner image and per-runner SDK volume ([#21](https://github.com/Diaszano/workflows/issues/21)) ([21b69a1](https://github.com/Diaszano/workflows/commit/21b69a111dc8cd9c358962ef064edea7d9eb8584))
* **runner:** single Dockerfile, replicas and resource limits ([#23](https://github.com/Diaszano/workflows/issues/23)) ([d1821f8](https://github.com/Diaszano/workflows/commit/d1821f8d1866f3ca12449265927ae9885cc6ce60))

### Bug Fixes

* **runner:** give each job its own workdir in the shared volume ([#20](https://github.com/Diaszano/workflows/issues/20)) ([31ef577](https://github.com/Diaszano/workflows/commit/31ef5775f65d2e52998e98bd441b0fcbfcfa44bf))

## [2.11.2](https://github.com/Diaszano/workflows/compare/v2.11.1...v2.11.2) (2026-12-22)

### Bug Fixes

* **runner:** share the workspace with dind and pass /dev/kvm ([#19](https://github.com/Diaszano/workflows/issues/19)) ([8d3d7e4](https://github.com/Diaszano/workflows/commit/8d3d7e40c889c0528076a9d2449d5e49ded0a3e1))

## [2.11.1](https://github.com/Diaszano/workflows/compare/v2.11.0...v2.11.1) (2026-12-21)

### Bug Fixes

* **runner:** keep the workspace under HOME like GitHub-hosted runners ([#18](https://github.com/Diaszano/workflows/issues/18)) ([902013e](https://github.com/Diaszano/workflows/commit/902013e3b7e1f54f6e804ed9474677ec67f0b44d))

## [2.11.0](https://github.com/Diaszano/workflows/compare/v2.10.0...v2.11.0) (2026-12-21)

### Features

* **runner:** run one disposable container per job with dind ([#17](https://github.com/Diaszano/workflows/issues/17)) ([01b8b48](https://github.com/Diaszano/workflows/commit/01b8b48c46f98e2e18a32fa09b10e4601002dc93))

## [2.10.0](https://github.com/Diaszano/workflows/compare/v2.9.0...v2.10.0) (2026-12-21)

### Features

* **runner:** add a docker self-hosted runner and runs-on label arrays ([#15](https://github.com/Diaszano/workflows/issues/15)) ([86b193b](https://github.com/Diaszano/workflows/commit/86b193bda96e47c6fbe896f5aaf7ac6a0624b57d))

## [2.9.0](https://github.com/Diaszano/workflows/compare/v2.8.0...v2.9.0) (2026-12-21)

### Features

* **workflows:** add the runs-on input to the remaining workflows ([#14](https://github.com/Diaszano/workflows/issues/14)) ([c5f5490](https://github.com/Diaszano/workflows/commit/c5f549010eb649a327ebb0b3cfaa08d3f2b70154))

## [2.8.0](https://github.com/Diaszano/workflows/compare/v2.7.0...v2.8.0) (2026-12-19)

### Features

* **release:** add optional expected-sha commit identity verification ([#13](https://github.com/Diaszano/workflows/issues/13)) ([f9f8357](https://github.com/Diaszano/workflows/commit/f9f83570a222927d503c4cff5a870684715fa728))

## [2.7.0](https://github.com/Diaszano/workflows/compare/v2.6.0...v2.7.0) (2026-12-17)

### Features

* **docker:** add the metadata-labels and cache inputs ([#12](https://github.com/Diaszano/workflows/issues/12)) ([adfaad5](https://github.com/Diaszano/workflows/commit/adfaad51e2a76557f4715bd088a21abca6d769fa))

## [2.6.0](https://github.com/Diaszano/workflows/compare/v2.5.0...v2.6.0) (2026-12-17)

### Features

* **docker:** add an opt-in scan gate before the release tags ([#11](https://github.com/Diaszano/workflows/issues/11)) ([e82b6ad](https://github.com/Diaszano/workflows/commit/e82b6ad494e3629561f515479bb3685e81361c6e))

## [2.5.0](https://github.com/Diaszano/workflows/compare/v2.4.1...v2.5.0) (2026-12-17)

### Features

* **security:** add the codeql-timeout-minutes input ([#10](https://github.com/Diaszano/workflows/issues/10)) ([396912b](https://github.com/Diaszano/workflows/commit/396912bfa3e740b77bd730a3bb607cc1a927d11b))

## [2.4.1](https://github.com/Diaszano/workflows/compare/v2.4.0...v2.4.1) (2026-12-17)

### Bug Fixes

* **pages:** do not persist credentials in the build checkout ([#9](https://github.com/Diaszano/workflows/issues/9)) ([b78300a](https://github.com/Diaszano/workflows/commit/b78300a783353d7631e80149a47eade5d40820f4))

## [2.4.0](https://github.com/Diaszano/workflows/compare/v2.3.0...v2.4.0) (2026-12-17)

### Features

* expose the release tag and a prefix-free version ([#8](https://github.com/Diaszano/workflows/issues/8)) ([0a0ad2d](https://github.com/Diaszano/workflows/commit/0a0ad2d2378cbd0820227f57bf8cc0485449b929))

## [2.3.0](https://github.com/Diaszano/workflows/compare/v2.2.0...v2.3.0) (2026-12-17)

### Features

* add reusable Docker and Security workflows ([#7](https://github.com/Diaszano/workflows/issues/7)) ([bb94072](https://github.com/Diaszano/workflows/commit/bb94072e15750aaf7516c92a541e8bdeaa5a4740))

## [2.2.0](https://github.com/Diaszano/workflows/compare/v2.1.2...v2.2.0) (2026-12-17)

### Features

* add a reusable workflow that publishes to GitHub Pages ([#6](https://github.com/Diaszano/workflows/issues/6)) ([0f98b08](https://github.com/Diaszano/workflows/commit/0f98b085f84ba6e0b3b5eccb4b0fdcdad1237814))

## [2.1.2](https://github.com/Diaszano/workflows/compare/v2.1.1...v2.1.2) (2026-12-17)

### Bug Fixes

* accept the long titles Dependabot writes for its pull requests ([#5](https://github.com/Diaszano/workflows/issues/5)) ([091b833](https://github.com/Diaszano/workflows/commit/091b833ad486060483448acd4fbdb89df4b2d573))

## [2.1.1](https://github.com/Diaszano/workflows/compare/v2.1.0...v2.1.1) (2026-12-17)

### Bug Fixes

* update the pull requests waiting to merge after a release ([#4](https://github.com/Diaszano/workflows/issues/4)) ([3f9de97](https://github.com/Diaszano/workflows/commit/3f9de9763b013d4ea1457675462ff7b3703278c2))

## [2.1.0](https://github.com/Diaszano/workflows/compare/v2.0.1...v2.1.0) (2026-12-17)

### Features

* merge Dependabot and mise tools pull requests automatically ([#3](https://github.com/Diaszano/workflows/issues/3)) ([a2c29b3](https://github.com/Diaszano/workflows/commit/a2c29b3b4ca726c772d7545be86422a6369a54d9))

## [2.0.1](https://github.com/Diaszano/workflows/compare/v2.0.0...v2.0.1) (2026-12-17)

### Bug Fixes

* **deps:** bump the actions group across 1 directory with 9 updates ([#2](https://github.com/Diaszano/workflows/issues/2)) ([8f5e097](https://github.com/Diaszano/workflows/commit/8f5e097081a7d2c8ec419172fddf15e44bddaa16))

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
