# Configuración desde cero — Ubuntu Server (por SSH)

Guía paso a paso para preparar un servidor **Ubuntu Server 22.04 / 24.04 LTS** con pocos recursos usando SSH, dejando instalado **Docker**, **mDNS (`farmacia.local`)**, **firewall UFW**, **fail2ban**, **respaldos diarios de SQLite** y la aplicación **Almacén de Farmacia HLO** lista para toda la red LAN.

## Contenido de esta carpeta

| Archivo | Propósito |
| --- | --- |
| `server.env.example` | Plantilla de configuración (copiar a `server.env` antes de correr). |
| `01-bootstrap-ubuntu.sh` | Instala Docker, UFW, Avahi (`.local`), fail2ban, cron, zona horaria y swap (si hay < 2 GB RAM). |
| `02-deploy-app.sh` | Clona el repo, crea `data/` con permisos UID `10001`, genera `.env` y levanta el contenedor. |
| `03-setup-backups.sh` | Programa respaldo diario de SQLite (`VACUUM INTO`) a las 03:00 AM con rotación automática. |
| `04-update-app.sh` | Actualiza el sistema (`backup → git pull → rebuild → healthcheck`). |
| `deploy-from-windows.ps1` | Opcional: sube todo desde Windows por `scp` y ejecuta los pasos `01 → 02 → 03`. |

---

## Paso 0: Durante la instalación de Ubuntu Server

1. Usa **Ubuntu Server 24.04 LTS** (o 22.04 LTS).
2. En **Network connections**, si puedes, asigna una **IP estática** en la LAN (o resérvala luego por MAC en el router).
3. Marca la casilla **`Install OpenSSH server`**.
4. **No** necesitas instalar Docker desde snap en el asistente (lo instalará `01-bootstrap-ubuntu.sh` desde el repositorio oficial de Docker).
5. Una vez iniciado el servidor, anota su IP ejecutando en la consola:
   ```bash
   hostname -I
   ```

---

## Paso 1: Preparar `server.env` en tu PC

En Windows PowerShell, dentro de `server config\`:

```powershell
Copy-Item "server.env.example" "server.env"
notepad "server.env"
```

Ajusta al menos:
- `REPO_URL`: la URL real de tu repositorio en GitHub.
- `APP_DOMAIN`: por defecto `farmacia.local`.
- `BOOTSTRAP_ADMIN_CI` y `BOOTSTRAP_ADMIN_NAME`: datos del primer `jefe_almacen`.

*(El archivo `server.env` está ignorado en `.gitignore` para no subir tus datos a GitHub.)*

---

## Paso 2A: Instalación automática desde Windows (recomendado)

Desde PowerShell en `server config\`:

```powershell
.\deploy-from-windows.ps1 -ServerHost IP_DEL_SERVIDOR -User TU_USUARIO_UBUNTU
```

Te pedirá la contraseña SSH (y `sudo` en el servidor) y ejecutará automáticamente:
1. `01-bootstrap-ubuntu.sh`
2. `02-deploy-app.sh`
3. `03-setup-backups.sh`

---

## Paso 2B: Instalación manual por SSH

Si prefieres ejecutarlo paso a paso:

```bash
# 1. Desde tu PC: subir la carpeta al servidor
scp -r "server config" TU_USUARIO@IP_DEL_SERVIDOR:~/farmacia-setup

# 2. Conectarse por SSH
ssh TU_USUARIO@IP_DEL_SERVIDOR

# 3. Dentro del servidor Ubuntu:
cd ~/farmacia-setup
chmod +x *.sh
sudo bash 01-bootstrap-ubuntu.sh

# Cierra sesión SSH y vuelve a entrar para que aplique el grupo docker:
exit
ssh TU_USUARIO@IP_DEL_SERVIDOR
cd ~/farmacia-setup

# 4. Desplegar la aplicación y verificar /api/health
bash 02-deploy-app.sh

# 5. Activar respaldos diarios automáticos
sudo bash 03-setup-backups.sh
```

> **Si tu repositorio de GitHub es privado:** antes de `02-deploy-app.sh`, genera una clave SSH en el servidor (`ssh-keygen -t ed25519`), agrégala como **Deploy Key (solo lectura)** en GitHub y usa `REPO_URL=git@github.com:USUARIO/REPO.git`.

---

## Paso 3: Primer acceso

1. Desde cualquier teléfono o computadora en la misma red Wi-Fi / LAN abre:
   - `http://farmacia.local` *(gracias a `avahi-daemon`)*, o
   - `http://IP_DEL_SERVIDOR`
2. Ingresa la cédula definida en `BOOTSTRAP_ADMIN_CI`.
3. Crea la contraseña en el primer inicio de sesión.

*(Si algún teléfono Android antiguo no resuelve `.local`, usa la IP directamente o agrega `farmacia.local → IP_DEL_SERVIDOR` en el DNS local del router.)*

---

## Operación diaria y mantenimiento

### Ver estado y logs en vivo
```bash
cd /opt/farmacia-hlo
docker compose ps
docker compose logs -f --tail 100
```

### Encender / apagar / reiniciar
```bash
cd /opt/farmacia-hlo
docker compose up -d
docker compose stop
docker compose restart
```

### Actualizar a una nueva versión desde GitHub
```bash
bash ~/farmacia-setup/04-update-app.sh
```

### Restaurar un respaldo de SQLite
```bash
cd /opt/farmacia-hlo
docker compose stop
sudo cp /var/backups/farmacia-hlo/farmacia_YYYYMMDD_HHMMSS.db /opt/farmacia-hlo/data/farmacia.db
sudo rm -f /opt/farmacia-hlo/data/farmacia.db-wal /opt/farmacia-hlo/data/farmacia.db-shm
sudo chown 10001:10001 /opt/farmacia-hlo/data/farmacia.db
docker compose up -d
```

### Agregar un `jefe_almacen` adicional o bootstrap manual
```bash
cd /opt/farmacia-hlo
docker compose stop
docker compose run --rm --entrypoint /app/server app -bootstrap-only -bootstrap-admin-ci 12345678 -bootstrap-admin-name "Nombre Apellido"
docker compose up -d
```
