# Despachante de runners em Go — design

Substitui o `run.sh`, o `pick.sh` e o `prepare-work.sh` de `runner/`. Continua o design de 2026-12-21 (`2026-12-21-self-hosted-runner-design.md`).

## Por quê

Hoje cada repositório tem réplicas próprias e nenhum limite comum. Com vários repositórios na mesma máquina, os jobs somados estouram a memória, e o GitHub responde "runner lost communication". Além disso, os jobs dependem do processo do `run.sh`: se o terminal ou a sessão SSH cai, o script remove os containers e mata o que estava rodando.

O dono da máquina quer deixar todos os repositórios ligados, com os jobs esperando a vez, sem sobrecarregar o host.

Números que orientam o design (285 jobs recentes em 6 repositórios, dois hosts): pico de 9 jobs ao mesmo tempo, entre fila e execução; espera mediana de 3 s, p90 de 66 s, máxima de 65 min.

## Metas

- Um limite de jobs para a máquina inteira (`MAX_JOBS`), dividido entre os repositórios.
- Fila por ordem de chegada entre todos os repositórios.
- Job pego em até ~5 s quando há vaga, mais o tempo de subir o container.
- Queda do terminal, da sessão SSH ou do próprio despachante não mata job em andamento.
- Nenhuma credencial reutilizável dentro do container do job.
- Funciona em macOS arm64 e Linux x64 (com KVM quando existir).

## Fora do escopo

- Repositórios públicos: o despachante se recusa a atendê-los.
- Kubernetes, organização, webhooks, vários hosts coordenados.
- Interface gráfica, métricas, prioridade entre repositórios.

## O que seria um fracasso

- Um job rodar duas vezes, ou ser morto por engano pela limpeza.
- Precisar de atenção manual depois de reiniciar a máquina.

## Abordagens

| | Abordagem | Resultado |
| :--- | :--- | :--- |
| A | Go, consultando a API REST com ETag, e runners JIT | **Escolhida** |
| B | Go com o cliente oficial [`actions/scaleset`](https://github.com/actions/scaleset) | Descartada |
| C | O mesmo que A, em bash | Descartada |

**Por que não B.** Ele avisa na hora, por conexão aberta, mas cada repositório teria seu próprio conjunto e o limite global não cabe no protocolo:

- Com capacidade 0, os jobs esperando ficam invisíveis ([#133](https://github.com/actions/scaleset/issues/133)). Não dá para saber qual repositório deve receber a próxima vaga. Anunciar a mesma vaga a vários conjuntos faz o GitHub atribuir mais jobs do que cabem.
- Depois de reabrir a sessão, um job pode levar minutos para ser atribuído ([#156](https://github.com/actions/scaleset/issues/156), [#162](https://github.com/actions/scaleset/issues/162)). Reiniciar o despachante é caso comum aqui.
- Está em public preview, e os labels de um conjunto não mudam depois de criados ([#140](https://github.com/actions/scaleset/issues/140)).

**Por que não C.** Estado, reconciliação e retomada em bash ficam frágeis e difíceis de testar.

**O custo de A.** O GitHub recomenda webhooks em vez de consulta periódica, mas webhook exigiria expor a máquina na internet. Uma resposta 304 não conta no limite principal ([documentação](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)). Medido em 2026-12-28: cinco consultas repetidas com `If-None-Match` a `actions/runs?status=queued` devolveram 304 e não gastaram nada.

## Decisões de quem pediu

- Limite global com fila, em vez de réplicas por repositório.
- Uma ferramenta em Go.
- Continua em Docker, neste repositório.

O resto abaixo são escolhas do design.

## O design

### Forma

Um binário, `runner/dispatcher/`, com `go.mod` próprio e **só a biblioteca padrão**. Ele fala com o GitHub por `net/http` e com o Docker executando `docker compose` e `docker`.

Usar a CLI em vez do SDK do Docker é proposital: o SDK ignora os contextos da CLI, e o Docker desta máquina roda em um contexto que não é o padrão. A CLI também reaproveita o `compose.yml` e o `compose.kvm.yml`, e não traz dependências de terceiros a um processo que guarda um token de administração.

### Comandos

```
dispatcher            roda o despachante em primeiro plano (o que o serviço executa)
dispatcher status     vagas, jobs em andamento e fila
dispatcher down       para tudo: remove runners, inclusive ocupados, e os dinds
```

`status` e `down` leem o Docker e o GitHub, sem falar com o processo principal. `down` pede confirmação se houver job em andamento e recusa rodar enquanto o despachante estiver ativo.

### Configuração (`runner/.env`)

| Variável | Padrão | Uso |
| :--- | :--- | :--- |
| `GH_TOKEN` | `gh auth token` | API do GitHub |
| `OWNER` | `Diaszano` | Dono dos repositórios |
| `REPOS` | vazio = detectar | Lista `repo` ou `repo:máximo`, separada por espaço |
| `MAX_JOBS` | `min(CPUs/3, memória útil/6 GB)`, no mínimo 1 | Jobs ao mesmo tempo na máquina |
| `POLL_INTERVAL` | `5s` | Intervalo da consulta |
| `LABELS` | `docker` (+ `kvm` com `/dev/kvm`) | Somados a `self-hosted`, `Linux` e `X64`/`ARM64` |
| `RUNNER_CPUS`, `RUNNER_MEMORY`, `RUNNER_PIDS`, `RUNNER_SHM_SIZE`, `DIND_CPUS`, `DIND_MEMORY`, `RUNNER_PLATFORM` | os atuais | Por job |

CPUs e memória vêm do `docker info`, não do host: no macOS a VM é menor que a máquina.

**Memória.** A memória útil é o total menos 10% (no mínimo 1 GB) para o sistema. Cada job recebe memória útil ÷ `MAX_JOBS`, **somando runner e `dind`**: 75% para o runner e 25% para o `dind`. Assim a soma dos limites nunca passa da máquina, e um job que exagera morre sozinho. Numa VM de 16 GB e 9 CPUs isso dá 2 jobs, com 5,4 GB no runner e 1,8 GB no `dind`; com 3 jobs seriam 3,6 GB no runner, menos que os 4 GB de heap de um build Gradle comum. `RUNNER_MEMORY` e `DIND_MEMORY` substituem a divisão; se a soma passar da memória útil, o despachante avisa ao iniciar.

`REPLICAS` deixa de existir; se estiver definida, o despachante avisa e ignora.

**Detecção.** Com `REPOS` vazio, atende os repositórios privados e não arquivados de `OWNER` cuja variável `RUNNER_LABELS` contém `self-hosted`. Refaz a lista a cada 10 min. Sair da lista impede jobs novos e não afeta os que rodam. Um repositório público, mesmo listado em `REPOS`, é recusado com erro no log.

### O ciclo

A cada `POLL_INTERVAL`, em série (o GitHub pede para não paralelizar):

1. **Reconciliar.** Ler do Docker os containers do despachante. Limpar os que terminaram. As vagas livres são `MAX_JOBS` menos os runners vivos.
2. **Sem vaga livre e sem runner ocioso, parar aqui.** A fila não precisa ser consultada. O término de um runner (`docker wait`) dispara o próximo ciclo na hora.
3. **Consultar.** Para cada repositório, `actions/runs?status=queued` e `?status=in_progress`. Para cada run ativo, `actions/runs/{id}/jobs`. Um run em andamento também precisa ser aberto, porque jobs com `needs` entram na fila depois. Toda consulta usa o ETag guardado em memória; um 304 reaproveita a resposta anterior.
4. **Filtrar.** Ficam os jobs com `status=queued` cujos labels estão todos entre os do runner, sem diferenciar maiúsculas.
5. **Descontar** de cada repositório os runners já criados que ainda não pegaram job. Sem isso, o mesmo job geraria um runner por ciclo.
6. **Escolher** por `created_at` do job, do mais antigo para o mais novo, respeitando o máximo do repositório, até acabar a vaga.
7. **Subir** um runner para cada escolhido, em paralelo ao ciclo: esperar um `dind` não atrasa os outros. A vaga conta como ocupada desde a escolha.

O runner é do repositório, não de um job específico: quem decide qual job ele pega é o GitHub. A ordem de chegada vale entre repositórios; dentro de um, é a do GitHub.

### Um job: runner + dind próprios

Hoje as réplicas de um repositório dividem o `dind`: portas publicadas colidem e um job enxerga os containers do outro. Aqui **cada job tem o próprio par** runner + `dind`.

- **Slot.** Cada job ocupa o menor slot livre do seu repositório, `gh-<repo>-<n>`, que é o nome do projeto do Compose. Os volumes (`dind-data`, `work` e os caches do PR #28, com a arquitetura no nome) pertencem ao slot, então dois jobs nunca gravam no mesmo cache, e o menor slot, o mais quente, é reutilizado primeiro. O slot livre sai da lista de containers vivos; os arquivos de lock do `cache_slot` deixam de existir.
- **Subida.** `docker compose -p gh-<repo>-<n> up -d` do `dind`; esperar ele responder (até 60 s); apagar dele todos os containers, redes e volumes, que podem ter sobrado de uma queda; recriar o diretório de trabalho; pedir o JIT; subir o runner **solto** (`-d`), sem `--rm`, para o código de saída e o log continuarem legíveis. A imagem do runner é construída ao iniciar o despachante, como hoje.
- **Fim.** Guardar o log em `runner/logs/<repo>-<data>-<nome>.log` (os 50 mais recentes), apagar containers, redes e volumes de dentro do `dind`, remover runner e `dind`. Ficam as imagens, o cache de build e os caches do PR #28.
- **Disco.** Se imagens e cache de build do slot passarem de 20 GB (`docker system df` no `dind`), o volume `dind-data` é apagado inteiro e o próximo job começa frio. O `docker image prune` por idade não serve: ele olha a data de criação da imagem, não o último uso, e apagaria as imagens de base a cada job.
- **Identificação.** Labels do Docker em cada container: `dispatcher.repo`, `dispatcher.slot`, `dispatcher.created` e, só no runner, `dispatcher.runner-id`. O Docker é a única fonte de estado; não há banco nem arquivo de estado.

Custo aceito: cada slot tem o próprio cache de imagens, o que ocupa mais disco.

### Retomada e encerramento

- **Início.** Uma trava (`flock` em `~/.local/state/gh-dispatcher/<ID do daemon Docker>.lock`) impede dois despachantes no mesmo Docker, mesmo a partir de outra cópia do repositório. Os containers que já existem são adotados pelos labels.
- **Ctrl-C ou SIGTERM.** Para de pegar jobs, remove os runners ociosos e sai. **Jobs em andamento continuam**, e o próximo início os adota.
- **Queda do processo.** O mesmo, sem a limpeza dos ociosos, que o próximo início faz.
- **Serviço.** O README traz uma unidade `systemd` de usuário (com `loginctl enable-linger`) e um `launchd` com `caffeinate -i`, para o Mac não dormir no meio de um job. Com o `systemd`, `KillMode=process`.

### Runner que não pega job

Se o job for cancelado, ou outro host o pegar, o runner fica ocioso e segura uma vaga. Dois hosts podem atender os mesmos repositórios sem coordenação: os dois veem o mesmo job, e o que perder devolve a vaga logo. O runner é removido 20 s depois de subir, se o repositório não tiver mais job na fila, ou depois de 2 min, se tiver:

1. `DELETE /repos/{o}/{r}/actions/runners/{id}`.
2. Só se o GitHub aceitar, remover os containers. O GitHub recusa apagar um runner ocupado, e essa recusa é a proteção contra matar um job que acabou de começar.

Se o runner sair em menos de 30 s sem ter pegado job, o repositório espera 30 s, 1 min, 2 min, até 10 min, antes da próxima tentativa. Um job concluído zera a espera.

### Segurança

- **JIT em vez de token de registro.** `POST /repos/{o}/{r}/actions/runners/generate-jitconfig` devolve uma configuração que vale para um runner e um job. O token de registro atual vale 1 h e permitiria a um job registrar outros runners.
- **O `GH_TOKEN` só existe no processo do despachante.** Não vai para argumento de linha de comando, log, container nem ambiente do `docker`. A configuração JIT vai para o Compose por variável de ambiente do processo filho, nunca por argumento.
- **Permissões mínimas** (fine-grained, só nos repositórios atendidos): Administration (read and write), Actions (read), Variables (read), Metadata (read).
- **Isolamento.** Containers, `dind`, rede, workspace e caches nunca são divididos entre repositórios, nem entre jobs simultâneos.
- **Limites conhecidos.** O `dind` é `privileged`: protege de acidente, não de um job hostil. Os caches passam de um job para o seguinte do mesmo repositório, então uma branch maliciosa poderia contaminar o build de release. Os containers alcançam a rede local. Por isso só repositórios privados e de confiança.

### Falhas da API

| Situação | Reação |
| :--- | :--- |
| Rede fora, 5xx | Recuo exponencial de 5 s a 2 min. Jobs em andamento seguem |
| 403/429 com `Retry-After`, ou `x-ratelimit-remaining: 0` | Esperar o tempo indicado; sem indicação, 1 min e recuo |
| 401 | Encerrar com mensagem clara |
| 403/404 em um repositório | Avisar uma vez com a permissão provável e tentar de novo só na próxima detecção |
| Docker fora | Recuo exponencial; não consultar a fila |

### Log

Uma linha por evento, com `log/slog` em texto: job pego, terminado (com duração), runner ocioso removido, mudança na lista de repositórios e erros, sempre com as vagas em uso (`2/2 rodando`). Nada por ciclo. A quantidade esperando aparece só no `status`, que consulta o GitHub na hora, porque com a máquina cheia o ciclo não lê a fila.

## O que muda no repositório

| Arquivo | Mudança |
| :--- | :--- |
| `runner/dispatcher/` | Novo |
| `runner/compose.yml` | JIT no lugar das variáveis de registro; labels do Docker; volumes por slot |
| `runner/run.sh` | Vira um atalho: compila se preciso e executa o binário |
| `runner/prepare-work.sh`, `pick.sh`, `test-pick.sh`, `test-cache-slot.sh` | Removidos |
| `runner/test-workspace.sh`, `test-android-image.sh` | Adaptados ao novo Compose |
| `runner/.env.example`, `README.md`, `mise.toml`, CI | Configuração, uso, serviço, Go e `go test` |

O PR #28 (x64 e caches) entra antes, sem o `pick.sh`. Workflows e a variável `RUNNER_LABELS` dos repositórios não mudam. Os volumes antigos deixam de ser usados, e o README diz como apagá-los.

## Verificar antes de construir

Um teste descartável, num repositório privado, porque o resto depende disto:

1. `generate-jitconfig` funciona em repositório de conta pessoal, com `runner_group_id: 1` e o token fine-grained.
2. `/actions-runner/run.sh` da imagem atual sobe com `ACTIONS_RUNNER_INPUT_JITCONFIG`, como usuário `runner` e sem o entrypoint da imagem.
3. `work_folder` aceita `/home/runner/work/...`. Se não aceitar, montar o volume no caminho relativo equivalente.
4. O `DELETE` recusa mesmo um runner ocupado.

Se 1 ou 2 falhar, usar o registro atual com token de 1 h, com nome único por runner e o ID obtido por esse nome depois do registro, e anotar a perda de segurança. Se 3 falhar, vale a alternativa acima. **Se 4 falhar, parar e rever o design**: a remoção de ociosos e o SIGTERM dependem dessa recusa.

**Resultado (2026-12-28, Mac arm64 com a imagem x64 emulada):** os quatro passaram, com o token do `gh` (escopo `repo`). O token fine-grained não foi testado.

1. JIT criado em repositório de conta pessoal, com `runner_group_id: 1`.
2. O runner ficou ouvindo jobs com `--user runner`, sem o entrypoint da imagem e sem mudança no Dockerfile.
3. `work_folder: /home/runner/work` é aceito: o workspace foi `/home/runner/work/<repo>/<repo>`.
4. `DELETE` de um runner ocupado devolve **422**, e o job terminou com sucesso. Depois do job, o runner devolve 404.

A configuração JIT não aparece no ambiente dos passos, mas um job consegue lê-la em `/proc` dos processos do runner. O dano é pequeno: ela vale só para aquele runner, que atende um job e deixa de existir.

## Testes

- **Unidade, sem rede nem Docker** (`httptest` e um executor de comandos falso): ordem entre repositórios, máximo por repositório, desconto dos runners ociosos, divisão da memória, labels, slots, 304, recuo, recusa de repositório público e token ausente de log e de argumentos.
- **Docker real, GitHub falso:** adotar containers depois de matar o processo; SIGTERM preserva o runner ocupado; dois slots publicam a mesma porta sem colidir.
- **Manual, com jobs reais:** com `MAX_JOBS=2`, disparar 4 jobs em 2 repositórios, um deles com build Android. Nunca há mais de 2 rodando, todos terminam, e matar o despachante no meio não derruba nenhum.

## Fica para quem construir

Divisão em arquivos e pacotes, textos das mensagens, formato do `status` e forma do executor falso.
