#!/usr/bin/env bash
# Compila e roda o despachante de runners (runner/dispatcher). Uso: runner/run.sh [status|down]
# Ctrl-C para de pegar jobs; os que estão em andamento terminam. Configuração: runner/.env.
set -euo pipefail
cd "$(dirname "$0")"
if command -v go >/dev/null; then go=(go)
elif command -v mise >/dev/null; then go=(mise exec -- go)
else echo 'Go não encontrado: rode "mise install" na raiz do repositório' >&2; exit 1; fi
"${go[@]}" build -C dispatcher -o ../.dispatcher .
# Só depois de compilar: o token não precisa passar pelo compilador
# shellcheck source=/dev/null
if [ -f .env ]; then set -a; . ./.env; set +a; fi
exec ./.dispatcher "$@"
