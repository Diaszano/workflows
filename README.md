# Workflows

Base única de CI, regras de PR e release dos repositórios de [@Diaszano](https://github.com/Diaszano). Todo repositório segue as mesmas regras e o mesmo fluxo; o que muda por linguagem fica no `mise.toml` de cada um.

## O fluxo

1. O trabalho acontece em um branch `<tipo>/<descricao-em-kebab-case>` e entra na `main` por pull request.
2. O PR só passa se o nome do branch, o título e todos os commits seguirem as regras abaixo.
3. Cada push na `main` roda o [semantic-release](https://semantic-release.gitbook.io/): se houver commit `feat`, `fix` ou com `!`, ele grava o `CHANGELOG.md`, faz o commit `chore(release): X [skip ci]` direto na `main`, cria a tag `vX` e o release no GitHub. Não existe PR de release.

## As regras

| Item | Regra |
| :--- | :--- |
| Branch | `^(feat\|fix\|docs\|style\|refactor\|perf\|test\|build\|ci\|chore\|revert\|hotfix)/[a-z0-9]+(-[a-z0-9]+)*$` (branches `dependabot/*` passam) |
| Commit e título do PR | `^(feat\|fix\|docs\|style\|refactor\|perf\|test\|build\|ci\|chore\|revert)(\([a-z0-9._-]+\))?!?: [^ ].*$`, com até 100 caracteres (200 nos PRs do Dependabot, que escreve os próprios títulos) |

As duas estão em [`actions/pr-checks/check.sh`](actions/pr-checks/check.sh), com os casos de teste em [`test.sh`](actions/pr-checks/test.sh).

## O que este repositório entrega

| Peça | Tipo | O que faz |
| :--- | :--- | :--- |
| [`actions/pr-checks`](actions/pr-checks/action.yml) | action | Valida branch, título do PR e commits. Não precisa de checkout nem de Node |
| [`actions/setup`](actions/setup/action.yml) | action | Instala as ferramentas do `mise.toml`, restaura o cache e instala as dependências |
| [`release.yml`](.github/workflows/release.yml) | workflow reutilizável | semantic-release com o token do app de release; devolve `released`, `tag` e `version` |
| [`mise-tools.yml`](.github/workflows/mise-tools.yml) | workflow reutilizável | Abre um PR semanal atualizando o `mise.toml`, que o Dependabot não lê |
| [`auto-merge.yml`](.github/workflows/auto-merge.yml) | workflow reutilizável | Mescla sozinho os PRs do Dependabot e do `mise-tools` quando os checks passam, e mantém esses PRs atualizados com a `main` |
| [`pages.yml`](.github/workflows/pages.yml) | workflow reutilizável | Compila um site estático com as ferramentas do `mise.toml` e publica no GitHub Pages; devolve `url` |
| [`docker.yml`](.github/workflows/docker.yml) | workflow reutilizável | Compila a imagem de uma versão publicada e envia ao GHCR com as tags `X.Y.Z`, `X.Y`, `X` e `latest` (uma pré-release recebe só a própria tag); com `scan`, só publica as tags depois de uma varredura Trivy limpa e nunca altera uma versão já publicada; SBOM opcional anexado ao release |
| [`prerelease.yml`](.github/workflows/prerelease.yml) | workflow reutilizável | Cria a pré-release `X.Y.Z-pre.N` do commit que não virou versão, com as notas desde a última; devolve `tag` e `version` |
| [`android-apk.yml`](.github/workflows/android-apk.yml) | workflow reutilizável | Compila o APK assinado de uma release ou pré-release e o anexa a ela |
| [`security.yml`](.github/workflows/security.yml) | workflow reutilizável | Gitleaks, dependency review dos PRs e CodeQL. Auditorias de uma linguagem só (`govulncheck`, `cargo audit`) ficam na task `ci` |
| [`runner/`](runner/compose.yml) | exemplo | Sobe runners próprios em Docker, um por repositório privado |
| [`templates/`](templates) | modelos | `ci.yml`, `release.yml`, `mise-tools.yml`, `auto-merge.yml`, `pages.yml`, `security.yml`, `dependabot.yml`, `releaserc.json`, `actionlint.yaml` e um `mise.toml` por linguagem |

As regras de PR e o setup são actions, e não workflows reutilizáveis, para que os jobs continuem se chamando `pr-checks` e `quality`: são esses os nomes que o ruleset da `main` exige em cada repositório.

## Como adotar em um repositório

1. Copie `templates/mise/<linguagem>.toml` para `mise.toml`, fixe as versões (`mise use --pin <ferramenta>@latest`) e ajuste as tasks `fmt-check`, `lint`, `test` e `build`. A task `ci` é a única que os workflows chamam.
2. Copie `templates/ci.yml`, `templates/release.yml` e `templates/mise-tools.yml` para `.github/workflows/`, e `templates/actionlint.yaml` para `.github/`.
3. Preencha o passo `Setup project` do `ci.yml` com a linha da sua linguagem:

   | Linguagem | `install` | `cache-paths` | `cache-key-files` |
   | :--- | :--- | :--- | :--- |
   | Bun | `bun install --frozen-lockfile` | `~/.bun/install/cache` | `bun.lock` |
   | Go | `go mod download` | `~/go/pkg/mod` | `go.sum` |
   | Rust | `cargo fetch --locked` | `~/.cargo/registry` e `target` | `Cargo.lock` |
   | Python (uv) | `uv sync --locked` | `~/.cache/uv` | `uv.lock` |
   | Swift (`runs-on: macos-latest`) | | `.build` | `Package.resolved` |
   | Android | | `~/.gradle/caches` | `gradle/libs.versions.toml` |

4. Copie `templates/releaserc.json` para `.releaserc.json`. Se a versão também fica em um arquivo, acrescente o passo antes do `@semantic-release/git` e inclua o arquivo em `assets`:

   | Onde fica a versão | Plugin |
   | :--- | :--- |
   | `package.json` | `["@semantic-release/npm", { "npmPublish": false }]` |
   | `Cargo.toml`, `pyproject.toml`, Gradle ou outro | `["@semantic-release/exec", { "prepareCmd": "<comando que grava ${nextRelease.version}>" }]` |

   Os plugins disponíveis são os fixados em `release.yml`: `changelog`, `git`, `npm`, `exec` e `github`.
5. Copie `templates/dependabot.yml` para `.github/dependabot.yml` e apague os blocos que não se aplicam.
6. Publicação (imagem Docker, binários, app) vai em jobs do próprio repositório, com `needs: release` e `if: needs.release.outputs.released == 'true'`.

## O app de release

`release.yml` e `mise-tools.yml` agem como um GitHub App, porque um push feito com o `GITHUB_TOKEN` não passa pelo ruleset da `main` nem dispara o CI. Cada repositório precisa de:

- o app instalado nele, com permissão de escrita em Contents e Pull requests e na lista de bypass do ruleset da `main`;
- a variável `RELEASE_APP_ID` (o Client ID do app);
- o secret `RELEASE_APP_PRIVATE_KEY`.

## Runner próprio

Repositórios privados gastam os minutos do GitHub Actions; um runner próprio não gasta. Os repositórios públicos ficam nos runners do GitHub, que são gratuitos, e um runner local neles deixaria o PR de um fork rodar código na sua máquina.

1. Crie um [token fine-grained](https://github.com/settings/personal-access-tokens/new) só com os repositórios privados e as permissões Administration (read and write) e Metadata (read).
2. `cp runner/.env.example runner/.env` e preencha o `GH_TOKEN` (o `.env` não vai para o git). Se você já fez `gh auth login` com uma conta que administra os repositórios, pode pular este passo.
3. `runner/run.sh <repo> [réplicas]`, um por repositório (em conta pessoal o runner é registrado por repositório). Cada réplica pega um job; sem o número, roda uma. O runner aparece em Settings → Actions → Runners. Para manter ligado no boot, use o `systemd` com `ExecStart=/caminho/runner/run.sh <repo>` e `Restart=always` (não testado).
4. No repositório, troque os jobs para `runs-on: ${{ fromJSON(vars.RUNNER_LABELS || '["ubuntu-latest"]') }}` e passe `runs-on: ${{ vars.RUNNER_LABELS || 'ubuntu-latest' }}` aos workflows reutilizáveis deste repositório. Sem a variável tudo roda no GitHub; `gh variable set RUNNER_LABELS --body '["self-hosted"]'` liga o runner e `gh variable delete RUNNER_LABELS` volta ao GitHub. Jobs `macos-latest` continuam nos runners do GitHub.

Como funciona:

- **Um container novo por job.** O `run.sh` usa `docker compose run --rm`: checkouts, `/tmp` e o resto do `$HOME` somem a cada job, menos os caches (abaixo). As imagens ficam no volume do `dind` e no cache do Docker.
- **Imagem.** O `runner/Dockerfile` tem dois alvos: `runner`, a imagem padrão, e `android`, a mesma imagem com as bibliotecas do emulador. O `run.sh` gera a imagem localmente ao iniciar.
- **Arquitetura.** O runner e os containers dos jobs são `linux/amd64`, como o `ubuntu-latest`, também em host arm64, onde rodam emulados (mais lentos); o `dind` continua nativo. `RUNNER_PLATFORM=linux/arm64` no `.env` volta ao nativo.
- **Réplicas e recursos.** As réplicas de um `run.sh` dividem o `dind` e o cache de imagens. `RUNNER_CPUS`, `RUNNER_MEMORY`, `RUNNER_PIDS` e `RUNNER_SHM_SIZE` limitam cada réplica; `DIND_CPUS` e `DIND_MEMORY` limitam o total dos containers que os jobs sobem. Os valores ficam no `runner/.env` (exemplos no `.env.example`); sem eles não há limite, e o `/dev/shm` do runner tem 2 GB, que Chrome, Playwright e o emulador precisam.
- **Docker dos jobs.** O runner usa um daemon `dind` próprio, não o socket do host, e compartilha a rede dele: uma porta publicada por um job (`docker run -p`, testcontainers) responde em `127.0.0.1`. O `run.sh` poda os containers do `dind` entre os jobs.
- **Workspace.** Fica em `/home/runner/work`, como nos runners do GitHub: algumas actions, como o `gitleaks-action`, assumem o workspace dentro do `$HOME`. É um volume montado no mesmo caminho no runner e no `dind`, então um job que monta arquivos do workspace (`docker run -v $GITHUB_WORKSPACE/...`, `container:`) vê o conteúdo. Cada job usa um diretório próprio no volume (`/home/runner/work/job-<id>`), que o `run.sh` cria antes do job e apaga depois. Assim, vários `run.sh` do mesmo repositório rodam jobs em paralelo sem um mexer no workspace do outro. Diretórios esquecidos por um `run.sh` interrompido são apagados depois de 24 horas. `runner/test-workspace.sh` confere isso com Docker local.
- **KVM (emulador Android).** Em host Linux x64 com `/dev/kvm`, o `run.sh` acrescenta `compose.kvm.yml`, que passa o dispositivo ao runner. O job roda como usuário sem root, então o host precisa deixar o `/dev/kvm` com modo `0666`: `echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm4all.rules && sudo udevadm control --reload-rules && sudo udevadm trigger --name-match=kvm`. Nesse host, o runner usa o alvo `android` do `runner/Dockerfile` (bibliotecas de sistema do emulador, como `libX11` e `libpulse`) e ganha o label `kvm`, para um job pedir esse host com `runs-on: [self-hosted, kvm]`. O Android SDK não vem na imagem: o workflow instala (por exemplo, `android-actions/setup-android`) em `ANDROID_HOME`, que fica em um volume de cache. `runner/test-android-image.sh` confere a imagem e os volumes com Docker local.
- **Caches entre jobs.** Android SDK, ferramentas do `mise` e do `setup-*`, `~/.cache` e os caches do Gradle e do Go ficam em volumes. Cada réplica em execução usa os próprios volumes (`gh-<repo>-cache-<arch>-<n>-*`), porque dois jobs em paralelo não podem gravar no mesmo cache. Um job enxerga o que o anterior deixou, mais um motivo para usar o runner só em repositório privado. Nada é podado: para liberar espaço ou descartar um cache corrompido, pare os runners e rode `docker volume ls -q --filter name=gh-<repo>-cache | xargs docker volume rm`. `runner/test-cache-slot.sh` confere os slots.
- **Token.** O container recebe só um token de registro de 1h, gerado pelo `run.sh` a cada ciclo. O `GH_TOKEN` fica no host e um job não o alcança.
- **Encerrar.** Ctrl-C ou SIGTERM remove os containers, o `dind` e os registros dos runners daquele `run.sh` (o nome de cada runner leva o host e o PID do `run.sh`). O volume de imagens fica; para apagá-lo também, `docker compose -p gh-<repo> -f runner/compose.yml down -v`.

Limites:

- O `dind` roda com `privileged: true`: isola do Docker do host, mas privilégio de container não é isolamento perfeito.
- A imagem é a do `myoung34/github-runner` (Ubuntu 24.04), não a imagem de runner do GitHub: `ImageOS` vem vazio e as ferramentas pré-instaladas diferem. Os workflows deste repositório instalam o que precisam pelo `mise`.
- No máximo 16 réplicas por `run.sh` (os slots de cache).
- Réplicas e limites de recursos foram testados só em Mac arm64.
- Testado em Mac arm64 com um backend (`mise run ci`, testcontainers) e um frontend (Playwright com mocks). O volume compartilhado do workspace foi testado em Mac arm64 (`runner/test-workspace.sh`). Em Linux x64 o volume compartilhado e o `/dev/kvm` passaram num workflow de sonda; o diretório por job foi testado em Mac arm64.
- O runner só pega jobs com a máquina ligada e o Docker rodando.

## Padrão dos repositórios

Rulesets, método de merge, permissões do Actions e segurança estão em [`docs/github-standard.md`](docs/github-standard.md), e o [`scripts/github-standard.sh`](scripts/github-standard.sh) aplica tudo em um repositório.

## Versões

Use `@v2`. A tag acompanha o último release `2.x` deste repositório, e o Dependabot de cada consumidor avisa quando houver uma `v3`.
