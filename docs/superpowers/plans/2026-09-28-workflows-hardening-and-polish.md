# Workflows Hardening and Polish Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Polish and harden the 3 reusable workflows (`tauri-ci.yml`, `platformio-ci.yml`, `pre-commit-ci.yml`) by resolving the minor deferred items from the SDD progress ledger before the v1.0.0 release.

**Architecture:** Enhance package manager resolution in `tauri-ci.yml` (Corepack for pnpm/yarn), add robust firmware size execution with configurable commands and non-zero exit handling in `platformio-ci.yml`, and harden `shfmt` multi-architecture binary downloads in `pre-commit-ci.yml`.

**Tech Stack:** GitHub Actions (`workflow_call`), Bash, Python 3.11, PyYAML.

**Spec:** [`docs/superpowers/specs/2026-09-26-centralized-workflows-expansion-design.md`](file:///home/diaszano/Documentos/GitHub/workflows/docs/superpowers/specs/2026-09-26-centralized-workflows-expansion-design.md)

## Global Constraints

- All workflows must maintain `workflow_call` trigger and least-privilege `permissions: contents: read`.
- Retain full backward compatibility with default parameter values.
- No secrets or credentials hardcoded.
- All modified YAML files must pass syntax validation via PyYAML.

---

### Task 1: Enable Corepack and pnpm Support in `tauri-ci.yml`

**Files:**
- Modify: `.github/workflows/tauri-ci.yml:85-110`
- Test: YAML syntax validation

**Interfaces:**
- Consumes: `inputs.package-manager` ("npm", "pnpm", "yarn").
- Produces: Reliable dependency installation for pnpm/yarn without runner environment discrepancies.

- [x] **Step 1: Update `.github/workflows/tauri-ci.yml`**

Add a step to activate Corepack when `package-manager` is `pnpm` or `yarn` prior to running dependency install.

In `.github/workflows/tauri-ci.yml`, update the steps around Node.js setup and dependency installation:

```yaml
      - name: Enable Corepack (pnpm / yarn)
        if: inputs.package-manager == 'pnpm' || inputs.package-manager == 'yarn'
        run: corepack enable

      - name: Set up Node.js
        uses: actions/setup-node@v4
        with:
          node-version: ${{ inputs.node-version }}
          cache: ${{ inputs.package-manager }}

      - name: Install frontend dependencies
        shell: bash
        run: |
          if [ "${{ inputs.package-manager }}" = "pnpm" ]; then
            pnpm install --frozen-lockfile
          elif [ "${{ inputs.package-manager }}" = "yarn" ]; then
            yarn install --frozen-lockfile
          else
            npm ci
          fi
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/tauri-ci.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/tauri-ci.yml
git commit -m "fix(tauri-ci): enable corepack for pnpm and yarn package managers"
```

---

### Task 2: Harden Firmware Size Inspection in `platformio-ci.yml`

**Files:**
- Modify: `.github/workflows/platformio-ci.yml:65-80, 135-141`
- Test: YAML syntax validation

**Interfaces:**
- Consumes: `inputs.check-firmware-size` (boolean), new input `inputs.firmware-size-command` (string, default: "").
- Produces: Deterministic size reporting allowing callers to specify custom size targets or inspect `pio run -t size` without silently swallowing exit failures when a custom command is provided.

- [x] **Step 1: Update `.github/workflows/platformio-ci.yml`**

Add input `firmware-size-command` under inputs:
```yaml
      firmware-size-command:
        description: "Custom command to inspect firmware size (defaults to pio run -t size with make size fallback)"
        required: false
        type: string
        default: ""
```

And update the size check step to:
```yaml
      - name: Check firmware size
        if: inputs.check-firmware-size
        shell: bash
        env:
          PIO_ENV: ${{ inputs.pio-env }}
          CUSTOM_SIZE_CMD: ${{ inputs.firmware-size-command }}
        run: |
          if [ -n "$CUSTOM_SIZE_CMD" ]; then
            echo "Running custom size command: $CUSTOM_SIZE_CMD"
            eval "$CUSTOM_SIZE_CMD"
          else
            echo "Inspecting PlatformIO firmware size for environment: $PIO_ENV"
            pio run -e "$PIO_ENV" -t size || make size || echo "::warning::Firmware size check failed or target unavailable"
          fi
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/platformio-ci.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/platformio-ci.yml
git commit -m "fix(platformio-ci): allow custom firmware size command and structured warning fallback"
```

---

### Task 3: Harden Multi-Arch `shfmt` Download in `pre-commit-ci.yml`

**Files:**
- Modify: `.github/workflows/pre-commit-ci.yml:55-70`
- Test: YAML syntax validation

**Interfaces:**
- Consumes: `inputs.install-extra-tools` (boolean).
- Produces: Safe multi-architecture binary acquisition for `shfmt` supporting `x86_64` (`amd64`) and `aarch64` (`arm64`), validating the downloaded executable.

- [x] **Step 1: Update `.github/workflows/pre-commit-ci.yml`**

Refine the `Install extra tools` step:
```yaml
      - name: Install extra tools
        if: inputs.install-extra-tools
        shell: bash
        run: |
          if ! command -v shellcheck >/dev/null 2>&1; then
            echo "Installing shellcheck..."
            sudo apt-get update && sudo apt-get install -y shellcheck
          fi
          if ! command -v shfmt >/dev/null 2>&1; then
            echo "Installing shfmt..."
            ARCH="$(uname -m)"
            case "$ARCH" in
              x86_64) SHFMT_ARCH="amd64" ;;
              aarch64|arm64) SHFMT_ARCH="arm64" ;;
              *) SHFMT_ARCH="" ;;
            esac
            if [ -n "$SHFMT_ARCH" ]; then
              SHFMT_URL="https://github.com/mvdan/sh/releases/download/v3.8.0/shfmt_v3.8.0_linux_${SHFMT_ARCH}"
              if sudo curl -fsSL "$SHFMT_URL" -o /usr/local/bin/shfmt && sudo chmod +x /usr/local/bin/shfmt; then
                echo "shfmt installed successfully: $(shfmt --version 2>/dev/null || echo 'ready')"
              else
                echo "::warning::Failed to download shfmt from GitHub releases, pre-commit will run without global shfmt"
              fi
            else
              echo "::warning::Unsupported architecture ($ARCH) for automated shfmt download"
            fi
          fi
```

- [x] **Step 2: Validate YAML syntax**

Run:
```bash
python3 -c "import yaml; yaml.safe_load(open('.github/workflows/pre-commit-ci.yml'))"
```
Expected: Exit code 0.

- [x] **Step 3: Commit**

```bash
git add .github/workflows/pre-commit-ci.yml
git commit -m "fix(pre-commit-ci): support multi-arch shfmt download with verification"
```

---

### Task 4: Full Repository Verification and Push

**Files:**
- Test: All `.github/workflows/*.yml`

- [x] **Step 1: Run comprehensive YAML validation**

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
Expected: Clean exit code 0.

- [x] **Step 2: Push changes to main**

```bash
git push origin main
```
Expected: Push succeeds and triggers CI run on GitHub.
