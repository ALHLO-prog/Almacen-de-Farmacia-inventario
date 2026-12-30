#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/server.env"

if [[ ! -f "${ENV_FILE}" ]]; then
  echo "ERROR: No se encontró ${ENV_FILE}. Copia server.env.example a server.env y edítalo." >&2
  exit 1
fi

if [[ "${EUID}" -ne 0 ]]; then
  echo "ERROR: Ejecuta este script con sudo: sudo bash $0" >&2
  exit 1
fi

# shellcheck source=/dev/null
source "${ENV_FILE}"

APP_PORT="${APP_PORT:-80}"
APP_DOMAIN="${APP_DOMAIN:-farmacia.local}"
ENABLE_MDNS="${ENABLE_MDNS:-true}"
TIMEZONE="${TIMEZONE:-America/Caracas}"
SSH_PORT="${SSH_PORT:-22}"
APP_DIR="${APP_DIR:-/opt/farmacia-hlo}"
TARGET_USER="${SUDO_USER:-$(logname 2>/dev/null || echo root)}"

echo "==> [1/7] Actualizando paquetes base..."
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get upgrade -y
apt-get install -y --no-install-recommends \
  ca-certificates \
  curl \
  git \
  gnupg \
  lsb-release \
  ufw \
  sqlite3 \
  unattended-upgrades \
  fail2ban \
  cron

echo "==> [2/7] Configurando zona horaria (${TIMEZONE})..."
if timedatectl list-timezones | grep -qx "${TIMEZONE}"; then
  timedatectl set-timezone "${TIMEZONE}"
else
  echo "AVISO: Zona horaria '${TIMEZONE}' no reconocida; se mantiene la actual."
fi

echo "==> [3/7] Revisando memoria RAM y Swap (útil en servidores con pocos recursos)..."
TOTAL_RAM_MB="$(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo)"
HAS_SWAP="$(swapon --show --noheadings | wc -l)"
if [[ "${TOTAL_RAM_MB}" -lt 2048 && "${HAS_SWAP}" -eq 0 && ! -f /swapfile ]]; then
  echo "RAM detectada: ${TOTAL_RAM_MB} MB. Creando swap de 1 GB en /swapfile..."
  fallocate -l 1G /swapfile || dd if=/dev/zero of=/swapfile bs=1M count=1024
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  if ! grep -q '^/swapfile ' /etc/fstab; then
    echo '/swapfile none swap sw 0 0' >> /etc/fstab
  fi
else
  echo "RAM: ${TOTAL_RAM_MB} MB, swap activa: ${HAS_SWAP} (no se requiere crear swapfile)."
fi

echo "==> [4/7] Instalando Docker Engine y Docker Compose plugin..."
if ! command -v docker >/dev/null 2>&1; then
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc

  . /etc/os-release
  ARCH="$(dpkg --print-architecture)"
  echo "deb [arch=${ARCH} signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${VERSION_CODENAME} stable" \
    > /etc/apt/sources.list.d/docker.list

  apt-get update -y
  apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi

systemctl enable --now docker

if [[ "${TARGET_USER}" != "root" ]] && id "${TARGET_USER}" >/dev/null 2>&1; then
  usermod -aG docker "${TARGET_USER}"
  echo "Usuario '${TARGET_USER}' agregado al grupo docker."
fi

echo "==> [5/7] Configurando mDNS (Avahi) para dominio local '${APP_DOMAIN}'..."
if [[ "${ENABLE_MDNS}" == "true" ]]; then
  apt-get install -y --no-install-recommends avahi-daemon libnss-mdns
  if [[ "${APP_DOMAIN}" == *.local ]]; then
    MDNS_HOST="${APP_DOMAIN%.local}"
    # Validate simple RFC hostname before updating hostnamectl
    if [[ "${MDNS_HOST}" =~ ^[a-zA-Z0-9-]+$ ]]; then
      hostnamectl set-hostname "${MDNS_HOST}"
      if grep -q '^127\.0\.1\.1' /etc/hosts; then
        sed -i "s/^127\.0\.1\.1.*/127.0.1.1 ${MDNS_HOST}/" /etc/hosts
      else
        echo "127.0.1.1 ${MDNS_HOST}" >> /etc/hosts
      fi
    else
      echo "AVISO: '${MDNS_HOST}' tiene subdominios o caracteres no soportados para hostname mDNS."
    fi
  else
    echo "AVISO: APP_DOMAIN ('${APP_DOMAIN}') no termina en .local; mDNS usa el hostname actual."
  fi
  systemctl enable --now avahi-daemon
fi

echo "==> [6/7] Configurando firewall UFW..."
APP_HTTPS_PORT="${APP_HTTPS_PORT:-443}"
ufw default deny incoming
ufw default allow outgoing
ufw allow "${SSH_PORT}/tcp" comment "SSH"
ufw allow "${APP_PORT}/tcp" comment "Farmacia HLO HTTP"
ufw allow "${APP_HTTPS_PORT}/tcp" comment "Farmacia HLO HTTPS"
if [[ "${ENABLE_MDNS}" == "true" ]]; then
  ufw allow 5353/udp comment "mDNS Avahi LAN"
fi
ufw --force enable

echo "==> [7/7] Activando fail2ban, cron y directorio base (${APP_DIR})..."
systemctl enable --now fail2ban
systemctl enable --now cron
mkdir -p "${APP_DIR}"
if [[ "${TARGET_USER}" != "root" ]] && id "${TARGET_USER}" >/dev/null 2>&1; then
  chown "${TARGET_USER}:${TARGET_USER}" "${APP_DIR}"
fi

echo ""
echo "========================================================="
echo " Ubuntu Server preparado correctamente."
echo " - Cierra y vuelve a abrir tu sesión SSH para usar docker sin sudo."
echo " - Siguiente paso: bash 02-deploy-app.sh"
echo "========================================================="
