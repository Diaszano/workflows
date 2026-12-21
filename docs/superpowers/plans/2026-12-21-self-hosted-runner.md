# Runner próprio em Docker — plano de implementação

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Os inputs `runs-on` aceitam uma label ou um array JSON de labels, e uma pasta `runner/` que sobe, com `docker compose up -d`, um runner efêmero por repo privado, e a seção do README que explica o uso.

**Architecture:** Um `compose.yml` com um bloco comum (âncora `x-runner`) e um serviço por repo; a imagem `myoung34/github-runner` se registra sozinha com o token do `.env`. Nada de script nosso.

**Tech Stack:** Docker Compose, `myoung34/github-runner`, Dependabot (`docker-compose`).

**Spec:** `docs/superpowers/specs/2026-12-21-self-hosted-runner-design.md`

## Global Constraints

- Imagem fixada em `myoung34/github-runner:2.339.1-ubuntu-noble` (Ubuntu 24.04, o mesmo do `ubuntu-latest`); nunca `latest`.
- Sem `platform:` no compose: o container roda na arquitetura nativa.
- Nenhuma menção a Mac/macOS na documentação nova (o host é genérico).
- O token nunca entra no git: `runner/.env` no `.gitignore`.
- Nenhum nome de repo privado no repo (este repo é público): o compose usa um repo de exemplo.
- Commits em Conventional Commits, em inglês; branch `feat/<descricao>` (regex do `actions/pr-checks/check.sh`).
- Documentação em pt-BR, no tom do `README.md` atual.

## Review Focus

- Quem já passa `runs-on: ubuntu-latest` (ou não passa nada) continua funcionando igual: a expressão só usa `fromJSON` quando o valor começa com `[`.
- `ACCESS_TOKEN` vazando para os jobs: `UNSET_CONFIG_VARS=true` precisa estar no bloco comum.
- Runner efêmero que não volta depois do job: `restart: always` no bloco comum.
- Auto-update do runner baixando versão nova a cada container efêmero: `DISABLE_AUTO_UPDATE=1`, a versão vem da tag da imagem.
- Dois serviços registrando com o mesmo nome: `RUNNER_NAME_PREFIX` por serviço + `RANDOM_RUNNER_SUFFIX=true`.
- `.env` faltando: o `docker compose config` sem `.env` precisa falhar com mensagem clara (`${ACCESS_TOKEN:?...}`).

---

### Task 1: `runs-on` aceita label ou array JSON

**Files:**
- Modify: `.github/workflows/auto-merge.yml` (input + linhas 27, 47)
- Modify: `.github/workflows/docker.yml` (input + linha 80)
- Modify: `.github/workflows/mise-tools.yml` (input + linha 39)
- Modify: `.github/workflows/pages.yml` (input + linhas 52, 98)
- Modify: `.github/workflows/release.yml` (input + linha 48)
- Modify: `.github/workflows/security.yml` (inputs `runs-on` e `codeql-runs-on` + linhas 51, 70, 86)

**Interfaces:**
- Produces: inputs `runs-on`/`codeql-runs-on` continuam `type: string` com o mesmo default; aceitam `self-hosted` ou `'["self-hosted","linux"]'`. A Task 3 documenta os dois formatos.

- [ ] **Step 1: Trocar as 10 linhas `runs-on: ${{ inputs.X }}`** por

```yaml
runs-on: ${{ startsWith(inputs.X, '[') && fromJSON(inputs.X) || inputs.X }}
```

(`X` = `runs-on`, ou `codeql-runs-on` na linha 86 do `security.yml`).

- [ ] **Step 2: Descrições dos inputs**: acrescentar ao fim de cada `description` existente `; a label, or a JSON array of labels`.

- [ ] **Step 3: Verificar**

Run: `grep -c 'runs-on: \${{ inputs\.' .github/workflows/*.yml | grep -v ':0'`
Expected: nenhuma saída (todas as 10 trocadas).

Run: `mise run ci`
Expected: PASS (o actionlint 1.7.12 aceita a expressão; testado à parte).

- [ ] **Step 4: Commit**

```bash
git add .github/workflows
git commit -m "feat(workflows): accept a JSON array of labels in runs-on"
```

### Task 2: `runner/` com compose, `.env.example`, `.gitignore` e Dependabot

**Files:**
- Create: `runner/compose.yml`
- Create: `runner/.env.example`
- Modify: `.gitignore` (acrescentar `runner/.env`)
- Modify: `.github/dependabot.yml` (bloco `docker-compose`)

**Interfaces:**
- Produces: serviço de exemplo `meu-repo-privado` e as variáveis `ACCESS_TOKEN` (no `.env`) e `REPO_URL` (por serviço), que a Task 3 documenta.

- [ ] **Step 1: Verificação que falha**

Run: `docker compose -f runner/compose.yml config -q`
Expected: FAIL (`runner/compose.yml` não existe).

- [ ] **Step 2: Escrever `runner/compose.yml`**

Bloco `x-runner: &runner` com:
- `image: myoung34/github-runner:2.339.1-ubuntu-noble`
- `restart: always`
- `volumes: ['/var/run/docker.sock:/var/run/docker.sock']`
- `environment: &runner-env` com `ACCESS_TOKEN: ${ACCESS_TOKEN:?copie .env.example para .env e preencha o token}`, `RUNNER_SCOPE: repo`, `EPHEMERAL: 'true'`, `RANDOM_RUNNER_SUFFIX: 'true'`, `DISABLE_AUTO_UPDATE: '1'`, `UNSET_CONFIG_VARS: 'true'`

Um serviço `meu-repo-privado` com `<<: *runner` e `environment` = `<<: *runner-env` + `REPO_URL: https://github.com/Diaszano/meu-repo-privado` + `RUNNER_NAME_PREFIX: meu-repo-privado`. Comentário de uma linha no topo do serviço: "um serviço por repo privado; copie este bloco e troque o nome e o REPO_URL".

- [ ] **Step 3: Escrever `runner/.env.example`**

Uma linha `ACCESS_TOKEN=` precedida de um comentário: token fine-grained com acesso só aos repos privados, permissões Administration: read and write e Metadata: read.

- [ ] **Step 4: `.gitignore` e Dependabot**

`.gitignore`: acrescentar `runner/.env`.
`.github/dependabot.yml`: novo item com `package-ecosystem: 'docker-compose'`, `directory: '/runner'`, a mesma `schedule` e `cooldown` do bloco existente, `commit-message.prefix: 'chore'` (não afeta consumidores, não gera release).

- [ ] **Step 5: Verificar**

Run: `docker compose -f runner/compose.yml config -q` (sem `.env`)
Expected: FAIL com `copie .env.example para .env e preencha o token`.

Run: `ACCESS_TOKEN=x docker compose -f runner/compose.yml config`
Expected: PASS; a saída mostra o serviço `meu-repo-privado` com as oito variáveis (as seis do bloco comum + `REPO_URL` + `RUNNER_NAME_PREFIX`), o volume do socket e `restart: always`.

Run: `git status --short` depois de `cp runner/.env.example runner/.env`
Expected: `runner/.env` não aparece. Apagar o `runner/.env` em seguida.

Run: `mise run ci`
Expected: PASS (o compose não entra no lint; garante que nada mais quebrou).

- [ ] **Step 6: Commit**

```bash
git add runner/compose.yml runner/.env.example .gitignore .github/dependabot.yml docs/superpowers/specs/2026-12-21-self-hosted-runner-design.md docs/superpowers/plans/2026-12-21-self-hosted-runner.md
git commit -m "feat(runner): add a docker compose self-hosted runner per private repo"
```

### Task 3: Seção do README

**Files:**
- Modify: `README.md` (linha na tabela "O que este repositório entrega" + seção nova "Runner próprio" antes de "Padrão dos repositórios")

**Interfaces:**
- Consumes: formatos do `runs-on` da Task 1; nomes da Task 2 (`runner/compose.yml`, `runner/.env.example`, `ACCESS_TOKEN`, `REPO_URL`, serviço `meu-repo-privado`).

- [ ] **Step 1: Escrever a seção**

Linha na tabela: `runner/` | exemplo | sobe runners próprios em Docker, um por repo privado.

Seção "Runner próprio", curta, com:
1. Por quê: repos privados gastam minutos; runner próprio não. Repos públicos ficam nos runners do GitHub (grátis, e PR de fork rodaria código na máquina).
2. Criar o token fine-grained (só os repos privados; Administration: read and write, Metadata: read); `cp runner/.env.example runner/.env` e preencher.
3. Um serviço por repo no `compose.yml` (conta pessoal registra runner por repo).
4. `docker compose -f runner/compose.yml up -d`; o runner aparece em Settings → Actions → Runners do repo.
5. No repo: `runs-on: self-hosted` nos jobs e `with: runs-on: self-hosted` nos workflows reutilizáveis deste repo (o input também aceita um array JSON, como `'["self-hosted","linux"]'`). Jobs `macos-latest` continuam no GitHub.
6. Avisos: cada job roda num container novo; o socket do Docker do host fica acessível aos jobs; o runner só pega jobs com a máquina ligada.

- [ ] **Step 2: Verificar**

Run: `grep -niE 'mac(os)?\b|apple' README.md`
Expected: só a menção já existente ao Swift (`macos-latest`) e a do passo 5.

Run: `mise run ci`
Expected: PASS.

- [ ] **Step 3: Commit**

```bash
git add README.md
git commit -m "docs(readme): document the self-hosted runner"
```

### Task 4 (manual, com o usuário): validação real

- [ ] Com o `.env` preenchido e um repo privado real no lugar de `meu-repo-privado` (só localmente, sem commit), `docker compose -f runner/compose.yml up -d` e conferir o runner `Idle` no repo.
- [ ] Rodar um job `runs-on: self-hosted` que usa `Diaszano/workflows/actions/setup@v2` e confirmar que termina e que um container novo assume.
- [ ] Chamar um workflow reutilizável do branch com `runs-on: '["self-hosted"]'` e confirmar que o job cai no runner.
