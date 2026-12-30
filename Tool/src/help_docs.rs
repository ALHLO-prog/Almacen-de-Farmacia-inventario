use eframe::egui::{self, Color32, CornerRadius, RichText, Stroke};

use crate::theme::{BG_SUBTLE, BORDER, PRIMARY, PRIMARY_LIGHT, TEXT_SECONDARY};

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum HelpTopic {
    ServerStatus,
    StartStop,
    Terminal,
    ServerIp,
    Domain,
    Port,
    ProjectDir,
    SessionDays,
    CookieSecure,
    ServerMode,
    LanFirewall,
    LocalDomainSetup,
    SshHost,
    SshPort,
    SshUser,
    SshAuth,
    SshKeyPath,
    RemoteAppDir,
    RemoteBackupDir,
    ServerMetrics,
    RemoteMaintenance,
}

pub struct HelpEntry {
    pub title: &'static str,
    pub summary: &'static str,
    pub example: &'static str,
    pub when_to_change: &'static str,
}

pub fn entry(topic: HelpTopic) -> HelpEntry {
    match topic {
        HelpTopic::ServerStatus => HelpEntry {
            title: "Estado del servidor",
            summary: "Indica si el sistema de farmacia está listo para que los teléfonos y computadoras entren.",
            example: "En línea = todos pueden entrar. Apagado = nadie puede entrar.",
            when_to_change: "En modo local, si ves 'Docker cerrado', abre Docker Desktop. En modo SSH, revisa que el enlace SSH esté conectado.",
        },
        HelpTopic::StartStop => HelpEntry {
            title: "Encender y Apagar",
            summary: "Encender inicia la página web y la base de datos. Apagar detiene el servicio de forma segura sin borrar datos.",
            example: "Si necesitas hacer mantenimiento, pulsa Apagar primero.",
            when_to_change: "Usa 'Apagar' solo cuando el personal no esté registrando movimientos.",
        },
        HelpTopic::Terminal => HelpEntry {
            title: "Terminal de registros",
            summary: "Muestra en vivo los mensajes internos del servidor y el progreso de actualizaciones o respaldos.",
            example: "Puedes pulsar 'Copiar' y enviar ese texto a soporte técnico.",
            when_to_change: "No hace falta dejarla abierta durante el uso diario.",
        },
        HelpTopic::ServerIp => HelpEntry {
            title: "IP del servidor",
            summary: "Es la dirección numérica de esta computadora dentro del Wi-Fi o red del almacén.",
            example: "Por ejemplo: 192.168.100.175",
            when_to_change: "Pulsa 'Refrescar' si cambiaste de red Wi-Fi o de router para detectar la IP automáticamente.",
        },
        HelpTopic::Domain => HelpEntry {
            title: "Dominio local",
            summary: "Es el nombre fácil de recordar para entrar al sistema en lugar de escribir la IP.",
            example: "Por ejemplo: farmacia.local",
            when_to_change: "Solo cámbialo si tu router o servidor Ubuntu usa otro nombre.",
        },
        HelpTopic::Port => HelpEntry {
            title: "Puerto web",
            summary: "Es el número de puerta por donde se conecta la página web.",
            example: "80 = no hace falta escribir número (http://farmacia.local). 8080 = se escribe :8080 al final.",
            when_to_change: "Déjalo en 80 salvo que el servidor publique la aplicación en otro puerto.",
        },
        HelpTopic::ProjectDir => HelpEntry {
            title: "Carpeta del proyecto",
            summary: "Es la ubicación en el disco donde están los archivos del sistema y la base de datos en esta PC.",
            example: "C:\\Proyectos\\JS\\Almacen-de-Farmacia-inventario",
            when_to_change: "Solo si moviste la carpeta del proyecto a otro lugar.",
        },
        HelpTopic::SessionDays => HelpEntry {
            title: "Duración de sesión (días)",
            summary: "Cuántos días permanece iniciada la sesión en cada dispositivo antes de volver a pedir la contraseña.",
            example: "30 días = el personal no tiene que iniciar sesión cada mañana.",
            when_to_change: "Bájalo (ej. 7 días) si comparten computadoras con personas externas.",
        },
        HelpTopic::CookieSecure => HelpEntry {
            title: "Cookies seguras (HTTPS)",
            summary: "Protege el inicio de sesión para que solo funcione bajo conexiones cifradas con candado (HTTPS).",
            example: "En la red local normal (http://) debe permanecer DESACTIVADO.",
            when_to_change: "Actívalo únicamente si un técnico instala un certificado HTTPS en el servidor.",
        },
        HelpTopic::ServerMode => HelpEntry {
            title: "Modo de servidor",
            summary: "Elige si este panel controla el servidor en esta misma PC (Local) o en un Ubuntu Server remoto por SSH.",
            example: "Usa 'Ubuntu Server (SSH)' cuando el sistema ya viva en el servidor dedicado del almacén.",
            when_to_change: "Cambia este ajuste solo cuando migres el servidor o configures una nueva PC de control.",
        },
        HelpTopic::LanFirewall => HelpEntry {
            title: "Abrir puerto LAN (Firewall)",
            summary: "Permite que los teléfonos y computadoras conectados al mismo Wi-Fi puedan entrar a esta PC. Windows pedirá permiso de administrador (UAC).",
            example: "Se crea la regla 'Farmacia HLO LAN (TCP 80)' solo para redes privadas y de oficina.",
            when_to_change: "Púlsalo una vez en cada servidor nuevo o si cambias el puerto web en Configuraciones.",
        },
        HelpTopic::LocalDomainSetup => HelpEntry {
            title: "Activar dominio local",
            summary: "Registra el nombre fácil (ej. farmacia.local) en el archivo hosts de esta computadora apuntando a la IP configurada. Windows pedirá permiso de administrador (UAC).",
            example: "Después podrás abrir http://farmacia.local directamente en este equipo.",
            when_to_change: "En Ubuntu Server con Avahi (mDNS), farmacia.local funciona automáticamente en la LAN.",
        },
        HelpTopic::SshHost => HelpEntry {
            title: "IP o dirección de Ubuntu Server",
            summary: "Es la dirección de red del servidor Ubuntu al que este panel se conectará por SSH.",
            example: "Por ejemplo: 192.168.100.50 o farmacia.local",
            when_to_change: "Actualízalo si el servidor Ubuntu cambió de IP en la red del hospital o almacén.",
        },
        HelpTopic::SshPort => HelpEntry {
            title: "Puerto SSH",
            summary: "Puerto donde escucha el servicio SSH en Ubuntu Server.",
            example: "22 (estándar en Ubuntu).",
            when_to_change: "Solo cámbialo si modificaste SSH_PORT al instalar el servidor.",
        },
        HelpTopic::SshUser => HelpEntry {
            title: "Usuario SSH",
            summary: "Nombre de la cuenta de Linux con permisos para administrar Docker en Ubuntu Server.",
            example: "Por ejemplo: ubuntu, farmacia o tu usuario administrador.",
            when_to_change: "Usa el mismo usuario con el que ejecutas los scripts de 'server config'.",
        },
        HelpTopic::SshAuth => HelpEntry {
            title: "Método de acceso SSH",
            summary: "Define si te autenticas con una llave privada (recomendado) o escribiendo la contraseña del usuario.",
            example: "Clave SSH permite conectar en 1 clic sin teclear contraseña cada vez.",
            when_to_change: "Por seguridad, las contraseñas nunca se guardan en el disco: solo duran mientras la app está abierta.",
        },
        HelpTopic::SshKeyPath => HelpEntry {
            title: "Archivo de llave privada SSH",
            summary: "Ruta en esta PC hacia tu llave privada (no la .pub) autorizada en el servidor Ubuntu.",
            example: "C:\\Users\\TuUsuario\\.ssh\\id_ed25519",
            when_to_change: "Pulsa 'Elegir...' para seleccionar tu archivo de llave. Si la llave tiene frase de paso, escríbela solo para esta sesión.",
        },
        HelpTopic::RemoteAppDir => HelpEntry {
            title: "Carpeta del sistema en Ubuntu",
            summary: "Ruta en el servidor Ubuntu donde está clonado el repositorio con docker-compose.yml.",
            example: "/opt/farmacia-hlo (valor predeterminado de 02-deploy-app.sh).",
            when_to_change: "Solo si instalaste el sistema en otra ruta distinta de /opt/farmacia-hlo.",
        },
        HelpTopic::RemoteBackupDir => HelpEntry {
            title: "Carpeta de respaldos en Ubuntu",
            summary: "Carpeta del servidor Ubuntu donde farmacia-backup.sh guarda los archivos farmacia_*.db.",
            example: "/var/backups/farmacia-hlo",
            when_to_change: "Solo si cambiaste BACKUP_DIR en server.env al configurar los respaldos.",
        },
        HelpTopic::ServerMetrics => HelpEntry {
            title: "Recursos del servidor en vivo",
            summary: "Muestra el uso actual y el límite máximo de CPU, memoria RAM y disco del servidor Ubuntu cada ~1.5 segundos, usando un solo canal ligero que casi no consume recursos.",
            example: "Verde = normal (<70%). Ámbar = carga alta (70–85%). Rojo = revisar espacio o memoria (>85%).",
            when_to_change: "No requiere configuración. Si el disco supera el 85%, revisa respaldos antiguos o limpia imágenes Docker.",
        },
        HelpTopic::RemoteMaintenance => HelpEntry {
            title: "Mantenimiento remoto del servidor",
            summary: "Acciones frecuentes sobre Ubuntu Server sin tener que recordar comandos de terminal.",
            example: "'Actualizar app' respalda la base de datos, descarga cambios de GitHub y reconstruye Docker. 'Descargar respaldo .db' guarda una copia de seguridad en esta PC.",
            when_to_change: "Usa 'Reiniciar Ubuntu' solo cuando el sistema operativo lo necesite; dejará sin acceso a los dispositivos durante ~1 minuto.",
        },
    }
}

/// Renders a small circular `?` button with a hover tooltip and click-to-open dialog.
pub fn help_button(ui: &mut egui::Ui, topic: HelpTopic, open_topic: &mut Option<HelpTopic>) {
    let info = entry(topic);
    let btn = egui::Button::new(RichText::new("?").size(11.5).strong().color(PRIMARY))
        .fill(PRIMARY_LIGHT)
        .stroke(Stroke::new(1.0_f32, Color32::from_rgb(187, 222, 251)))
        .corner_radius(CornerRadius::same(20))
        .min_size(egui::vec2(20.0, 20.0));

    let resp = ui
        .add(btn)
        .on_hover_text(format!("{}\n{}", info.title, info.summary));
    if resp.clicked() {
        *open_topic = Some(topic);
    }
}

/// Renders the friendly help modal when a `?` button was clicked.
pub fn render_help_modal(ctx: &egui::Context, open_topic: &mut Option<HelpTopic>) {
    let Some(topic) = *open_topic else {
        return;
    };
    let info = entry(topic);
    let mut keep_open = true;

    egui::Window::new(format!("Ayuda: {}", info.title))
        .collapsible(false)
        .resizable(false)
        .anchor(egui::Align2::CENTER_CENTER, egui::vec2(0.0, 0.0))
        .fixed_size(egui::vec2(420.0, 0.0))
        .open(&mut keep_open)
        .show(ctx, |ui| {
            ui.label(info.summary);
            ui.add_space(6.0);

            egui::Frame::new()
                .fill(BG_SUBTLE)
                .stroke(Stroke::new(1.0_f32, BORDER))
                .corner_radius(CornerRadius::same(8))
                .inner_margin(egui::Margin::same(10))
                .show(ui, |ui| {
                    ui.label(RichText::new("Ejemplo").strong().size(12.5).color(PRIMARY));
                    ui.label(RichText::new(info.example).size(13.0));
                });

            ui.add_space(6.0);
            ui.label(
                RichText::new(format!("¿Cuándo cambiarlo? {}", info.when_to_change))
                    .size(12.5)
                    .color(TEXT_SECONDARY),
            );
            ui.add_space(10.0);
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                if ui.button("Entendido").clicked() {
                    *open_topic = None;
                }
            });
        });

    if !keep_open {
        *open_topic = None;
    }
}
