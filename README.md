# Almacén de Farmacia HLO — Inventario

Sistema web de inventario farmacéutico de servicio público, modernizado con:

- **Backend:** Go (`net/http` estándar) en arquitectura limpia (`cmd/server`, `internal/config`, `internal/domain`, `internal/db`, `internal/repository`, `internal/service`, `internal/events`, `internal/http`).
- **Base de datos:** SQLite (`modernc.org/sqlite`, sin CGO) con `WAL`, `foreign_keys=ON`, `busy_timeout=5000`, migraciones embebidas y bloqueo optimista (`version`) en `lotes` y `pedidos`.
- **Proxy interno:** Caddy embebido en el mismo contenedor Docker (compresión `gzip/zstd` para assets/API, streaming sin buffer para SSE `/api/events`, sin puertos extra ni Nginx).
- **Tiempo real:** SSE nativo (`/api/events`) autenticado por cookie para reflejar cambios al instante en todos los dispositivos conectados.
- **Autenticación:** Solicitud de registro (nombre + cédula), aprobación por `jefe_almacen` o `asistente`, inicio de sesión en dos pasos por cédula (creación obligatoria de contraseña en el primer ingreso) y cookies `HttpOnly` de 30 días renovables.
- **Exportación oficial:** Respaldo Excel (`.xlsx`) jerárquico (`1`, `1.1`, `1.2`...) sin lotes en `0` ni `alt_nombre`, exclusivo para `jefe_almacen` y `asistente`.
- **Frontend:** React 19 + Vite + MUI + TanStack Query + Zustand adaptable a teléfono y computadora.

## Desarrollo local

1. **Backend Go:**

   ```powershell
   cd backend
   $env:BOOTSTRAP_ADMIN_CI="12345678"
   $env:BOOTSTRAP_ADMIN_NAME="Jefe de Almacén"
   go run ./cmd/server
   ```

2. **Frontend React (con proxy Vite `/api` → `http://127.0.0.1:8080`):**

   ```powershell
   cd frontend
   npm install
   npm run dev
   ```

## Despliegue en un solo contenedor Docker (Red LAN)

```bash
cp .env.example .env
# Ajustar APP_DOMAIN, APP_PORT (default 80), BOOTSTRAP_ADMIN_CI y BOOTSTRAP_ADMIN_NAME
docker compose up -d --build
```

El contenedor escucha por defecto en el **puerto 80** (`http://<IP-del-servidor>` o `http://farmacia.local`) con Caddy delante del binario Go (`127.0.0.1:3000`).

### 1. Permitir acceso desde otros dispositivos en Windows (Firewall)

Ejecuta **una sola vez** en PowerShell como **Administrador**:

```powershell
New-NetFirewallRule -DisplayName "Farmacia HLO LAN (HTTP 80)" -Direction Inbound -Protocol TCP -LocalPort 80 -Action Allow -Profile Private
```

Luego, cualquier teléfono o computadora conectada al mismo Wi-Fi/red puede entrar con la IP del servidor (por ejemplo `http://192.168.100.175`).

### 2. Activar el dominio local (`http://farmacia.local`)

El servidor ya responde a cualquier dominio (`farmacia.local`, `farmacia.hlo.lan`, IP o `localhost`). Para que los dispositivos resuelvan el nombre automáticamente:

- **Opción recomendada (toda la red, sin tocar cada teléfono):** en el router / servidor DHCP o DNS local (ej. Pi-hole / AdGuard Home / Mikrotik), crea un registro DNS local:
  `farmacia.local` → `<IP fija del servidor>` (recomendado reservar IP estática por DHCP en el router).
- **En cada PC Windows (sin tocar el router):** abre Bloc de notas como Administrador y agrega al final de `C:\Windows\System32\drivers\etc\hosts`:
  ```text
  192.168.100.175 farmacia.local
  ```
- **En un servidor Linux dedicado:** instala `avahi-daemon` en el host para anunciar `farmacia.local` automáticamente vía mDNS en la LAN (iPhone, Android, macOS, Windows y Linux lo resuelven sin configuración).

### 3. Bootstrap del primer `jefe_almacen` en Docker

Si el contenedor ya fue creado antes de configurar `.env`, detén el contenedor y ejecuta:

```bash
docker stop inventario_farmacia_hlo
docker compose run --rm --entrypoint /app/server app -bootstrap-only -bootstrap-admin-ci 12345678 -bootstrap-admin-name "Jefe de Almacen"
docker start inventario_farmacia_hlo
```

### Respaldo en caliente de SQLite

```bash
docker exec inventario_farmacia_hlo sh -c 'cp /data/farmacia.db /tmp/backup.db'
```

*(O en un host con `sqlite3`: `sqlite3 /data/farmacia.db "VACUUM INTO '/backups/farmacia-$(date +%F).db';"`)*.

## Roles y permisos

| Acción | `jefe_almacen` | `asistente` | `personal` |
| --- | :---: | :---: | :---: |
| Consultar inventario, lotes, pedidos, registros | Sí | Sí | Sí |
| Crear medicamentos y lotes | Sí | Sí | Sí |
| Modificar stock de lotes (`movimiento-directo`) y editar notas | Sí | Sí | Sí |
| Modificar cantidad / aceptar pedidos pendientes | Sí | Sí | Sí |
| Crear nuevos pedidos | Sí | Sí | Sí |
| Rechazar pedidos | Sí | Sí | No |
| Exportar inventario a Excel (`.xlsx`) | Sí | Sí | No |
| Aprobar / rechazar solicitudes de registro | Sí | Sí | No |
| Cambiar cargos / desactivar usuarios | Sí | No | No |
