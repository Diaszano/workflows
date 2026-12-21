# Padrão dos repositórios no GitHub

Configuração que todo repositório de [@Diaszano](https://github.com/Diaszano) segue. O [`scripts/github-standard.sh`](../scripts/github-standard.sh) aplica tudo o que está aqui e pode ser rodado de novo a qualquer momento:

```bash
scripts/github-standard.sh Diaszano/meu-repo                      # checks pr-checks e quality
scripts/github-standard.sh Diaszano/meu-repo e2e docker           # checks extras do repositório
DIRECT_PUSH=1 scripts/github-standard.sh Diaszano/homebrew-tap    # sem PR obrigatório
DRY_RUN=1 scripts/github-standard.sh Diaszano/meu-repo            # só mostra as chamadas
```

## Merge

| Configuração | Valor | Por quê |
| :--- | :--- | :--- |
| Métodos de merge | só squash | Um PR vira um commit na `main`. O semantic-release lê cada mudança uma vez e o changelog não repete entradas |
| Título do squash | título do PR | É o título que o `pr-checks` valida, então o commit na `main` sempre é um Conventional Commit |
| Corpo do squash | mensagens dos commits | Mantém em inglês o que foi escrito nos commits; o corpo do PR é em português |
| Auto-merge | ligado | O PR entra sozinho quando os checks passam |
| Atualizar branch pelo botão | ligado | |
| Apagar o branch após o merge | ligado | |

## Ruleset `main`

Vale para o branch padrão.

| Regra | Valor |
| :--- | :--- |
| Apagar o branch | bloqueado |
| Force-push | bloqueado |
| Histórico linear | obrigatório |
| Pull request | obrigatório, sem aprovação mínima, só squash |
| Checks obrigatórios | `pr-checks` e `quality`, mais os jobs próprios do repositório; só valem quando vêm do GitHub Actions |
| Branch atualizado antes do merge | exigido; o `auto-merge.yml` atualiza sozinho os PRs que estão com auto-merge ligado |
| Revisão do Copilot | a cada push, inclusive em rascunho |
| Bypass | só o app de release, que faz o commit `chore(release): X [skip ci]` |

Não há aprovação mínima porque os repositórios têm um único mantenedor; quem segura o merge são os checks.

## Ruleset `release tags`

Vale para `v*.*.*` (ajuste com `TAG_PATTERN` onde o formato for outro).

| Regra | Valor |
| :--- | :--- |
| Criar | só o app de release |
| Mover ou apagar | bloqueado |

Uma versão publicada não muda. A tag móvel `v2` deste repositório não casa com o padrão e continua livre.

## Merge automático

PRs do Dependabot e o PR semanal do `mise-tools` entram sozinhos: o auto-merge é ligado na abertura, e o merge acontece quando o branch está atualizado com a `main` e todos os checks obrigatórios passaram. A cada push na `main`, o `auto-merge.yml` atualiza os PRs que ficaram para trás.

O merge é feito com o token do app de release, porque um merge feito com o `GITHUB_TOKEN` não dispara o release. As execuções disparadas pelo Dependabot só enxergam os secrets do Dependabot, então `RELEASE_APP_PRIVATE_KEY` e `RELEASE_APP_ID` também precisam existir lá:

```bash
gh secret set RELEASE_APP_PRIVATE_KEY --app dependabot -R Diaszano/meu-repo < chave.pem
gh secret set RELEASE_APP_ID --app dependabot -R Diaszano/meu-repo --body "<client id>"
```

Fica de fora onde não há checks obrigatórios (`DIRECT_PUSH=1`): lá o auto-merge entraria na hora, sem validação.

## Actions

| Configuração | Valor |
| :--- | :--- |
| Permissão padrão do `GITHUB_TOKEN` | leitura; cada job pede o que precisa |
| Actions aprovarem pull requests | desligado |
| Workflows de PRs de fork, repositórios públicos | aprovação manual para todo colaborador externo (`all_external_contributors`) |
| Workflows de PRs de fork, repositórios privados | não rodam |

## Segurança

| Configuração | Valor |
| :--- | :--- |
| Alertas do Dependabot | ligado |
| Atualizações de segurança do Dependabot | ligado |
| Secret scanning e push protection | ligado nos repositórios públicos |
| Relato privado de vulnerabilidade | ligado nos repositórios públicos |

Nos repositórios privados o secret scanning depende de plano pago e fica de fora.

## Recursos

Issues ligadas; wiki e projects desligados. A documentação mora no próprio repositório.

## Arquivos

| Arquivo | Origem |
| :--- | :--- |
| `.github/workflows/ci.yml`, `release.yml`, `mise-tools.yml`, `auto-merge.yml` | [`templates/`](../templates) |
| `.github/dependabot.yml` | [`templates/dependabot.yml`](../templates/dependabot.yml) |
| `.github/PULL_REQUEST_TEMPLATE.md` | [`templates/PULL_REQUEST_TEMPLATE.md`](../templates/PULL_REQUEST_TEMPLATE.md) |
| `mise.toml` | [`templates/mise/`](../templates/mise) |
| `.releaserc.json` | [`templates/releaserc.json`](../templates/releaserc.json) |

## App de release

Cada repositório precisa do app instalado, da variável `RELEASE_APP_ID` e do secret `RELEASE_APP_PRIVATE_KEY`. O script põe o app no bypass dos dois rulesets.

## Exceções

| Repositório | Diferença | Motivo |
| :--- | :--- | :--- |
| `homebrew-tap` | `DIRECT_PUSH=1`: sem PR nem checks obrigatórios | Os releases dos outros repositórios fazem push de fórmulas direto na `main` |
| `SpamBlocker` | `DIRECT_PUSH=1` | É um fork; exigir PR impede a sincronização com o upstream |
| `TFT_eSPI_ESP8266` | `NO_QUALITY=1`, com `build`, `lint`, `arduino-lint`, `pio-pack`, `docs` e `analyze` | Os jobs próprios já cobrem o que o `quality` faria |
| `netrack` | `TAG_PATTERN='netrack-v*.*.*'` | As tags têm o nome do pacote como prefixo |
| `Containers` | `TAG_PATTERN='*.*.*'` | As tags não têm o prefixo `v` |
| `bearos` | ainda sem o padrão | O branch padrão é um branch de feature; entra quando virar `main` |
