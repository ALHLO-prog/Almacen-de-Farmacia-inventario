# Farmacia HLO — Control del Servidor (Rust)

Aplicación de escritorio minimalista para que el personal pueda encender, apagar, revisar registros en vivo y configurar el servidor del inventario sin usar la terminal.

## Uso rápido

1. Abre **`FarmaciaControl.exe`** (no abre ventanas negras de consola).
2. Revisa el estado superior (**En línea**, **Apagado** o **Docker cerrado**).
3. Usa los botones principales:
   - **Encender / Apagar** (con confirmación antes de apagar).
   - **Abrir** / **Copiar** para compartir la dirección en la red Wi-Fi.
   - **Abrir puerto LAN** para crear automáticamente la regla en el Firewall de Windows (pide permiso UAC).
   - **Activar dominio** para registrar el dominio local (ej. `farmacia.local`) en el archivo `hosts` de esta PC apuntando a la IP configurada (pide permiso UAC). Para teléfonos y otras PCs en la red, usa la IP o registra el dominio en el DNS local del router.
   - **Mostrar terminal** para ver los registros en vivo (con **Copiar** y **Limpiar**).
   - **Configuraciones** para cambiar IP (con botón **Refrescar**), dominio local, puerto, duración de sesión, HTTPS y carpeta del proyecto. Cada ajuste incluye un botón **`?`** con explicación sencilla.

## Compilar desde código fuente

```powershell
cargo test --manifest-path Tool\Cargo.toml
cargo build --release --manifest-path Tool\Cargo.toml
Copy-Item Tool\target\release\farmacia-control.exe Tool\FarmaciaControl.exe -Force
```

## Próxima etapa

El backend está abstraído detrás del trait `ServerBackend` en `src/backend.rs` para añadir conexión SSH a un **Ubuntu Server** remoto sin rediseñar la interfaz.
