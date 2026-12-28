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
| [`runner/`](runner/compose.yml) | exemplo | Roda os jobs dos seus repositórios privados em Docker, com um limite para a máquina inteira |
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

1. Crie um [token fine-grained](https://github.com/settings/personal-access-tokens/new) só com os repositórios privados e as permissões Administration (read and write), Actions (read), Variables (read) e Metadata (read).
2. `cp runner/.env.example runner/.env` e preencha o `GH_TOKEN` (o `.env` não vai para o git). Se você já fez `gh auth login` com uma conta que administra os repositórios, pode pular este passo.
3. `mise install` (traz o Go) e `runner/run.sh`. Um processo só atende todos os repositórios.
4. No repositório, troque os jobs para `runs-on: ${{ fromJSON(vars.RUNNER_LABELS || '["ubuntu-latest"]') }}` e passe `runs-on: ${{ vars.RUNNER_LABELS || 'ubuntu-latest' }}` aos workflows reutilizáveis deste repositório. Sem a variável tudo roda no GitHub; `gh variable set RUNNER_LABELS --body '["self-hosted"]'` liga o runner e `gh variable delete RUNNER_LABELS` volta ao GitHub. Jobs `macos-latest` continuam nos runners do GitHub.

O despachante atende os repositórios privados cuja variável `RUNNER_LABELS` contém `self-hosted` e refaz a lista a cada 10 minutos. Para escolher à mão, preencha `REPOS` no `.env`.

| Comando | O que faz |
| --- | --- |
| `runner/run.sh` | Roda o despachante |
| `runner/run.sh status` | Mostra as vagas, os jobs em andamento e a fila |
| `runner/run.sh down` | Remove todos os runners, inclusive os ocupados (pede confirmação). Pare o despachante antes |

Ctrl-C, SIGTERM ou fechar o terminal para o despachante sem matar jobs: os que estão em andamento terminam, e o próximo início os assume.

**Para manter ligado:**

- Linux: copie `runner/gh-dispatcher.service` para `~/.config/systemd/user/`, troque o caminho e rode `systemctl --user enable --now gh-dispatcher && loginctl enable-linger`. O log fica em `journalctl --user -u gh-dispatcher`.
- macOS: copie `runner/com.diaszano.gh-dispatcher.plist` para `~/Library/LaunchAgents/`, troque os caminhos e rode `launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.diaszano.gh-dispatcher.plist`. O log fica em `~/Library/Logs/gh-dispatcher.log`. O Mac não dorme por inatividade, mas dorme se você fechar a tampa.

Como funciona:

- **Fila única.** `MAX_JOBS` limita os jobs da máquina inteira. Quando uma vaga abre, ela vai para o repositório com o job mais antigo na fila; dentro de um repositório, a ordem é a do GitHub. A fila é consultada a cada 5 s, e uma consulta sem novidade não gasta o limite da API.
- **Memória.** Sem valores no `.env`, a memória do Docker (menos 10% para o sistema) é dividida entre os `MAX_JOBS`, e cada parte entre o runner (75%) e o `dind` (25%). Um job que passa do limite morre sozinho, sem derrubar os outros, e o log avisa.
- **Um runner e um `dind` novos por job.** Checkouts, `/tmp`, o resto do `$HOME` e os containers do job somem no fim; ficam as imagens e os caches (abaixo). O `dind` é um daemon Docker próprio, não o socket do host, e o runner usa a rede dele: uma porta publicada pelo job (`docker run -p`, testcontainers) responde em `127.0.0.1`, e dois jobs podem publicar a mesma porta.
- **Imagem.** O `runner/Dockerfile` tem dois alvos: `runner`, a imagem padrão, e `android`, a mesma imagem com as bibliotecas do emulador. O despachante gera a imagem localmente ao iniciar.
- **Arquitetura.** O runner e os containers dos jobs são `linux/amd64`, como o `ubuntu-latest`, também em host arm64, onde rodam emulados (mais lentos); o `dind` continua nativo. `RUNNER_PLATFORM=linux/arm64` no `.env` volta ao nativo.
- **Workspace.** Fica em `/home/runner/work`, como nos runners do GitHub: algumas actions, como o `gitleaks-action`, assumem o workspace dentro do `$HOME`. É um volume montado no mesmo caminho no runner e no `dind`, então um job que monta arquivos do workspace (`docker run -v $GITHUB_WORKSPACE/...`, `container:`) vê o conteúdo. `runner/test-workspace.sh` confere isso com Docker local.
- **KVM (emulador Android).** Em host Linux x64 com `/dev/kvm`, o despachante acrescenta `compose.kvm.yml`, que passa o dispositivo ao runner. O job roda como usuário sem root, então o host precisa deixar o `/dev/kvm` com modo `0666`: `echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm4all.rules && sudo udevadm control --reload-rules && sudo udevadm trigger --name-match=kvm`. Nesse host, o runner usa o alvo `android` do `runner/Dockerfile` (bibliotecas de sistema do emulador, como `libX11` e `libpulse`) e ganha o label `kvm`, para um job pedir esse host com `runs-on: [self-hosted, kvm]`. O Android SDK não vem na imagem: o workflow instala (por exemplo, `android-actions/setup-android`) em `ANDROID_HOME`, que fica em um volume de cache. `runner/test-android-image.sh` confere a imagem e os volumes com Docker local.
- **Caches entre jobs.** Android SDK, ferramentas do `mise` e do `setup-*`, `~/.cache`, os caches do Gradle e do Go e as imagens do `dind` ficam em volumes. Cada vaga de um repositório tem os seus (`gh-<repo>-<vaga>...`), porque dois jobs em paralelo não podem gravar no mesmo cache. Um job enxerga o que o anterior deixou, mais um motivo para usar o runner só em repositório privado. As imagens de uma vaga são apagadas quando passam de 20 GB; o resto não é podado. Para liberar espaço ou descartar um cache corrompido, com o despachante parado e nenhum job em andamento: `docker volume ls -q | grep -E '^gh-<repo>-[0-9]+(_|-cache-)'` lista os volumes; confira e acrescente `| xargs docker volume rm`. Se o nome do repositório tem maiúscula ou ponto, o do volume sai em minúsculas, com `-` no lugar do ponto e um sufixo (`gh-meu-repo-1a2b3c-1`).
- **Token.** O `GH_TOKEN` fica no processo do despachante, no host. O container recebe uma credencial que serve para um runner e um job.
- **Logs.** O log de cada runner fica em `runner/logs/` (os 50 mais recentes).

Quem usava o `run.sh <repo> [réplicas]` pode apagar os volumes antigos: `docker volume ls -q | grep -E '^gh-<repo>(_|-cache-|-android-sdk-)' | xargs docker volume rm`.

Limites:

- O `dind` roda com `privileged: true`: isola do Docker do host, mas privilégio de container não é isolamento perfeito. Os containers também alcançam a sua rede local.
- A imagem é a do `myoung34/github-runner` (Ubuntu 24.04), não a imagem de runner do GitHub: `ImageOS` vem vazio e as ferramentas pré-instaladas diferem. Os workflows deste repositório instalam o que precisam pelo `mise`.
- Dois hosts podem atender os mesmos repositórios, mas não se coordenam: os dois podem subir um runner para o mesmo job, e o que sobrar devolve a vaga em cerca de 20 s.
- O runner só pega jobs com a máquina ligada e o Docker rodando. Um job que espera mais de 24 h na fila falha.
- Em Mac arm64 o x64 é emulado: compilar Go levou quase 5 vezes o tempo do nativo, e em uma de duas execuções de CI o compilador do Go quebrou com SIGSEGV (não se repetiu em 24 compilações isoladas; causa não confirmada). Aumente o `timeout-minutes` dos jobs ou deixe os pesados para um host x64.
- Um build Android com o Gradle em `-Xmx4g` não coube nos 5,3 GB que cada runner recebe com 2 jobs em um Docker de 16 GB. Use `MAX_JOBS=1` nesse caso.
- Testado com jobs reais em Mac arm64 (fila de dois repositórios, dois jobs por vez, despachante morto no meio dos jobs) e em Linux x64. Os serviços do `systemd` e do `launchd`, o KVM e um token fine-grained ainda não foram testados com o despachante.

## Padrão dos repositórios

Rulesets, método de merge, permissões do Actions e segurança estão em [`docs/github-standard.md`](docs/github-standard.md), e o [`scripts/github-standard.sh`](scripts/github-standard.sh) aplica tudo em um repositório.

## Versões

Use `@v2`. A tag acompanha o último release `2.x` deste repositório, e o Dependabot de cada consumidor avisa quando houver uma `v3`.
