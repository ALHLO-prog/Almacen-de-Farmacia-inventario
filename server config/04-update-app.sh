#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/server.env"

if [[ -f "${ENV_FILE}" ]]; then
  # shellcheck source=/dev/null
  source "${ENV_FILE}"
fi

APP_DIR="${APP_DIR:-/opt/farmacia-hlo}"
REPO_BRANCH="${REPO_BRANCH:-main}"
APP_PORT="${APP_PORT:-80}"

DOCKER=(docker)
if ! docker info >/dev/null 2>&1; then
  DOCKER=(sudo docker)
fi

if [[ ! -d "${APP_DIR}/.git" ]]; then
  echo "ERROR: No se encontró el repositorio en ${APP_DIR}. Ejecuta primero 02-deploy-app.sh." >&2
  exit 1
fi

echo "==> [1/4] Creando respaldo de seguridad previo a la actualización..."
if [[ -x /usr/local/bin/farmacia-backup.sh ]]; then
  sudo /usr/local/bin/farmacia-backup.sh
else
  echo "AVISO: /usr/local/bin/farmacia-backup.sh no está instalado; continuando sin respaldo automático."
fi

echo "==> [2/4] Actualizando código desde Git (${REPO_BRANCH})..."
git -C "${APP_DIR}" fetch origin "${REPO_BRANCH}"
git -C "${APP_DIR}" pull --ff-only origin "${REPO_BRANCH}"

echo "==> [3/4] Reconstruyendo y reiniciando contenedor..."
"${DOCKER[@]}" compose -f "${APP_DIR}/docker-compose.yml" --env-file "${APP_DIR}/.env" up -d --build
"${DOCKER[@]}" image prune -f >/dev/null || true

echo "==> [4/4] Comprobando /api/health..."
HEALTH_URL="http://127.0.0.1:${APP_PORT}/api/health"
for _ in $(seq 1 30); do
  if curl -fsS "${HEALTH_URL}" >/dev/null 2>&1; then
    echo "Actualización completada. Servidor saludable en ${HEALTH_URL}."
    exit 0
  fi
  sleep 2
done

echo "ERROR: El servidor no respondió saludable tras actualizar." >&2
"${DOCKER[@]}" compose -f "${APP_DIR}/docker-compose.yml" logs --tail 40 >&2 || true
exit 1
