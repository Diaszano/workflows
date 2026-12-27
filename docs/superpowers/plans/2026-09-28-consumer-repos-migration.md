# Consumer Repositories Migration Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Migrate 4 downstream consumer repositories (`catalogo-agentes`, `NerdFonts`, `app-desktop`, `app-firmware`) to consume centralized reusable workflows from `Diaszano/workflows@v1`.

**Architecture:** Replace monolithic and missing CI configurations with concise caller workflows referencing `Diaszano/workflows/.github/workflows/<workflow>.yml@v1`, maintaining least-privilege permissions, concurrency cancellation, and branch filters.

**Tech Stack:** GitHub Actions (`workflow_call`), Python, PyYAML, Git.

**Spec:** [`MIGRATION.md`](file:///home/diaszano/Documentos/GitHub/workflows/MIGRATION.md), [`SPEC.md`](file:///home/diaszano/Documentos/GitHub/workflows/SPEC.md)

## Global Constraints

- Caller workflows must strictly declare `permissions: contents: read`.
- All callers pin to `@v1` (major version alias) for seamless patch upgrades without breaking changes.
- Concurrency group `concurrency: group: ${{ github.workflow }}-${{ github.ref }}, cancel-in-progress: true` must be specified on multi-branch workflows.
- All new and modified caller workflow files must pass YAML syntax validation.

---

### Task 1: Migrate `catalogo-agentes`

**Files:**
- Modify: `/home/diaszano/Documentos/GitHub/catalogo-agentes/.github/workflows/validate-agents.yml`
- Test: YAML syntax parse test

**Interfaces:**
- Consumes: `Diaszano/workflows/.github/workflows/agent-validator.yml@v1`.
- Produces: 70% code reduction in repository CI while preserving frontmatter, link integrity, and installer smoke tests.

- [x] **Step 1: Replace `.github/workflows/validate-agents.yml`**

Write the updated content to `/home/diaszano/Documentos/GitHub/catalogo-agentes/.github/workflows/validate-agents.yml`:

```yaml
name: Validate Codex Agents

on:
  push:
    branches: [main]
  pull_request:
    branches: [main]
  workflow_dispatch:

permissions:
  contents: read

jobs:
  validate:
    uses: Diaszano/workflows/.github/workflows/agent-validator.yml@v1
    with:
      python-version: "3.11"
      categories-dir: "categories"
      min-agent-count: 158
      validate-frontmatter: true
      validate-readme-links: true
      test-installer-script: true
      installer-script-path: "./install-agents.sh"
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('/home/diaszano/Documentos/GitHub/catalogo-agentes/.github/workflows/validate-agents.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit in `catalogo-agentes`**

Run:
```bash
git -C /home/diaszano/Documentos/GitHub/catalogo-agentes add .github/workflows/validate-agents.yml
git -C /home/diaszano/Documentos/GitHub/catalogo-agentes commit -m "ci: adopt centralized agent-validator workflow from Diaszano/workflows@v1"
```
Expected: Clean commit created on branch `main`.

---

### Task 2: Migrate `NerdFonts`

**Files:**
- Create: `/home/diaszano/Documentos/GitHub/NerdFonts/.github/workflows/ci.yml`
- Test: YAML syntax parse test

**Interfaces:**
- Consumes: `Diaszano/workflows/.github/workflows/pre-commit-ci.yml@v1`.
- Produces: Automated pre-commit hook runs on pull requests and pushes across `main`, `dev`, and `master`.

- [x] **Step 1: Create `.github/workflows/ci.yml` in `NerdFonts`**

Write the caller workflow to `/home/diaszano/Documentos/GitHub/NerdFonts/.github/workflows/ci.yml`:

```yaml
name: CI

on:
  push:
    branches: [main, dev, master]
  pull_request:
    branches: [main, dev, master]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  pre-commit:
    uses: Diaszano/workflows/.github/workflows/pre-commit-ci.yml@v1
    with:
      python-version: "3.11"
      config-file: ".pre-commit-config.yaml"
      install-extra-tools: true
      run-all-files: true
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('/home/diaszano/Documentos/GitHub/NerdFonts/.github/workflows/ci.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit in `NerdFonts`**

Run:
```bash
git -C /home/diaszano/Documentos/GitHub/NerdFonts add .github/workflows/ci.yml
git -C /home/diaszano/Documentos/GitHub/NerdFonts commit -m "ci: adopt centralized pre-commit-ci workflow from Diaszano/workflows@v1"
```
Expected: Clean commit created.

---

### Task 3: Migrate `app-desktop`

**Files:**
- Create: `/home/diaszano/Documentos/GitHub/app-desktop/.github/workflows/ci.yml`
- Test: YAML syntax parse test

**Interfaces:**
- Consumes: `Diaszano/workflows/.github/workflows/tauri-ci.yml@v1`.
- Produces: End-to-end Tauri desktop CI validating formatting, clippy, unit tests, frontend build, and Tauri compilation.

- [x] **Step 1: Create `.github/workflows/ci.yml` in `app-desktop`**

Write the caller workflow to `/home/diaszano/Documentos/GitHub/app-desktop/.github/workflows/ci.yml`:

```yaml
name: CI

on:
  push:
    branches: [main, dev]
  pull_request:
    branches: [main, dev]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  tauri-ci:
    uses: Diaszano/workflows/.github/workflows/tauri-ci.yml@v1
    with:
      runner-os: "ubuntu-latest"
      node-version: "24"
      package-manager: "npm"
      rust-toolchain: "stable"
      src-tauri-path: "src-tauri"
      run-rustfmt: true
      run-clippy: true
      run-tests: true
      run-frontend-build: true
      frontend-build-command: "npm run build"
      run-tauri-build: true
      tauri-build-command: "npx tauri build --no-bundle"
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('/home/diaszano/Documentos/GitHub/app-desktop/.github/workflows/ci.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit in `app-desktop`**

Run:
```bash
git -C /home/diaszano/Documentos/GitHub/app-desktop add .github/workflows/ci.yml
git -C /home/diaszano/Documentos/GitHub/app-desktop commit -m "ci: adopt centralized tauri-ci workflow from Diaszano/workflows@v1"
```
Expected: Clean commit created.

---

### Task 4: Migrate `app-firmware`

**Files:**
- Create: `/home/diaszano/Documentos/GitHub/app-firmware/.github/workflows/ci.yml`
- Test: YAML syntax parse test

**Interfaces:**
- Consumes: `Diaszano/workflows/.github/workflows/platformio-ci.yml@v1`.
- Produces: Embedded firmware CI testing C++ host binaries, Python tests, web assets generation, and PlatformIO compilation.

- [x] **Step 1: Create `.github/workflows/ci.yml` in `app-firmware`**

Write the caller workflow to `/home/diaszano/Documentos/GitHub/app-firmware/.github/workflows/ci.yml`:

```yaml
name: CI

on:
  push:
    branches: [main, dev]
  pull_request:
    branches: [main, dev]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  platformio-ci:
    uses: Diaszano/workflows/.github/workflows/platformio-ci.yml@v1
    with:
      python-version: "3.11"
      pio-env: "app-firmware"
      requirements-file: "requirements-dev.txt"
      run-host-tests: true
      host-tests-command: "make test-host"
      run-python-tests: true
      python-tests-command: "make test-py"
      run-web-tests: true
      web-tests-command: "make test-web"
      node-version: "24"
      generate-web-assets: true
      generate-web-assets-command: "make embed-web"
      run-pio-build: true
      check-firmware-size: true
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('/home/diaszano/Documentos/GitHub/app-firmware/.github/workflows/ci.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit in `app-firmware`**

Run:
```bash
git -C /home/diaszano/Documentos/GitHub/app-firmware add .github/workflows/ci.yml
git -C /home/diaszano/Documentos/GitHub/app-firmware commit -m "ci: adopt centralized platformio-ci workflow from Diaszano/workflows@v1"
```
Expected: Clean commit created.

---

### Task 5: Cross-Repo Verification & Audit

**Files:**
- Test: All migrated repositories

- [x] **Step 1: Run comprehensive cross-repo YAML check**

Run:
```bash
python3 -c "
import yaml, sys

repos = [
    '/home/diaszano/Documentos/GitHub/catalogo-agentes/.github/workflows/validate-agents.yml',
    '/home/diaszano/Documentos/GitHub/NerdFonts/.github/workflows/ci.yml',
    '/home/diaszano/Documentos/GitHub/app-desktop/.github/workflows/ci.yml',
    '/home/diaszano/Documentos/GitHub/app-firmware/.github/workflows/ci.yml'
]

errors = 0
for fpath in repos:
    try:
        with open(fpath, 'r') as fh:
            yaml.safe_load(fh)
        print(f'OK: {fpath}')
    except Exception as e:
        print(f'ERROR: {fpath} -> {e}')
        errors += 1

if errors > 0:
    sys.exit(1)
print('All consumer workflows verified successfully.')
"
```
Expected: Output showing `OK` for all 4 workflows.

- [x] **Step 2: Check git status across all 4 repositories**

Run:
```bash
for r in catalogo-agentes NerdFonts app-desktop app-firmware; do
  echo \"=== $r ===\"
  git -C \"/home/diaszano/Documentos/GitHub/$r\" log -n 1 --oneline
done
```
Expected: Latest commit on each repo reflects the migration.
