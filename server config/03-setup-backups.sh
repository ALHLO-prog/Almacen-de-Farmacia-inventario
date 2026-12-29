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

APP_DIR="${APP_DIR:-/opt/farmacia-hlo}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/farmacia-hlo}"
BACKUP_KEEP_DAYS="${BACKUP_KEEP_DAYS:-14}"

mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}"

cat > /usr/local/bin/farmacia-backup.sh <<EOF
#!/usr/bin/env bash
set -euo pipefail

DB_SRC="${APP_DIR}/data/farmacia.db"
DEST_DIR="${BACKUP_DIR}"
KEEP_DAYS="${BACKUP_KEEP_DAYS}"
STAMP="\$(date +%Y%m%d_%H%M%S)"
DEST_FILE="\${DEST_DIR}/farmacia_\${STAMP}.db"

if [[ ! -f "\${DB_SRC}" ]]; then
  echo "AVISO: No se encontró \${DB_SRC}; se omite respaldo."
  exit 0
fi

mkdir -p "\${DEST_DIR}"

# Online SQLite backup using VACUUM INTO (safe with WAL mode while app is running).
sqlite3 "\${DB_SRC}" ".timeout 5000" "VACUUM INTO '\${DEST_FILE}';"
chmod 600 "\${DEST_FILE}"

# Remove backups older than KEEP_DAYS
find "\${DEST_DIR}" -type f -name "farmacia_*.db" -mtime "+\${KEEP_DAYS}" -delete
echo "Respaldo creado: \${DEST_FILE}"
EOF
chmod 750 /usr/local/bin/farmacia-backup.sh

# Daily backup at 03:00 AM server local time
cat > /etc/cron.d/farmacia-backup <<EOF
SHELL=/bin/bash
PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin
0 3 * * * root /usr/local/bin/farmacia-backup.sh >> /var/log/farmacia-backup.log 2>&1
EOF
chmod 644 /etc/cron.d/farmacia-backup

# Run one immediate backup to confirm it works
/usr/local/bin/farmacia-backup.sh

echo ""
echo "========================================================="
echo " Respaldos automáticos configurados."
echo " - Horario:   Todos los días a las 03:00"
echo " - Carpeta:   ${BACKUP_DIR}"
echo " - Retención: ${BACKUP_KEEP_DAYS} días"
echo " - Log:       /var/log/farmacia-backup.log"
echo "========================================================="
