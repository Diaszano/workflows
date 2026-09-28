# Release Tagging v1.0.0 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Establish immutable versioning for `Diaszano/workflows` by publishing Git tags `v1.0.0` and major pointer `v1`, alongside a GitHub Release with full release notes.

**Architecture:** Create annotated Git tags locally on the latest commit of `main`, push to `origin`, and invoke GitHub CLI (`gh release create`) with markdown release notes summarizing all 16 centralized workflows and migration readiness.

**Tech Stack:** Git, GitHub CLI (`gh`), GitHub Releases.

**Spec:** [`SPEC.md`](file:///home/diaszano/Documentos/GitHub/workflows/SPEC.md), [`README.md`](file:///home/diaszano/Documentos/GitHub/workflows/README.md)

## Global Constraints

- Tag names must strictly be `v1.0.0` (semver) and `v1` (major alias).
- Tags must point to the verified, green commit on `main`.
- Release notes must list the full catalog of 16 workflows and caller syntax.
- Ensure tags are pushed to `origin` so downstream repositories can immediately pin `@v1` or `@v1.0.0`.

---

### Task 1: Create Annotated Git Tags Locally

**Files:**
- Repository: `Diaszano/workflows`

**Interfaces:**
- Consumes: Current HEAD commit on `main`.
- Produces: Annotated Git tags `v1.0.0` and `v1`.

- [x] **Step 1: Verify current git status and HEAD commit**

Run:
```bash
git status -s && git log -n 1 --oneline
```
Expected: Clean working tree on branch `main`.

- [x] **Step 2: Create annotated tags `v1.0.0` and `v1`**

Run:
```bash
git tag -a v1.0.0 -m "Release v1.0.0 - Centralized CI/CD Workflows Catalog"
git tag -a v1 -m "Release v1 - Major pointer to v1.0.0"
```
Expected: Both tags created locally with exit code 0.

- [x] **Step 3: Verify local tags**

Run:
```bash
git tag -n -l "v1*"
```
Expected: Output showing `v1` and `v1.0.0` with their annotation messages.

---

### Task 2: Push Tags to Remote Origin

**Files:**
- Repository: `Diaszano/workflows`

**Interfaces:**
- Consumes: Local tags `v1.0.0` and `v1`.
- Produces: Remote tags on `github.com/Diaszano/workflows`.

- [x] **Step 1: Push tags using git push**

Run:
```bash
git push origin v1.0.0 v1
```
Expected: Git pushes new tags to remote repository successfully.

- [x] **Step 2: Verify tags on remote**

Run:
```bash
git ls-remote --tags origin "v1*"
```
Expected: Remote references listed for `refs/tags/v1.0.0` and `refs/tags/v1`.

---

### Task 3: Create GitHub Release with Detailed Notes

**Files:**
- Release: GitHub Release `v1.0.0`

**Interfaces:**
- Consumes: Tag `v1.0.0` on GitHub.
- Produces: Published GitHub Release with full workflow documentation and release changelog.

- [x] **Step 1: Draft and publish the release via GitHub CLI**

Run:
```bash
gh release create v1.0.0 \
  --title "v1.0.0 - Centralized CI/CD Reusable Workflows" \
  --notes "## 🚀 Centralized Workflows v1.0.0

First official release of **Diaszano/workflows**, providing a unified, secure, and standardized CI/CD catalog across 17+ repositories.

### 📦 Included Reusable Workflows (16 total):

#### Core Code & Quality
- \`go-ci.yml\`: Go builds, tests, coverage, golangci-lint, cross-compilation.
- \`go-release.yml\`: GoReleaser integration and binary releases.
- \`node-ci.yml\`: Node.js builds, tests, xvfb for VS Code extensions, VSIX packaging.
- \`node-release.yml\`: Automated releases and VS Code Marketplace (vsce) publishing.
- \`android-ci.yml\`: Android Gradle builds, lint, and unit tests.
- \`ansible-ci.yml\`: Ansible playbook syntax, ansible-lint, and molecule tests.
- \`docker-build-push.yml\`: Multi-arch Docker builds with Buildx, Trivy security scanning, and GHCR publishing.

#### Governance, Security & PR Validation
- \`commit-lint.yml\`: Conventional commits validation and branch protection policies.
- \`dependency-review.yml\`: GitHub Dependency Review for vulnerable packages.
- \`pr-title.yml\`: Lightweight, zero-dependency Conventional Commits PR title checker.
- \`security-scan.yml\`: Static code security analysis (Trivy, CodeQL, Gitleaks).
- \`plugin-marketplace-check.yml\`: Plugin manifest & marketplace integrity checks.

#### Specialized Expansion Workflows
- \`tauri-ci.yml\`: Tauri Desktop applications (Rust + Node.js + Corepack pnpm/yarn).
- \`platformio-ci.yml\`: Embedded IoT & ESP8266 firmware (PlatformIO + C++17 + Python + Web assets).
- \`pre-commit-ci.yml\`: Pre-commit multi-arch hooks with ShellCheck and shfmt.
- \`agent-validator.yml\`: AI Codex & Agent catalog validation (frontmatter, links, installer tests).

### 🔒 Security Baseline
- Least-privilege: Every reusable workflow runs strictly with \`permissions: contents: read\` by default.
- Pinned Actions: All external actions pinned to verified major releases.
- No Hardcoded Secrets: All credentials passed explicitly through \`secrets:\` or \`env:\`.

### 📖 Migration Guide
Refer to [MIGRATION.md](https://github.com/Diaszano/workflows/blob/v1.0.0/MIGRATION.md) for caller workflows recipes."
```
Expected: GitHub Release created with URL output.

- [x] **Step 2: Verify release details**

Run:
```bash
gh release view v1.0.0
```
Expected: Clean release metadata and notes displayed.
