#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/server.env"

if [[ ! -f "${ENV_FILE}" ]]; then
  echo "ERROR: No se encontró ${ENV_FILE}. Copia server.env.example a server.env y edítalo." >&2
  exit 1
fi

# shellcheck source=/dev/null
source "${ENV_FILE}"

APP_DIR="${APP_DIR:-/opt/farmacia-hlo}"
REPO_URL="${REPO_URL:-}"
REPO_BRANCH="${REPO_BRANCH:-main}"
APP_PORT="${APP_PORT:-80}"
APP_DOMAIN="${APP_DOMAIN:-farmacia.local}"
COOKIE_SECURE="${COOKIE_SECURE:-false}"
SESSION_TTL="${SESSION_TTL:-720h}"
BOOTSTRAP_ADMIN_CI="${BOOTSTRAP_ADMIN_CI:-}"
BOOTSTRAP_ADMIN_NAME="${BOOTSTRAP_ADMIN_NAME:-}"

if [[ -z "${REPO_URL}" || "${REPO_URL}" == *"TU_USUARIO"* ]]; then
  echo "ERROR: Configura REPO_URL con la URL real de tu repositorio en ${ENV_FILE}." >&2
  exit 1
fi

# Use sudo automatically if current session cannot talk to Docker socket yet.
DOCKER=(docker)
if ! docker info >/dev/null 2>&1; then
  DOCKER=(sudo docker)
fi

echo "==> [1/4] Descargando / actualizando repositorio en ${APP_DIR}..."
if [[ -d "${APP_DIR}/.git" ]]; then
  git -C "${APP_DIR}" fetch origin "${REPO_BRANCH}"
  git -C "${APP_DIR}" checkout "${REPO_BRANCH}"
  git -C "${APP_DIR}" pull --ff-only origin "${REPO_BRANCH}"
else
  if [[ -d "${APP_DIR}" && -n "$(ls -A "${APP_DIR}" 2>/dev/null || true)" ]]; then
    echo "ERROR: ${APP_DIR} existe y no está vacío ni es un repositorio Git." >&2
    exit 1
  fi
  git clone --branch "${REPO_BRANCH}" "${REPO_URL}" "${APP_DIR}"
fi

echo "==> [2/4] Preparando directorio de datos (SQLite UID 10001) y archivo .env..."
mkdir -p "${APP_DIR}/data"
sudo chown -R 10001:10001 "${APP_DIR}/data"

cat > "${APP_DIR}/.env" <<EOF
APP_PORT=${APP_PORT}
APP_DOMAIN=${APP_DOMAIN}
DB_PATH=/data/farmacia.db
STATIC_DIR=/app/dist
COOKIE_SECURE=${COOKIE_SECURE}
SESSION_TTL=${SESSION_TTL}
BOOTSTRAP_ADMIN_CI=${BOOTSTRAP_ADMIN_CI}
BOOTSTRAP_ADMIN_NAME=${BOOTSTRAP_ADMIN_NAME}
EOF
chmod 600 "${APP_DIR}/.env"

echo "==> [3/4] Construyendo y levantando contenedor Docker..."
"${DOCKER[@]}" compose -f "${APP_DIR}/docker-compose.yml" --env-file "${APP_DIR}/.env" config >/dev/null
"${DOCKER[@]}" compose -f "${APP_DIR}/docker-compose.yml" --env-file "${APP_DIR}/.env" up -d --build

echo "==> [4/4] Verificando salud del servidor (/api/health)..."
HEALTH_URL="http://127.0.0.1:${APP_PORT}/api/health"
OK=0
for _ in $(seq 1 30); do
  if curl -fsS "${HEALTH_URL}" >/dev/null 2>&1; then
    OK=1
    break
  fi
  sleep 2
done

if [[ "${OK}" -ne 1 ]]; then
  echo "ERROR: El servidor no respondió en ${HEALTH_URL}. Revisa los logs:" >&2
  "${DOCKER[@]}" compose -f "${APP_DIR}/docker-compose.yml" logs --tail 40 >&2 || true
  exit 1
fi

SERVER_IP="$(hostname -I | awk '{print $1}')"
if [[ "${APP_PORT}" == "80" ]]; then
  IP_URL="http://${SERVER_IP}"
  DOM_URL="http://${APP_DOMAIN}"
else
  IP_URL="http://${SERVER_IP}:${APP_PORT}"
  DOM_URL="http://${APP_DOMAIN}:${APP_PORT}"
fi

echo ""
echo "========================================================="
echo " ¡Almacén de Farmacia HLO desplegado y saludable!"
echo " - Acceso por IP:      ${IP_URL}"
echo " - Acceso por dominio: ${DOM_URL}"
echo " - Admin inicial CI:   ${BOOTSTRAP_ADMIN_CI:-'(no definido)'}"
echo "   (En el primer ingreso se pedirá crear la contraseña.)"
echo "========================================================="
