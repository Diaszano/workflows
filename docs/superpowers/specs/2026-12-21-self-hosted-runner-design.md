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
| A | docker compose com `myoung34/github-runner` | **Escolhida.** Registro, modo efêmero e remoção já vêm prontos; nada de script nosso |
| B | Imagem oficial `ghcr.io/actions/actions-runner` + entrypoint nosso | Descartada: manteríamos o script de registro que a A já tem |
| C | Runner instalado direto no host, sem Docker | Descartada: não é Docker e o ambiente não é o do `ubuntu-latest` |

## O design

- `runner/compose.yml`: um bloco comum (âncora YAML `x-runner`) com a imagem, `RUNNER_SCOPE=repo`, `EPHEMERAL=1`, `ACCESS_TOKEN` vindo do `.env`, `restart: always` e o `/var/run/docker.sock` montado. Cada serviço só define `REPO_URL` (e o nome).
- Efêmero: cada registro roda um job; o `restart: always` reinicia o mesmo container (não é um container limpo: `$HOME`, `/tmp` e checkouts antigos permanecem até `docker compose up -d --force-recreate`).
- `runner/.env.example`: o `ACCESS_TOKEN` (fine-grained, Administration: read and write e Metadata: read só nos repos privados). O `.env` real vai no `.gitignore`.
- Seção no `README.md`: criar o token, copiar o `.env`, listar os repos no compose, `docker compose up -d`, e trocar `runs-on` para `self-hosted` nos workflows do repo.

## Riscos conhecidos

- O `docker.sock` montado dá ao job controle do Docker do host. Aceito por serem repos próprios e privados; é o que faz o `docker.yml` funcionar.
- O `ACCESS_TOKEN` fica na configuração do container e um job lê pelo socket (`docker inspect`): é a mesma fronteira de confiança do socket, mas o token alcança todos os repos listados.
- O runner só pega jobs com a máquina ligada e o Docker rodando.

## Para quem implementar

- Fixar a versão da imagem (tag, não `latest`) e deixar o Dependabot (`docker-compose`) atualizá-la se o ecossistema estiver disponível.
- Validar com um repo privado real: um job `runs-on: self-hosted` que roda o `actions/setup` deste repo.
