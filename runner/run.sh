#!/usr/bin/env bash
# Runner efêmero em Docker, um container novo por job. Uso: runner/run.sh <repo>
# Ao encerrar (Ctrl-C, SIGTERM), remove o container, o dind e o registro do runner; o volume de imagens fica.
set -uo pipefail
cd "$(dirname "$0")" || exit 1
# shellcheck source=/dev/null
[ -f .env ] && { set -a; . ./.env; set +a; }

REPO="${1:?uso: $0 <repo>}"
OWNER="${OWNER:-Diaszano}"
P="gh-$REPO"
export REPO OWNER RUNNER_NAME_PREFIX="docker-$REPO"
FILES=(-f compose.yml)
# Emulador Android: só em host com KVM (Linux x64)
[ -c /dev/kvm ] && FILES+=(-f compose.kvm.yml)
# shellcheck source=SCRIPTDIR/prepare-work.sh
. ./prepare-work.sh
if [ "${#FILES[@]}" -gt 1 ]; then android_sdk_volume "$P" || { echo "no free Android SDK slot" >&2; exit 1; }; fi

cleanup() {
  trap - EXIT INT TERM
  ids=$(docker ps -aq --filter "label=com.docker.compose.project=$P" --filter "label=com.docker.compose.service=runner")
  # shellcheck disable=SC2086 # $ids é uma lista de IDs: o word splitting é intencional
  [ -z "$ids" ] || docker rm -f $ids >/dev/null 2>&1
  docker compose -p "$P" "${FILES[@]}" down --remove-orphans >/dev/null 2>&1
  for id in $(gh api "repos/$OWNER/$REPO/actions/runners" --jq ".runners[]|select(.name|startswith(\"$RUNNER_NAME_PREFIX\"))|.id" 2>/dev/null); do
    gh api -X DELETE "repos/$OWNER/$REPO/actions/runners/$id" >/dev/null 2>&1
  done
}
trap cleanup EXIT
trap 'exit 130' INT TERM   # o exit dispara o trap de EXIT

# Android image (compose.kvm.yml): build or refresh it once per run.sh start
[ "${#FILES[@]}" -gt 1 ] && { docker compose -p "$P" "${FILES[@]}" build -q runner || exit 1; }
docker compose -p "$P" "${FILES[@]}" up -d dind || exit 1
while true; do
  RUNNER_TOKEN=$(gh api -X POST "repos/$OWNER/$REPO/actions/runners/registration-token" --jq .token) || { sleep 15; continue; }
  export RUNNER_TOKEN
  # Own workdir per job: see prepare-work.sh
  export RUNNER_WORKDIR="/home/runner/work/job-$$-$RANDOM"
  prepare_work "$P" "$RUNNER_WORKDIR" "${FILES[@]}" || { sleep 15; continue; }
  # Em background + wait: o bash só trata o sinal quando o comando em foreground termina; com wait, na hora
  docker compose -p "$P" "${FILES[@]}" run --rm -T runner &
  wait $!
  drop_work "$P" "$RUNNER_WORKDIR" "${FILES[@]}" >/dev/null 2>&1
  docker compose -p "$P" "${FILES[@]}" exec -T dind docker system prune -f >/dev/null 2>&1   # containers e redes órfãos; imagens ficam
  sleep 2
done
