# Centralized CI/CD Workflows Expansion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implement 4 new reusable GitHub Actions workflows (`tauri-ci.yml`, `platformio-ci.yml`, `pre-commit-ci.yml`, `agent-validator.yml`) and update centralized documentation (`SPEC.md`, `MIGRATION.md`, `README.md`) in `Diaszano/workflows`.

**Architecture:** Reusable workflows triggered by `workflow_call` with least-privilege security model (`contents: read`), comprehensive input parameterization, robust caching, and integrated local YAML verification.

**Tech Stack:** GitHub Actions (`workflow_call`), Python 3.11 (`yaml-lint`, PyYAML), ShellCheck, Rust/Cargo/Tauri, PlatformIO, Pre-commit.

**Spec:** [`docs/superpowers/specs/2026-09-26-centralized-workflows-expansion-design.md`](file:///home/diaszano/Documentos/GitHub/workflows/docs/superpowers/specs/2026-09-26-centralized-workflows-expansion-design.md)

## Global Constraints

- All workflows must use `workflow_call` as trigger.
- Base permissions on every workflow must strictly be `permissions: contents: read`.
- Actions pinned to stable versions (`actions/checkout@v4`, `actions/setup-node@v4`, `actions/setup-python@v5`, `Swatinem/rust-cache@v2`).
- No hardcoded secrets, tokens, or repo-specific paths.
- All new files must pass the repository YAML lint test.

---

### Task 1: Create `tauri-ci.yml`

**Files:**
- Create: `.github/workflows/tauri-ci.yml`
- Test: Python YAML parse test

**Interfaces:**
- Consumes: `workflow_call` inputs (`node-version`, `rust-toolchain`, `src-tauri-path`, `system-dependencies`, `run-rustfmt`, `run-clippy`, `run-tests`, `run-frontend-build`, `run-tauri-build`).
- Produces: GitHub Actions check runs for Tauri Desktop applications (`app-desktop`).

- [x] **Step 1: Write `.github/workflows/tauri-ci.yml`**

Create the workflow with jobs or steps for system dependencies, Node/Rust toolchains, caching, format check, clippy, unit tests, frontend build, and `tauri build --no-bundle`.

- [x] **Step 2: Validate YAML syntax**

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/tauri-ci.yml'))"`
Expected: Clean exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/tauri-ci.yml
git commit -m "feat(ci): add reusable tauri-ci workflow"
```

---

### Task 2: Create `platformio-ci.yml`

**Files:**
- Create: `.github/workflows/platformio-ci.yml`
- Test: Python YAML parse test

**Interfaces:**
- Consumes: `workflow_call` inputs (`python-version`, `pio-env`, `requirements-file`, `run-host-tests`, `run-python-tests`, `run-web-tests`, `generate-web-assets`, `run-pio-build`, `check-firmware-size`).
- Produces: GitHub Actions check runs for PlatformIO firmware applications (`app-firmware`).

- [x] **Step 1: Write `.github/workflows/platformio-ci.yml`**

Implement steps for caching PlatformIO core/platforms (`~/.platformio`), pip cache, running host tests, python tests, web asset embedding/testing, and firmware compilation.

- [x] **Step 2: Validate YAML syntax**

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/platformio-ci.yml'))"`
Expected: Clean exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/platformio-ci.yml
git commit -m "feat(ci): add reusable platformio-ci workflow"
```

---

### Task 3: Create `pre-commit-ci.yml`

**Files:**
- Create: `.github/workflows/pre-commit-ci.yml`
- Test: Python YAML parse test

**Interfaces:**
- Consumes: `workflow_call` inputs (`python-version`, `config-file`, `install-extra-tools`, `extra-args`, `run-all-files`).
- Produces: GitHub Actions check runs for repositories utilizing pre-commit (`NerdFonts`).

- [x] **Step 1: Write `.github/workflows/pre-commit-ci.yml`**

Implement steps for Python setup, pre-commit installation, `~/.cache/pre-commit` caching, optional installation of `shellcheck`/`shfmt`, and execution of `pre-commit run --all-files`.

- [x] **Step 2: Validate YAML syntax**

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/pre-commit-ci.yml'))"`
Expected: Clean exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/pre-commit-ci.yml
git commit -m "feat(ci): add reusable pre-commit-ci workflow"
```

---

### Task 4: Create `agent-validator.yml`

**Files:**
- Create: `.github/workflows/agent-validator.yml`
- Test: Python YAML parse test

**Interfaces:**
- Consumes: `workflow_call` inputs (`python-version`, `categories-dir`, `min-agent-count`, `validate-frontmatter`, `validate-readme-links`, `test-installer-script`, `installer-script-path`).
- Produces: GitHub Actions check runs for agent repositories (`catalogo-agentes`).

- [x] **Step 1: Write `.github/workflows/agent-validator.yml`**

Implement validation steps: setup Python, validate frontmatter/metadata of agents, validate README link integrity, and smoke-test shell installer scripts.

- [x] **Step 2: Validate YAML syntax**

Run: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/agent-validator.yml'))"`
Expected: Clean exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/agent-validator.yml
git commit -m "feat(ci): add reusable agent-validator workflow"
```

---

### Task 5: Update Centralized Documentation (`SPEC.md`, `MIGRATION.md`, `README.md`)

**Files:**
- Modify: `SPEC.md`
- Modify: `MIGRATION.md`
- Modify: `README.md`

**Interfaces:**
- Consumes: New workflow contracts and input parameters defined in Tasks 1-4.
- Produces: Comprehensive guide and migration instructions for all 17 repositories.

- [x] **Step 1: Update `SPEC.md`**

Add sections 3.13 (`tauri-ci.yml`), 3.14 (`platformio-ci.yml`), 3.15 (`pre-commit-ci.yml`), and 3.16 (`agent-validator.yml`). Update Mermaid architecture diagram and rollout matrix.

- [x] **Step 2: Update `MIGRATION.md`**

Add migration recipes and caller workflow examples for `app-desktop`, `app-firmware`, `NerdFonts`, and `catalogo-agentes`.

- [x] **Step 3: Update `README.md`**

Update the catalog table to list all 16 reusable workflows, adding description and quick links.

- [x] **Step 4: Commit**

```bash
git add SPEC.md MIGRATION.md README.md
git commit -m "docs: update SPEC, MIGRATION and README with new reusable workflows"
```

---

### Task 6: Full Repository Self-Validation

**Files:**
- Test: `.github/workflows/*.yml`

- [x] **Step 1: Run comprehensive YAML validation script**

Run:
```bash
python3 -c "
import yaml, glob, sys
files = glob.glob('.github/**/*.yml', recursive=True) + glob.glob('actions/**/*.yml', recursive=True)
errors = 0
for fpath in files:
    try:
        with open(fpath, 'r') as f:
            list(yaml.safe_load_all(f))
    except Exception as e:
        print(f'Error in {fpath}: {e}')
        errors += 1
if errors > 0: sys.exit(1)
print(f'Verified {len(files)} workflow YAML files successfully.')
"
```
Expected: Clean output verifying all workflow YAML files.

- [x] **Step 2: Check git status and final summary**
