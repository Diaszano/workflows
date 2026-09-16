# Technical Specification: Centralized CI/CD Workflows & Actions

**Document Version:** 1.0.0
**Status:** Approved / Active
**Author:** Diaszano CI/CD Architecture
**Repository:** `Diaszano/workflows`
**Target Scope:** All repositories under `Diaszano/*`

---

## 1. Visão Geral e Motivação

### 1.1 Declaração do Problema
Antes desta centralização, cada repositório em `/home/diaszano/Documentos/GitHub` mantinha pipelines isolados e scripts manuais. Essa abordagem resultava em:
1. **Drift e Duplicação de Código:** Scripts idênticos como `resolve-release-tag.sh`, validação de `dev -> main` e rotinas de commitlint eram replicados e mantidos manualmente em múltiplos projetos (`bufbear`, `modbear`, `watchman`, `awesome-*`).
2. **Desperdício de Recursos de CI:** Workflows simples (ex.: validação de título de PR) executavam `npm ci` completo de dezenas a centenas de MBs, aumentando tempo de execução de 5s para até 60s por evento.
3. **Inconsistência de Segurança:** Políticas de permissão (`GITHUB_TOKEN`) heterogêneas, falta de padronização em scans de vulnerabilidades e divergência no versionamento de actions upstream.
4. **Custo Operacional Alto:** Qualquer atualização (ex.: migração para Node 24, atualização de linter ou ajuste em regras de release) exigia Pull Requests repetitivos em cada repositório individual.

### 1.2 Objetivos (Goals)
- **Centralização Modular:** Fornecer um catálogo único de *Reusable Workflows* (`workflow_call`) e *Composite Actions*.
- **Desempenho & Eficiência:** Eliminar installs desnecessários via npx sob demanda, caches refinados de dependências e grupos de concorrência com cancelamento automático.
- **Menor Privilégio (Least Privilege):** Definir permissões de token explicitamente mínimas (`contents: read` como padrão base; elevações apenas em jobs estritamente necessários).
- **Consistência de Release:** Unificar semântica de release (Semantic Release, GoReleaser, VSIX packaging, multi-arch Docker, SBOM e assinaturas Cosign).
- **Migração Transparente:** Permitir adoção gradual repositório por repositório sem quebra de pipelines em produção.

### 1.3 Não-Objetivos (Non-Goals)
- Não visa forçar uma mesma linguagem ou ferramenta em projetos de pilhas diferentes.
- Não substitui a configuração intrínseca do projeto (`package.json`, `go.mod`, `.golangci.yml`, `playbooks/`). O workflow central orquestra os comandos padrão definidos pelo repositório consumidor.

---

## 2. Arquitetura e Princípios de Engenharia

```mermaid
flowchart TD
    subgraph Repositories["Projetos Consumidores (Diaszano/*)"]
        modbear["modbear / bufbear (VS Code)"]
        watchman["watchman (Node + Docker)"]
        bearm["bearm (Go CLI)"]
        awesome["awesome-* (Agents & Skills)"]
        opi["orange-pi-zero-3 (Ansible)"]
        pratoo["pratoo (Android)"]
    end

    subgraph CentralWorkflows["Diaszano/workflows (.github/workflows/)"]
        W_PR["pr-title.yml"]
        W_COMMIT["commit-lint.yml"]
        W_DEP["dependency-review.yml"]
        W_NODE["node-ci.yml"]
        W_NODEREL["node-release.yml"]
        W_DOCKER["docker-build-push.yml"]
        W_GO["go-ci.yml"]
        W_GOREL["go-release.yml"]
        W_SEC["security-scan.yml"]
        W_MKT["plugin-marketplace-check.yml"]
        W_ANS["ansible-ci.yml"]
        W_AND["android-ci.yml"]
    end

    subgraph Actions["Composite Actions (actions/)"]
        A_BRANCH["branch-policy/"]
        A_COMMIT["commitlint/"]
        A_TAG["tag-resolver/"]
    end

    modbear -->|uses| W_PR
    modbear -->|uses| W_COMMIT
    modbear -->|uses| W_NODE
    modbear -->|uses| W_NODEREL

    watchman -->|uses| W_NODE
    watchman -->|uses| W_NODEREL
    watchman -->|uses| W_DOCKER

    bearm -->|uses| W_GO
    bearm -->|uses| W_GOREL
    bearm -->|uses| W_SEC

    awesome -->|uses| W_MKT
    opi -->|uses| W_ANS
    pratoo -->|uses| W_AND

    W_COMMIT -.->|embeds| A_BRANCH
    W_COMMIT -.->|embeds| A_COMMIT
    W_NODEREL -.->|embeds| A_TAG
```

### 2.1 Reusable Workflows vs. Composite Actions
- **Reusable Workflows (`.github/workflows/*.yml`)**:
  - Utilizados para orquestrar **jobs inteiros**, matrizes de execução, gates de qualidade, permissões de segurança e triggers complexos.
  - Invocados com a diretiva `uses: Diaszano/workflows/.github/workflows/<nome>.yml@<ref>`.
- **Composite Actions (`actions/*/action.yml`)**:
  - Utilizados para encapsular **sequências de steps reutilizáveis** dentro de um job existente (ex.: validação de tag, validação de branch policy).
  - Invocados com a diretiva `uses: Diaszano/workflows/actions/<nome>@<ref>`.

### 2.2 Política de Permissões e Segurança
1. Todo workflow reutilizável define escopo explícito no topo do arquivo:
   ```yaml
   permissions:
     contents: read
   ```
2. Escopos de escrita (`contents: write`, `packages: write`, `id-token: write`, `security-events: write`) são aplicados estritamente aos jobs de release, deploy ou envio de relatórios SARIF.
3. Repositórios consumidores devem explicitar as permissões necessárias na chamada ou confiar na restrição configurada no workflow central.

### 2.3 Gestão de Segredos
- **Segredos Opcionais:** Declarados com `required: false` no bloco `secrets:`. A ausência do segredo deve degradar graciosamente (ex.: `VSCE_PAT` ausente emite `::notice::` e pula a publicação no Marketplace sem falhar o build).
- **Herança:** Suporta tanto mapeamento explícito quanto `secrets: inherit`.

---

## 3. Especificação dos Reusable Workflows

### 3.1 `pr-title.yml`
Validação de título de Pull Request contra as convenções do Conventional Commits.
- **Trigger Suportado:** `workflow_call`, `pull_request` (tipos: `opened`, `edited`, `synchronize`, `reopened`).
- **Permissões Mínimas:** `contents: read`, `pull-requests: read`.
- **Inputs:**
  - `node-version` (string, opcional, default: `"24"`): Versão do runtime Node.
- **Comportamento:** Executa `npx --yes` diretamente com `@commitlint/cli` e `@commitlint/config-conventional`. Não requer clone de dependências locais nem `npm ci`.

### 3.2 `commit-lint.yml`
Validação da faixa de commits do PR/Push e aplicação de política de branches alvo.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`, `pull-requests: read`.
- **Inputs:**
  - `enforce-branch-policy` (boolean, opcional, default: `true`): Valida se branches de origem são permitidas.
  - `target-branch` (string, opcional, default: `"main"`): Branch base protegida.
  - `allowed-source-branches` (string, opcional, default: `"dev,development"`): Origens aceitas para a branch base.
  - `node-version` (string, opcional, default: `"24"`): Versão do Node.js.
- **Comportamento:**
  - Se `target-branch` for violada, falha o pipeline com erro explicativo.
  - Inspeciona os commits entre `base.sha` e `head.sha` (ou `before` e `sha`), tratando adequadamente commits raízes (órfãos/iniciais).

### 3.3 `dependency-review.yml`
Análise de segurança em dependências introduzidas em Pull Requests.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`, `pull-requests: read`.
- **Inputs:**
  - `fail-on-severity` (string, opcional, default: `"high"`): Severidade mínima para bloqueio (`low`, `moderate`, `high`, `critical`).
  - `allow-licenses` (string, opcional, default: `""`): Lista de licenças permitidas separadas por vírgula.

### 3.4 `node-ci.yml`
Pipeline abrangente para projetos Node.js, TypeScript e Extensões VS Code.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`.
- **Jobs Internos:**
  - `lint`: Executa formatação, linter e TypeScript type check.
  - `test`: Executa testes unitários/integração e testes headless com `xvfb-run`.
  - `test-release`: Valida dry-run de release.
  - `build`: Realiza build/empacotamento e checagem de contrato do pacote (ex.: VSIX).
  - `quality-gate`: Agregador determinístico de status que consolida o resultado de todos os checks ativos.
- **Inputs Principais:**
  - `node-version` (default: `"24"`), `package-manager` (default: `"npm"`), `install-command` (default: `"npm ci"`).
  - Flags de controle booleanas: `run-lint`, `run-format-check`, `run-typecheck`, `run-test`, `run-xvfb`, `run-test-release`, `run-build`, `run-package-contract`.
  - Comandos configuráveis correspondentes para cada etapa.

### 3.5 `node-release.yml`
Pipeline de versionamento semântico automatizado e publicação de artefatos.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: write`, `packages: write`.
- **Concorrência:** `group: release-${{ github.repository }}-${{ github.ref }}`, `cancel-in-progress: false`.
- **Inputs:**
  - `node-version` (default: `"24"`), `package-manager` (default: `"npm"`), `install-command` (default: `"npm ci"`).
  - `publish-vsce` (boolean, default: `false`): Habilita publicação no VS Code Marketplace.
  - `vsix-package-path` (string, default: `""`): Padrão de caminho do arquivo VSIX (aceita placeholder `{version}`).
  - `publish-npm` (boolean, default: `false`): Habilita publicação no registro NPM.
- **Secrets:**
  - `VSCE_PAT` (opcional): Personal Access Token para o Visual Studio Marketplace.
  - `NPM_TOKEN` (opcional): Auth Token do NPM.
- **Outputs:**
  - `published`: `"true"` se uma nova tag estável foi gerada; `"false"` caso contrário.
  - `version`: Número de versão sem prefixo `v` (ex.: `1.2.3`).
  - `tag`: Tag completa (ex.: `v1.2.3`).

### 3.6 `docker-build-push.yml`
Construção multi-arquitetura, escaneamento de vulnerabilidades com Trivy e publicação de imagens.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: write`, `packages: write`.
- **Inputs:**
  - `image-name` (string, obrigatório): Nome base da imagem (ex.: `watchman`).
  - `dockerfile` (default: `"Dockerfile"`), `context` (default: `"."`).
  - `platforms` (default: `"linux/amd64,linux/arm64"`).
  - `version` (string, default: `""`): Versão da release para etiquetagem.
  - `is-release` (boolean, default: `false`): Se `true`, adiciona tags semânticas (`X.Y.Z`, `X.Y`, `X`, `latest`).
  - `push` (boolean, default: `true`): Se deve publicar nos registries.
  - `scan-trivy` (boolean, default: `true`): Executa Trivy vulnerability scanner.
  - `fail-on-vulnerability` (boolean, default: `true`): Falha se existirem CVEs CRITICAL/HIGH corrigíveis.
  - `generate-sbom` (boolean, default: `true`): Gera SBOM em formato SPDX-JSON via Syft e anexa à GitHub Release.
- **Secrets:**
  - `DOCKERHUB_USERNAME` (opcional), `DOCKERHUB_TOKEN` (opcional).

### 3.7 `go-ci.yml`
Pipeline padronizado de validação para projetos Go.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`.
- **Inputs:**
  - `go-version` (default: `"stable"`).
  - `run-fmt-check`, `run-vet`, `run-tests`, `run-race` (default: `true`).
  - `run-lint` (default: `true`), `golangci-lint-version` (default: `"latest"`).
  - `run-vulncheck` (default: `true`).
  - `run-snapshot` (default: `false`), `snapshot-args` (default: `"release --snapshot --clean --skip=sign"`).
- **Jobs:** `test`, `lint`, `vulncheck`, `snapshot`, `quality`.

### 3.8 `go-release.yml`
Publicação de binários Go com GoReleaser, assinatura Cosign e Cask do Homebrew.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: write`, `id-token: write`, `attestations: write`.
- **Inputs:**
  - `go-version` (default: `"stable"`).
  - `goreleaser-version` (default: `"~> v2"`).
  - `require-homebrew-token` (boolean, default: `false`).
- **Secrets:**
  - `HOMEBREW_TAP_GITHUB_TOKEN` (opcional).

### 3.9 `security-scan.yml`
Varredura centralizada de segredos comprometidos e análise de código estático.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`, `security-events: write`.
- **Inputs:**
  - `scan-secrets` (boolean, default: `true`): Executa Gitleaks.
  - `run-codeql` (boolean, default: `false`): Executa análise do GitHub CodeQL.
  - `codeql-languages` (string, default: `"javascript-typescript"`).
  - `codeql-queries` (string, default: `"security-extended"`).

### 3.10 `plugin-marketplace-check.yml`
Garante incremento de versão e consistência entre plugins locais e manifesto do marketplace.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`.
- **Inputs:**
  - `categories-glob` (default: `"categories/*/.claude-plugin/plugin.json"`).
  - `marketplace-file` (default: `".claude-plugin/marketplace.json"`).

### 3.11 `ansible-ci.yml`
Verificação de infraestrutura como código (IaC), sintaxe YAML e playbooks Ansible.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`.
- **Inputs:**
  - `python-version` (default: `"3.11"`).
  - `run-secret-scan`, `run-yaml-check`, `run-shellcheck`, `run-ansible-syntax`, `run-ansible-lint` (default: `true`).
  - `playbooks-glob` (default: `"playbooks/*.yml"`).
  - `mock-secrets-source` / `mock-secrets-target`: Suporte para preenchimento de variáveis mock de Ansible Vault.

### 3.12 `android-ci.yml`
Pipeline de integração contínua para aplicações Android baseadas em Gradle.
- **Trigger Suportado:** `workflow_call`.
- **Permissões Mínimas:** `contents: read`.
- **Inputs:**
  - `java-version` (default: `"17"`), `java-distribution` (default: `"temurin"`).
  - `run-ktlint`, `run-android-lint`, `run-unit-tests`, `run-assemble-debug`, `upload-apk` (default: `true`).
  - Comandos customizáveis para cada fase.

---

## 4. Especificação das Composite Actions

### 4.1 `actions/branch-policy`
Valida se PRs direcionados à branch alvo cumprem a política de branches de origem permitidas.
- **Inputs:**
  - `target-branch`: Branch base sob política (default: `"main"`).
  - `allowed-sources`: Lista separada por vírgulas de origens aceitas (default: `"dev,development"`).

### 4.2 `actions/commitlint`
Executa o Commitlint de forma independente do ecossistema local do projeto.
- **Inputs:**
  - `mode`: `"pr-title"` ou `"commits"`.
  - `pr-title`: Título do PR a ser validado.
  - `from-sha` / `to-sha`: Limites da faixa de commits a inspecionar.
- **Fallback Automático:** Caso o repositório não possua configuração de commitlint, utiliza o fallback integrado estendendo `@commitlint/config-conventional`.

### 4.3 `actions/tag-resolver`
Isola a lógica de detecção de tags geradas pelo `semantic-release`.
- **Inputs:**
  - `mode`: `"snapshot"` (captura antes do release) ou `"resolve"` (compara após o release).
  - `snapshot-file`: Arquivo temporário no runner (default: `"$RUNNER_TEMP/release-tags-before.txt"`).
  - `tag-pattern`: Expressão regular para filtrar tags SemVer válidas.
- **Outputs:**
  - `published`: `"true"` se uma tag nova for detectada.
  - `version`: Versão pura (ex.: `1.2.3`).
  - `tag`: Tag completa (ex.: `v1.2.3`).

---

## 5. Governança e Estratégia de Versionamento

### 5.1 Referenciando Workflows
1. **Branch de Desenvolvimento (`@main`):**
   - Utilizado durante o desenvolvimento e migração inicial.
   - Permite que melhorias sejam consumidas imediatamente.
2. **Versionamento Estável (`@v1`, `@v1.0.0`):**
   - Criação de tags SemVer a cada marco estável.
   - Ambientes de produção críticos devem fixar na major tag (ex.: `@v1`) para absorver patches sem quebras inesperadas.

### 5.2 Política de Mudanças Quebrantes (Breaking Changes)
- **Modificação de Inputs:** Não renomear ou remover inputs existentes sem um período de depreciação com fallbacks. Novos parâmetros devem ser sempre opcionais com valores default sensatos.
- **Elevação de Versão Major (`v2`):** Quando for indispensável alterar assinaturas de inputs/outputs ou pré-requisitos de ambiente de execução.

---

## 6. Plano de Migração e Matriz de Rollout

### 6.1 Fases de Execução

| Fase | Repositórios Alvo | Complexidade | Critério de Sucesso |
| :--- | :--- | :--- | :--- |
| **Fase 1: Quick Wins** | `awesome-antigravity-skills`<br>`awesome-opencode-agents`<br>`pratoo` | Baixa | PR title e validação de bump de plugins rodando sem falhas em PRs de teste. |
| **Fase 2: Extensões VS Code** | `modbear`<br>`bufbear` | Média | Pipeline completo (lint, types, unit, headless xvfb, build VSIX e gate) executado com sucesso e remoção de scripts duplicados. |
| **Fase 3: Contêineres e Go** | `watchman`<br>`bearm`<br>`orange-pi-zero-3` | Alta | Build multi-arch com Trivy scan no `watchman`; validações completas de Go e Ansible funcionando identicamente aos fluxos originais. |

### 6.2 Estratégia de Rollback
- Como os repositórios consumidores apenas chamam os workflows via Git, caso qualquer comportamento inesperado ocorra em um repositório consumidor, a reversão é instantânea através do git commit anterior do caller workflow no repositório consumidor, sem impacto nos demais projetos.

---

## 7. Qualidade Contínua do Repositório `workflows`

O próprio repositório `workflows` possui uma esteira de auto-validação em [`.github/workflows/ci.yml`](.github/workflows/ci.yml) composta por:
1. **Actionlint (`reviewdog/action-actionlint@v1`)**: Validação estática de sintaxe e semântica de todos os arquivos de workflow GitHub Actions.
2. **ShellCheck**: Análise estática em todos os scripts shell presentes em `actions/**/*.sh`.
3. **Validação de Sintaxe YAML**: Script Python automatizado verificando formatação e integridade em todos os `.yml` e `.yaml`.
