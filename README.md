# Centralized GitHub Workflows & Composite Actions ⚡

Repositório centralizado de **Reusable Workflows** (`workflow_call`) e **Composite Actions** para padronização, otimização e governança de pipelines CI/CD dos projetos de [@Diaszano](https://github.com/Diaszano).

---

## 🎯 Por que centralizar?

- **Eliminação de Duplicação**: Reduz dezenas de cópias de scripts idênticos (`resolve-release-tag.sh`, validação de branches, scripts de marketplace, regras de commitlint).
- **Desempenho Otimizado**: Validações como PR Title e Commitlint rodam em segundos via pacotes globais/npx, sem necessidade de rodar `npm ci` completo em cada job.
- **Segurança & Boas Práticas**: Permissões mínimas de token (`permissions:` explícitas), escaneamento de credenciais (Gitleaks), dependências vulneráveis (Dependency Review), imagens Docker (Trivy) e SBOM (Syft/Cosign).
- **Manutenção Única**: Atualizações em versões de Node, Go, linters ou passos de build são feitas neste repositório e propagadas imediatamente para todos os projetos consumidores.

---

## 📦 Catálogo de Reusable Workflows (`.github/workflows/`)

| Workflow | Arquivo | Finalidade | Principais Inputs / Recursos |
| :--- | :--- | :--- | :--- |
| **PR Title** | [`.github/workflows/pr-title.yml`](.github/workflows/pr-title.yml) | Valida título do PR com Conventional Commits | `node-version` (default: 24) |
| **Commit Lint & Branch** | [`.github/workflows/commit-lint.yml`](.github/workflows/commit-lint.yml) | Valida histórico de commits e regra `dev -> main` | `enforce-branch-policy`, `target-branch`, `allowed-source-branches` |
| **Dependency Review** | [`.github/workflows/dependency-review.yml`](.github/workflows/dependency-review.yml) | Bloqueia dependências vulneráveis em PRs | `fail-on-severity`, `allow-licenses` |
| **Node.js CI** | [`.github/workflows/node-ci.yml`](.github/workflows/node-ci.yml) | CI padrão para TypeScript/Node e VS Code Extensions | `run-lint`, `run-format-check`, `run-typecheck`, `run-test`, `run-xvfb`, `run-build`, `run-package-contract` |
| **Node Release** | [`.github/workflows/node-release.yml`](.github/workflows/node-release.yml) | Semantic-release para Node/VSIX/NPM | `publish-vsce`, `vsix-package-path`, `publish-npm`, secrets: `VSCE_PAT`, `NPM_TOKEN` |
| **Docker Build & Push** | [`.github/workflows/docker-build-push.yml`](.github/workflows/docker-build-push.yml) | Multi-arch (amd64/arm64), Trivy scan, GHCR & Docker Hub, Syft SBOM | `image-name`, `platforms`, `scan-trivy`, `generate-sbom`, secrets: `DOCKERHUB_USERNAME`, `DOCKERHUB_TOKEN` |
| **Go CI** | [`.github/workflows/go-ci.yml`](.github/workflows/go-ci.yml) | CI completo para Go (fmt, vet, test -race, golangci-lint, govulncheck) | `go-version`, `run-lint`, `run-vulncheck`, `run-snapshot` |
| **Go Release** | [`.github/workflows/go-release.yml`](.github/workflows/go-release.yml) | GoReleaser + Cosign + Syft SBOM + Homebrew tap | `go-version`, `goreleaser-version`, secrets: `HOMEBREW_TAP_GITHUB_TOKEN` |
| **Security Scan** | [`.github/workflows/security-scan.yml`](.github/workflows/security-scan.yml) | Gitleaks secret scanner + GitHub CodeQL | `scan-secrets`, `run-codeql`, `codeql-languages` |
| **Plugin Marketplace** | [`.github/workflows/plugin-marketplace-check.yml`](.github/workflows/plugin-marketplace-check.yml) | Valida bump de versão em plugins e sync com `marketplace.json` | `categories-glob`, `marketplace-file` |
| **Ansible CI** | [`.github/workflows/ansible-ci.yml`](.github/workflows/ansible-ci.yml) | Validação YAML, ShellCheck, sintaxe de playbooks e ansible-lint | `playbooks-glob`, `run-secret-scan`, `run-yaml-check`, `run-shellcheck` |
| **Android CI** | [`.github/workflows/android-ci.yml`](.github/workflows/android-ci.yml) | Gradle, ktlint, Android lint, unit tests, debug APK | `java-version`, `run-ktlint`, `run-android-lint`, `run-unit-tests`, `run-assemble-debug` |

---

## 🧩 Composite Actions (`actions/`)

Você também pode usar diretamente as Composite Actions em steps de workflows customizados:

- **[`actions/branch-policy`](actions/branch-policy/action.yml)**: Garante que PRs direcionados para `main` venham apenas de `dev` ou `development`.
- **[`actions/commitlint`](actions/commitlint/action.yml)**: Executa validação de Conventional Commits (para título de PR ou faixa de commits) usando npx sob demanda, sem precisar rodar `npm ci` no repositório.
- **[`actions/tag-resolver`](actions/tag-resolver/action.yml)**: Detecta novos releases semver criados pelo `semantic-release` comparando snapshots de tags antes e depois da execução.

---

## 🚀 Como Utilizar nos Repositórios

### 1. Chamando um Reusable Workflow

No repositório do seu projeto (ex: `.github/workflows/ci.yml`):

```yaml
name: CI

on:
  pull_request:
    branches: [main, dev]
  push:
    branches: [main, dev]

permissions:
  contents: read

jobs:
  ci:
    uses: Diaszano/workflows/.github/workflows/node-ci.yml@main
    with:
      node-version: "24"
      run-lint: true
      run-typecheck: true
      run-test: true
      run-build: true
      build-command: "npm run build"
```

### 2. Passando Segredos

Para workflows que necessitam de credenciais de publicação (ex: Docker Hub, VS Code Marketplace, Homebrew):

```yaml
jobs:
  release:
    if: github.event_name == 'push' && github.ref == 'refs/heads/main'
    permissions:
      contents: write
      packages: write
    uses: Diaszano/workflows/.github/workflows/node-release.yml@main
    with:
      publish-vsce: true
      vsix-package-path: "meu-plugin-{version}.vsix"
    secrets:
      VSCE_PAT: ${{ secrets.VSCE_PAT }}
```
*Ou usando herança global:*
```yaml
    secrets: inherit
```

### 3. Chamando uma Composite Action

```yaml
steps:
  - uses: actions/checkout@v4
  - uses: Diaszano/workflows/actions/commitlint@main
    with:
      mode: pr-title
      pr-title: ${{ github.event.pull_request.title }}
```

---

## 📖 Documentação & Guias

- **[`SPEC.md`](SPEC.md)**: **Especificação Técnica Completa**, detalhando a arquitetura, modelo de permissões, contratos de inputs/outputs/secrets de cada workflow reutilizável e composite action, governança e matriz de rollout.
- **[`MIGRATION.md`](MIGRATION.md)**: **Guia Prático de Migração Passo a Passo** com exemplos prontos de antes/depois para cada um dos seus repositórios:
  - `modbear`
  - `bufbear`
  - `watchman`
  - `bearm`
  - `pratoo`
  - `awesome-antigravity-skills`
  - `awesome-opencode-agents`
  - `orange-pi-zero-3`

---

## 🔒 Versionamento Recomendado

Para máxima estabilidade na esteira de produção:
- `@main`: Utiliza sempre a versão mais recente em desenvolvimento (recomendado para testes e novos repositórios).
- `@v1` (ou release tags): Fixa em uma versão estável e imutável para evitar breaking changes acidentais.
