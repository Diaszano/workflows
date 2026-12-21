# Runner próprio em Docker — design

## Por quê

Os minutos do GitHub Actions acabaram. Os repos públicos não gastam minutos; os privados sim. Runner próprio continua sem custo (a cobrança de US$ 0,002/min anunciada para 2026 foi adiada). O objetivo é rodar os jobs dos repos privados num runner em Docker no computador do Diaszano, com um exemplo pronto neste repo.

## Metas

- Uma pasta `runner/` com o necessário para subir os runners com `docker compose up -d`.
- Um runner por repo privado (conta pessoal: runner só se registra por repo).
- Adicionar um repo novo custa poucas linhas.
- O consumidor só troca `runs-on` para `self-hosted`, usando o input que os workflows reutilizáveis já têm.
- Os inputs `runs-on` e `codeql-runs-on` passam a aceitar também um array JSON de labels (`'["self-hosted","linux"]'`), sem quebrar quem passa uma label só. Continuam `type: string`, porque `workflow_call` não tem input array.

## Fora do escopo

- Repos públicos: continuam nos runners do GitHub (são grátis, e runner local em repo público deixa PR de fork rodar código na máquina).
- Jobs `macos-latest` (Swift): o runner roda containers Linux.
- Organização, ARC/Kubernetes, autoscaling, imagem própria.
- Trocar os padrões `ubuntu-latest` dos workflows e templates: cada consumidor escolhe.

## Abordagens

| | Abordagem | Resultado |
| :--- | :--- | :--- |
| A | docker compose com `myoung34/github-runner` + `dind` | **Escolhida.** Registro e modo efêmero já vêm prontos; só um script curto (`run.sh`) cria o container novo por job |
| B | Imagem oficial `ghcr.io/actions/actions-runner` + entrypoint nosso | Descartada: manteríamos o script de registro que a A já tem |
| C | Runner instalado direto no host, sem Docker | Descartada: não é Docker e o ambiente não é o do `ubuntu-latest` |

## O design

- `runner/compose.yml`: dois serviços. O `dind` (`docker:29.10.2-dind`, `privileged`) guarda as imagens num volume nomeado. O `runner` (`myoung34/github-runner`, `EPHEMERAL=true`, `RUN_AS_ROOT=false`) compartilha a rede do `dind` (`network_mode: service:dind`), então as portas publicadas pelos jobs respondem em `127.0.0.1`.
- `runner/run.sh <repo>`: sobe o `dind`, e a cada ciclo gera um token de registro de 1h com `gh` e roda `docker compose run --rm runner`, que atende um job e some. Entre os jobs poda os containers do `dind` (as imagens ficam). Um `trap` remove o container, o `dind` e o registro ao encerrar.
- Efêmero de verdade: cada job roda num container novo, sem `$HOME`, `/tmp` nem checkouts antigos.
- `runner/.env.example`: `GH_TOKEN` (fine-grained, Administration: read and write e Metadata: read só nos repos privados), lido só pelo `run.sh`, no host. O `.env` real vai no `.gitignore`.
- Seção no `README.md`: criar o token, rodar o `run.sh` por repo e ligar o runner com a variável `RUNNER_LABELS`.

## Riscos conhecidos

- O `dind` é `privileged`. Ele isola do Docker do host, mas um container privilegiado não é um isolamento perfeito.
- O container do runner nunca recebe o `GH_TOKEN`, só um token de registro de 1h, então um job não lê um token com acesso aos seus repos.
- A imagem não é a de runner do GitHub (`ImageOS` vazio, outras ferramentas pré-instaladas). O `mise` instala o que os workflows pedem.
- O runner só pega jobs com a máquina ligada e o Docker rodando.

## Validação

Em Mac arm64, com o runner registrado em repositórios privados:

- `callia-backend`: `mise run ci` passa (79 testes, 0 pulados), com testcontainers subindo `postgres:17-alpine` no `dind`.
- `callia-admin`: `playwright install --with-deps` e a suíte mockada passam (12 testes).
- Dois jobs seguidos: o segundo não vê os arquivos do primeiro.
- `SIGTERM` no `run.sh` remove container, `dind` e registro e mantém o volume de imagens.

Não testado: Linux x64, KVM (emulador Android) e jobs em paralelo.
