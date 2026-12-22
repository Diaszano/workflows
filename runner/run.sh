#!/usr/bin/env bash
# Runners efêmeros em Docker, um container novo por job. Uso: runner/run.sh <repo> [réplicas]
# As réplicas pegam jobs em paralelo e dividem o dind (e o cache de imagens). Limites de CPU e memória: .env.example.
# Ao encerrar (Ctrl-C, SIGTERM), remove os containers, o dind e os registros dos runners; o volume de imagens fica.
set -uo pipefail
cd "$(dirname "$0")" || exit 1
# shellcheck source=/dev/null
[ -f .env ] && { set -a; . ./.env; set +a; }

die() { echo "$*" >&2; exit 1; }
log() { printf '%s [%s] %s\n' "$(date +%T)" "$1" "$2" >&2; }

REPO="${1:?uso: $0 <repo> [réplicas]}"
REPLICAS="${2:-${REPLICAS:-1}}"
# 16: os slots do Android SDK (android_sdk_volume)
[[ "$REPLICAS" =~ ^[1-9][0-9]*$ ]] && [ "$REPLICAS" -le 16 ] || die "réplicas: de 1 a 16 (recebi '$REPLICAS')"
command -v docker >/dev/null || die "docker não encontrado"
gh auth status >/dev/null 2>&1 || die "gh sem acesso ao GitHub: preencha GH_TOKEN em runner/.env ou rode gh auth login"
OWNER="${OWNER:-Diaszano}"
P="gh-$REPO"
# Único por run.sh: o cleanup só remove os registros deste processo, não os de outro run.sh do mesmo repositório
RUNNER_NAME_PREFIX="docker-$REPO-$(hostname -s)-$$"
export REPO OWNER RUNNER_NAME_PREFIX
FILES=(-f compose.yml) KVM=
# Emulador Android: só em host com KVM (Linux x64). O label kvm deixa um job pedir esse host: runs-on: [self-hosted, kvm]
if [ -c /dev/kvm ]; then KVM=1 FILES+=(-f compose.kvm.yml); LABELS="${LABELS:-docker},kvm"; fi
export LABELS="${LABELS:-docker}"
# shellcheck source=SCRIPTDIR/prepare-work.sh
. ./prepare-work.sh
compose() { docker compose -p "$P" "${FILES[@]}" "$@"; }

# shellcheck disable=SC2329 # chamada pelo trap de EXIT
cleanup() {
  trap - EXIT INT TERM
  # shellcheck disable=SC2046 # lista de PIDs
  kill $(jobs -p) 2>/dev/null
  ids=$(docker ps -aq --filter "label=com.docker.compose.project=$P" --filter "label=com.docker.compose.service=runner")
  # shellcheck disable=SC2086 # $ids é uma lista de IDs: o word splitting é intencional
  [ -z "$ids" ] || docker rm -f $ids >/dev/null 2>&1
  compose down --remove-orphans >/dev/null 2>&1
  for id in $(gh api --paginate "repos/$OWNER/$REPO/actions/runners" --jq ".runners[]|select(.name|startswith(\"$RUNNER_NAME_PREFIX\"))|.id" 2>/dev/null); do
    gh api -X DELETE "repos/$OWNER/$REPO/actions/runners/$id" >/dev/null 2>&1
  done
}

# Uma réplica: registra um runner, roda um job, limpa e repete.
worker() {
  local n="$1" token start
  if [ -n "$KVM" ]; then
    android_sdk_volume "$P" || { log "$n" "sem slot livre de Android SDK"; return 1; }
    log "$n" "Android SDK no volume $ANDROID_SDK_VOLUME"
  fi
  while true; do
    token=$(gh api -X POST "repos/$OWNER/$REPO/actions/runners/registration-token" --jq .token) \
      || { log "$n" "falha ao gerar o token de registro; nova tentativa em 15s"; sleep 15; continue; }
    # Workdir próprio por job: ver prepare-work.sh
    RUNNER_TOKEN="$token" RUNNER_WORKDIR="/home/runner/work/job-$$-$n-$RANDOM"
    export RUNNER_TOKEN RUNNER_WORKDIR
    prepare_work "$P" "$RUNNER_WORKDIR" "${FILES[@]}" || { log "$n" "falha ao preparar o workspace"; sleep 15; continue; }
    start=$SECONDS
    compose run --rm -T runner
    # Runner que caiu logo (registro recusado, imagem quebrada): espera, em vez de martelar a API do GitHub
    [ $((SECONDS - start)) -ge 30 ] || { log "$n" "o runner saiu em menos de 30s; nova tentativa em 30s"; sleep 30; }
    drop_work "$P" "$RUNNER_WORKDIR" "${FILES[@]}" >/dev/null 2>&1
    # Containers, redes e imagens órfãos; o filtro poupa o que um job de outra réplica acabou de criar
    compose exec -T dind docker system prune -f --filter until=1h >/dev/null 2>&1
    sleep 2
  done
}

trap cleanup EXIT
trap 'exit 130' INT TERM   # o exit dispara o trap de EXIT

compose build -q runner || exit 1
compose up -d dind || exit 1
# Sem isso o primeiro job pode começar antes do daemon e falhar no primeiro `docker`
for _ in $(seq 60); do compose exec -T dind docker info >/dev/null 2>&1 && break; sleep 1; done
compose exec -T dind docker info >/dev/null 2>&1 || die "o dind não respondeu em 60s"
# Com KVM, um slot real: sem ele o compose criaria um volume android-sdk avulso
RUNNER_UID="$(ANDROID_SDK_VOLUME="$P-android-sdk-1" compose run --rm --no-deps -T --entrypoint id runner -u runner)" || die "não consegui ler o uid do runner"
export RUNNER_UID

log main "$REPLICAS réplica(s) de $OWNER/$REPO, labels $LABELS"
for n in $(seq "$REPLICAS"); do worker "$n" & done
# Em background + wait: o bash só trata o sinal quando o comando em foreground termina; com wait, na hora
wait
die "todas as réplicas pararam"
