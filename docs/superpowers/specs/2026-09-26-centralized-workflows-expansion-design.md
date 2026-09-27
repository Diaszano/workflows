# Design Specification: Centralized CI/CD Workflows Expansion

**Date:** 2026-09-26  
**Status:** Approved  
**Author:** Diaszano CI/CD Architecture  
**Repository:** `Diaszano/workflows` (`/home/diaszano/Documentos/GitHub/workflows`)  
**Target Scope:** Centralized GitHub Actions Workflows for all repositories in `/home/diaszano/Documentos/GitHub`

---

## 1. Contexto e Motivação

O usuário solicitou inspecionar todos os repositórios localizados em `/home/diaszano/Documentos/GitHub` e, com base neles, criar e centralizar workflows reutilizáveis (`workflow_call`) no repositório `Diaszano/workflows`.

### 1.1 Inventário dos Repositórios

| Repositório | Tipo de Projeto | Status Atual no `workflows` | Ação Necessária |
| :--- | :--- | :--- | :--- |
| **`modbear` / `bufbear`** | Extensões VS Code (Node/TS/VSIX) | Coberto (`node-ci`, `node-release`, `pr-title`, `commit-lint`) | Mantido / Mapeado no guia |
| **`watchman`** | Node.js + Docker Multi-Arch (Trivy/Syft) | Coberto (`node-ci`, `node-release`, `docker-build-push`) | Mantido / Mapeado no guia |
| **`bearm`** | CLI em Go (GoReleaser/Cosign/Syft) | Coberto (`go-ci`, `go-release`, `security-scan`) | Mantido / Mapeado no guia |
| **`orange-pi-zero-3`** | Ansible IaC (YAML, Shell, Lint) | Coberto (`ansible-ci`) | Mantido / Mapeado no guia |
| **`pratoo`** | Android Gradle / Kotlin | Coberto (`android-ci`, `commit-lint`) | Mantido / Mapeado no guia |
| **`awesome-antigravity-skills`** | Catálogo de Plugins Claude / AGY | Coberto (`plugin-marketplace-check`) | Mantido / Mapeado no guia |
| **`awesome-opencode-agents`** | Catálogo de Agentes OpenCode | Coberto (`plugin-marketplace-check`) | Mantido / Mapeado no guia |
| **`beartop`** | Desktop App (Tauri 2.0 + Rust + Vite) | **Não coberto** | **Criar `tauri-ci.yml`** |
| **`sdpro`** | Firmware ESP8266 + C++17 + PlatformIO + Web | **Não coberto** | **Criar `platformio-ci.yml`** |
| **`NerdFonts`** | Shell scripts + Pre-commit hooks | **Não coberto** | **Criar `pre-commit-ci.yml`** |
| **`awesome-codex-agents`** | Catálogo de Agentes Codex (Markdown + Bash) | **Não coberto** | **Criar `agent-validator.yml`** |
| **`diaszano`, `ias`, `linkedin`, etc.** | Perfis, configs locais e assets estáticos | N/A (Sem pipeline de CI necessário) | Documentado como estático |

---

## 2. Arquitetura dos Novos Reusable Workflows

Todos os novos workflows residirão em `.github/workflows/` e serão acionados via trigger `workflow_call`. Todos seguirão a diretiva de menor privilégio (`permissions: contents: read`) e incluirão suporte a caches eficientes.

```mermaid
flowchart TD
    subgraph Repos["Repositórios Consumidores"]
        beartop["beartop (Tauri 2.0 / Rust)"]
        sdpro["sdpro (PlatformIO / ESP8266)"]
        nerdfonts["NerdFonts (Pre-commit / Shell)"]
        codex["awesome-codex-agents (Markdown / CLI)"]
    end

    subgraph Central["Diaszano/workflows (.github/workflows/)"]
        W_TAURI["tauri-ci.yml"]
        W_PIO["platformio-ci.yml"]
        W_PRECOMMIT["pre-commit-ci.yml"]
        W_AGENT["agent-validator.yml"]
    end

    beartop -->|uses| W_TAURI
    sdpro -->|uses| W_PIO
    nerdfonts -->|uses| W_PRECOMMIT
    codex -->|uses| W_AGENT
```

---

## 3. Especificação Técnica Detalhada

### 3.1 `tauri-ci.yml`
* **Caminho:** `.github/workflows/tauri-ci.yml`
* **Trigger:** `workflow_call`
* **Permissões Base:** `contents: read`
* **Inputs:**
  * `runner-os` (string, default: `"ubuntu-latest"`): Sistema operacional do runner.
  * `node-version` (string, default: `"24"`): Versão do Node.js para o frontend.
  * `package-manager` (string, default: `"npm"`): Gerenciador de pacotes (`npm`, `pnpm`, `yarn`, `bun`).
  * `rust-toolchain` (string, default: `"stable"`): Versão da toolchain Rust.
  * `src-tauri-path` (string, default: `"src-tauri"`): Diretório base do código Cargo/Rust.
  * `system-dependencies` (string, default: `"libwebkit2gtk-4.1-dev build-essential curl wget file libxdo-dev libssl-dev libayatana-appindicator3-dev librsvg2-dev"`): Pacotes apt necessários no Linux.
  * `run-rustfmt` (boolean, default: `true`): Executa `cargo fmt --all -- --check`.
  * `run-clippy` (boolean, default: `true`): Executa `cargo clippy --all-targets -- -D warnings`.
  * `run-tests` (boolean, default: `true`): Executa `cargo test --all-targets`.
  * `run-frontend-build` (boolean, default: `true`): Executa build dos assets web (`npm run build`).
  * `run-tauri-build` (boolean, default: `true`): Executa `npx tauri build --no-bundle`.
* **Caches:**
  * Node/NPM cache via `actions/setup-node`.
  * Rust crates e compilação via `Swatinem/rust-cache@v2`.

### 3.2 `platformio-ci.yml`
* **Caminho:** `.github/workflows/platformio-ci.yml`
* **Trigger:** `workflow_call`
* **Permissões Base:** `contents: read`
* **Inputs:**
  * `python-version` (string, default: `"3.11"`): Versão do Python.
  * `pio-env` (string, default: `"sdpro"`): Ambiente do `platformio.ini` para build.
  * `requirements-file` (string, default: `"requirements-dev.txt"`): Arquivo de dependências Python (opcional).
  * `run-host-tests` (boolean, default: `true`): Executa testes unitários de host em C++17 (`make test-host` ou comando equivalente).
  * `host-tests-command` (string, default: `"make test-host"`): Comando customizado para testes de host.
  * `run-python-tests` (boolean, default: `true`): Executa testes Python (`make test-py` ou `pytest`).
  * `python-tests-command` (string, default: `"make test-py"`): Comando customizado para testes Python.
  * `run-web-tests` (boolean, default: `true`): Executa testes de frontend web (`make test-web` ou `npm test`).
  * `web-tests-command` (string, default: `"make test-web"`): Comando customizado para testes web.
  * `node-version` (string, default: `"24"`): Versão do Node para testes web.
  * `generate-web-assets` (boolean, default: `true`): Executa rotina de empacotamento web em cabeçalhos C++ (`make embed-web`).
  * `generate-web-assets-command` (string, default: `"make embed-web"`): Comando gerador.
  * `run-pio-build` (boolean, default: `true`): Compila o firmware com `pio run -e <env>`.
  * `check-firmware-size` (boolean, default: `true`): Exibe análise de memória Flash/RAM (`make size` ou `pio run -t size`).
* **Caches:**
  * Pip cache via `actions/setup-python`.
  * Toolchains e bibliotecas PlatformIO em `~/.platformio` indexadas por hash do `platformio.ini`.

### 3.3 `pre-commit-ci.yml`
* **Caminho:** `.github/workflows/pre-commit-ci.yml`
* **Trigger:** `workflow_call`
* **Permissões Base:** `contents: read`
* **Inputs:**
  * `python-version` (string, default: `"3.11"`).
  * `config-file` (string, default: `".pre-commit-config.yaml"`).
  * `install-extra-tools` (boolean, default: `true`): Instala `shellcheck` e `shfmt` no runner.
  * `extra-args` (string, default: `""`): Argumentos adicionais repassados ao `pre-commit run`.
* **Caches:**
  * Cache dos repositórios de hooks do pre-commit em `~/.cache/pre-commit` indexado por hash de `.pre-commit-config.yaml`.

### 3.4 `agent-validator.yml`
* **Caminho:** `.github/workflows/agent-validator.yml`
* **Trigger:** `workflow_call`
* **Permissões Base:** `contents: read`
* **Inputs:**
  * `python-version` (string, default: `"3.11"`).
  * `categories-dir` (string, default: `"categories"`): Pasta com subpastas de agentes.
  * `min-agent-count` (number, default: `1`): Quantidade mínima esperada de agentes.
  * `validate-frontmatter` (boolean, default: `true`): Valida delimitador `---`, `name`, `description` e corpo de instruções.
  * `validate-readme-links` (boolean, default: `true`): Valida se links no `README.md` apontam para caminhos válidos existentes.
  * `test-installer-script` (boolean, default: `false`): Executa testes no script instalador.
  * `installer-script-path` (string, default: `"./install-agents.sh"`): Caminho do script de instalação.

---

## 4. Atualizações na Documentação e Governança

1. **`SPEC.md`:**
   - Adição das seções 3.13 (`tauri-ci.yml`), 3.14 (`platformio-ci.yml`), 3.15 (`pre-commit-ci.yml`) e 3.16 (`agent-validator.yml`).
   - Atualização do diagrama Mermaid principal e da matriz de rollout.
2. **`MIGRATION.md`:**
   - Inclusão dos exemplos de caller workflows prontos para `beartop`, `sdpro`, `NerdFonts` e `awesome-codex-agents`.
3. **`README.md`:**
   - Atualização da tabela de catálogo e inclusão de exemplos rápidos para as novas stacks.

---

## 5. Estratégia de Verificação e Qualidade

1. Validação estática de todos os arquivos YAML via script Python de parse (`yaml-lint`).
2. Validação semântica e de conformidade do GitHub Actions com `actionlint`.
3. Validação de ausência de permissões excessivas ou credenciais hardcoded.
