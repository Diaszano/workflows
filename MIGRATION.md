# 🗺️ Guia Completo de Migração e Transição

Este guia detalha como migrar cada um dos seus repositórios em `/home/diaszano/Documentos/GitHub/` para consumir este repositório centralizado (`Diaszano/workflows`).

---

## 1. `modbear` & `bufbear` (VS Code Extensions)

Ambos os projetos compartilham quase 95% do código de pipeline e scripts de release.

### Arquivos que podem ser excluídos nos repositórios:
- `.github/scripts/validate-commits.sh` (substituído por `commit-lint.yml`)
- `.github/scripts/resolve-release-tag.sh` (incorporado no `node-release.yml`)
- `.github/workflows/release.yml` (não é mais necessário localmente)

### 🔹 Novo `.github/workflows/pr-title.yml`
Substitua o arquivo antigo por:
```yaml
name: PR Title

on:
  pull_request:
    types: [opened, edited, synchronize, reopened]

permissions:
  contents: read
  pull-requests: read

jobs:
  validate:
    uses: Diaszano/workflows/.github/workflows/pr-title.yml@main
```
> **Benefício**: Não roda mais `npm ci` pesado apenas para testar uma string de título de PR! Validação cai de ~40s para ~5s.

### 🔹 Novo `.github/workflows/ci.yml`
Substitua o arquivo antigo por:
```yaml
name: CI

on:
  pull_request:
    branches: [main, dev]
  push:
    branches: [main, dev]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  dependency-review:
    uses: Diaszano/workflows/.github/workflows/dependency-review.yml@main

  commitlint:
    uses: Diaszano/workflows/.github/workflows/commit-lint.yml@main
    with:
      enforce-branch-policy: true
      target-branch: "main"
      allowed-source-branches: "dev,development"

  pipeline:
    uses: Diaszano/workflows/.github/workflows/node-ci.yml@main
    with:
      node-version: "24"
      run-lint: true
      run-format-check: true
      run-typecheck: true
      run-test: true
      test-command: "npm run test:unit"
      run-xvfb: true
      xvfb-command: "npm run test:extension"
      run-test-release: true
      run-build: true
      build-command: "npm run package:vsix"
      run-package-contract: true
      package-contract-command: "npm run test:package"

  release:
    if: github.event_name == 'push' && (github.ref == 'refs/heads/main' || github.ref == 'refs/heads/dev')
    needs: [commitlint, pipeline]
    permissions:
      contents: write
      packages: write
    uses: Diaszano/workflows/.github/workflows/node-release.yml@main
    with:
      node-version: "24"
      publish-vsce: true
      vsix-package-path: "modbear-{version}.vsix" # ou bufbear-{version}.vsix
    secrets:
      VSCE_PAT: ${{ secrets.VSCE_PAT }}
```

---

## 2. `watchman` (Node.js + Docker Multi-Arch + Trivy)

### Arquivos que podem ser excluídos:
- `.github/scripts/validate-commits.sh`
- `.github/scripts/resolve-release-tag.sh`
- `.github/workflows/release.yml`

### 🔹 Novo `.github/workflows/pr-title.yml`
```yaml
name: PR Title

on:
  pull_request:
    types: [opened, edited, synchronize, reopened]

permissions:
  contents: read
  pull-requests: read

jobs:
  validate:
    uses: Diaszano/workflows/.github/workflows/pr-title.yml@main
```

### 🔹 Novo `.github/workflows/ci.yml`
```yaml
name: CI

on:
  pull_request:
    branches: [main, dev]
  push:
    branches: [main, dev]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  dependency-review:
    uses: Diaszano/workflows/.github/workflows/dependency-review.yml@main

  commitlint:
    uses: Diaszano/workflows/.github/workflows/commit-lint.yml@main
    with:
      enforce-branch-policy: true
      target-branch: "main"
      allowed-source-branches: "dev,development"

  build-test:
    uses: Diaszano/workflows/.github/workflows/node-ci.yml@main
    with:
      node-version: "24"
      run-lint: true
      run-format-check: true
      run-test: true
      test-command: "npm test"
      run-test-release: true
      run-build: true
      build-command: "npm run build"

  release-semantic:
    if: github.event_name == 'push' && (github.ref == 'refs/heads/main' || github.ref == 'refs/heads/dev')
    needs: [commitlint, build-test]
    permissions:
      contents: write
      packages: write
    uses: Diaszano/workflows/.github/workflows/node-release.yml@main
    with:
      node-version: "24"

  docker-publish:
    if: github.event_name == 'push' && (github.ref == 'refs/heads/main' || github.ref == 'refs/heads/dev')
    needs: [release-semantic]
    permissions:
      contents: write
      packages: write
    uses: Diaszano/workflows/.github/workflows/docker-build-push.yml@main
    with:
      image-name: "watchman"
      version: ${{ needs.release-semantic.outputs.version }}
      is-release: ${{ needs.release-semantic.outputs.published == 'true' }}
      platforms: "linux/amd64,linux/arm64"
      scan-trivy: true
      generate-sbom: true
    secrets:
      DOCKERHUB_USERNAME: ${{ secrets.DOCKERHUB_USERNAME }}
      DOCKERHUB_TOKEN: ${{ secrets.DOCKERHUB_TOKEN }}
```

---

## 3. `awesome-antigravity-skills` & `awesome-opencode-agents`

Ambos continham um script bash inline idêntico de 82 linhas.

### 🔹 Novo `.github/workflows/enforce-plugin-version-bump.yml`
Substitua as 82 linhas em ambos por:
```yaml
name: Enforce Plugin Version Bump

on:
  pull_request:
    paths:
      - "categories/**"
      - ".claude-plugin/marketplace.json"
  workflow_dispatch:

permissions:
  contents: read

jobs:
  validate:
    uses: Diaszano/workflows/.github/workflows/plugin-marketplace-check.yml@main
```

---

## 4. `bearm` (Go CLI + GoReleaser + Syft + Cosign + Homebrew)

### 🔹 Novo `.github/workflows/ci.yml`
```yaml
name: CI

on:
  push:
    branches: ["**"]
  pull_request:

permissions:
  contents: read

jobs:
  go-ci:
    uses: Diaszano/workflows/.github/workflows/go-ci.yml@main
    with:
      go-version: "stable"
      run-fmt-check: true
      run-vet: true
      run-tests: true
      run-race: true
      run-lint: true
      run-vulncheck: true
      run-snapshot: true
```

### 🔹 Novo `.github/workflows/release.yml`
```yaml
name: Release

on:
  push:
    tags:
      - "v*"

permissions:
  contents: write
  id-token: write
  attestations: write

jobs:
  release:
    uses: Diaszano/workflows/.github/workflows/go-release.yml@main
    with:
      go-version: "stable"
      goreleaser-version: "~> v2"
      require-homebrew-token: true
    secrets:
      HOMEBREW_TAP_GITHUB_TOKEN: ${{ secrets.HOMEBREW_TAP_GITHUB_TOKEN }}
```

### 🔹 Novo `.github/workflows/security.yml`
```yaml
name: Security

on:
  pull_request:
  push:
    branches: [main]
  schedule:
    - cron: "17 8 * * 1"

permissions:
  contents: read
  security-events: write

jobs:
  security:
    uses: Diaszano/workflows/.github/workflows/security-scan.yml@main
    with:
      scan-secrets: false
      run-codeql: true
      codeql-languages: "go"
```

---

## 5. `orange-pi-zero-3` (Ansible & Infraestrutura)

### 🔹 Novo `.github/workflows/ci.yml`
```yaml
name: Server as Code CI

on:
  push:
    branches: [ main, master ]
  pull_request:
    branches: [ main, master ]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  ansible-pipeline:
    uses: Diaszano/workflows/.github/workflows/ansible-ci.yml@main
    with:
      python-version: "3.11"
      run-secret-scan: true
      run-yaml-check: true
      run-shellcheck: true
      run-ansible-syntax: true
      run-ansible-lint: true
      playbooks-glob: "playbooks/*.yml"
      mock-secrets-source: "inventory/group_vars/secrets.yml.example"
      mock-secrets-target: "inventory/group_vars/secrets.yml"
```

---

## 6. `pratoo` (Android / Kotlin)

### 🔹 Novo `.github/workflows/commits.yml`
```yaml
name: Conventional Commits

on:
  pull_request:
    types: [opened, synchronize, reopened]

permissions:
  contents: read
  pull-requests: read

jobs:
  validate:
    uses: Diaszano/workflows/.github/workflows/commit-lint.yml@main
    with:
      enforce-branch-policy: false
```

### 🔹 Novo `.github/workflows/build.yml`
```yaml
name: CI

on:
  push:
    branches: [main, "feature/**", "fix/**"]
    paths-ignore: ["**.md", "docs/**"]
  pull_request:
    branches: [main]
    paths-ignore: ["**.md", "docs/**"]

permissions:
  contents: read

concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  build:
    uses: Diaszano/workflows/.github/workflows/android-ci.yml@main
    with:
      java-version: "17"
      run-ktlint: true
      run-android-lint: true
      run-unit-tests: true
      run-assemble-debug: true
```

---

## 7. `beartop` (Desktop App Tauri 2.0 + Rust + Vite)

Aplicação desktop construída com Tauri 2.0, Rust, Vite e Tailwind CSS.

### 🔹 Novo `.github/workflows/ci.yml`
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
    uses: Diaszano/workflows/.github/workflows/tauri-ci.yml@main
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

---

## 8. `sdpro` (Firmware ESP8266 + PlatformIO + C++17 + Python + Web)

Firmware embarcado para ESP8266 com suíte de testes de host em C++17, testes Python, geração de headers Web e compilação PlatformIO.

### 🔹 Novo `.github/workflows/ci.yml`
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
    uses: Diaszano/workflows/.github/workflows/platformio-ci.yml@main
    with:
      python-version: "3.11"
      pio-env: "sdpro"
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

---

## 9. `NerdFonts` (Shell Scripts & Pre-commit Hooks)

Repositório de automação e manipulação de fontes com ganchos de Pre-commit, ShellCheck e shfmt.

### 🔹 Novo `.github/workflows/ci.yml`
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
    uses: Diaszano/workflows/.github/workflows/pre-commit-ci.yml@main
    with:
      python-version: "3.11"
      config-file: ".pre-commit-config.yaml"
      install-extra-tools: true
      run-all-files: true
```

---

## 10. `awesome-codex-agents` (Catálogo de Agentes Codex & CLI Installer)

Substitui o pipeline anterior de 82 linhas por uma chamada concisa do `agent-validator.yml`, validando frontmatter YAML, links locais no `README.md` e testando o script instalador.

### 🔹 Novo `.github/workflows/validate-agents.yml`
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
    uses: Diaszano/workflows/.github/workflows/agent-validator.yml@main
    with:
      python-version: "3.11"
      categories-dir: "categories"
      min-agent-count: 158
      validate-frontmatter: true
      validate-readme-links: true
      test-installer-script: true
      installer-script-path: "./install-agents.sh"
```

---

## 💡 Próximos Passos Sugeridos

1. **Commit e Push deste Repositório**:
   Faça commit e envie para `Diaszano/workflows` na branch `main`.
2. **Tag de Release Inicial**:
   Gere uma tag `v1.0.0` e release no GitHub se preferir pinar os repositórios em `@v1` em vez de `@main`.
3. **Migração Gradual**:
   Comece migrando repositórios menores (ex: `awesome-antigravity-skills`, `awesome-opencode-agents`, `awesome-codex-agents` e `NerdFonts`), depois migre `modbear`/`bufbear`, `beartop`, `sdpro` e por fim `watchman` e `bearm`.
