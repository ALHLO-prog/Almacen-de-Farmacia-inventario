use std::io::{BufRead, BufReader};
use std::path::Path;
use std::process::{Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::Sender;
use std::sync::Arc;
use std::thread;
use std::time::Duration;

use crate::config::SshConfig;
use crate::network;
use crate::ssh_client::{shell_quote, validate_sqlite_bytes, SshManager, SudoExecError};

#[cfg(windows)]
use std::os::windows::process::CommandExt;

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ServerStatus {
    Online,
    Starting,
    Offline,
    DockerUnavailable,
    SshDisconnected,
    SshAuthRequired,
    Connecting,
    Checking,
}

impl ServerStatus {
    pub fn label(&self) -> &'static str {
        match self {
            Self::Online => "En línea",
            Self::Starting => "Iniciando...",
            Self::Offline => "Apagado",
            Self::DockerUnavailable => "Docker cerrado",
            Self::SshDisconnected => "SSH desconectado",
            Self::SshAuthRequired => "Falta clave SSH",
            Self::Connecting => "Conectando SSH...",
            Self::Checking => "Comprobando...",
        }
    }
}

/// Abstraction layer for local Docker Desktop and remote Ubuntu Server (SSH).
pub trait ServerBackend: Send + Sync {
    fn status(&self, project_dir: &str, port: u16) -> ServerStatus;
    fn start(&self, project_dir: &str) -> Result<(), String>;
    fn stop(&self, project_dir: &str) -> Result<(), String>;
    fn restart(&self, project_dir: &str) -> Result<(), String>;
    fn stream_logs(
        &self,
        project_dir: &str,
        stop_flag: Arc<AtomicBool>,
        tx: Sender<String>,
    ) -> Result<(), String>;
}

pub struct LocalDockerBackend;

impl LocalDockerBackend {
    fn docker_cmd() -> Command {
        let mut cmd = Command::new("docker");
        #[cfg(windows)]
        cmd.creation_flags(CREATE_NO_WINDOW);
        cmd
    }

    fn is_docker_running() -> bool {
        Self::docker_cmd()
            .args(["info", "--format", "{{.ServerVersion}}"])
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .status()
            .map(|s| s.success())
            .unwrap_or(false)
    }

    fn is_container_running(project_dir: &str) -> bool {
        let output = Self::docker_cmd()
            .current_dir(project_dir)
            .args(["compose", "ps", "--status", "running", "--services"])
            .output();

        match output {
            Ok(out) if out.status.success() => {
                !String::from_utf8_lossy(&out.stdout).trim().is_empty()
            }
            _ => false,
        }
    }

    fn run_compose(project_dir: &str, args: &[&str]) -> Result<(), String> {
        if !Path::new(project_dir).join("docker-compose.yml").exists() {
            return Err("No se encontró docker-compose.yml en la carpeta del proyecto.".to_string());
        }
        if !Self::is_docker_running() {
            return Err(
                "Docker Desktop no está iniciado. Ábrelo desde el menú Inicio y espera a que esté listo."
                    .to_string(),
            );
        }

        let output = Self::docker_cmd()
            .current_dir(project_dir)
            .args(args)
            .output()
            .map_err(|e| format!("No se pudo ejecutar docker: {e}"))?;

        if output.status.success() {
            Ok(())
        } else {
            let stderr = String::from_utf8_lossy(&output.stderr).trim().to_string();
            let stdout = String::from_utf8_lossy(&output.stdout).trim().to_string();
            let detail = if !stderr.is_empty() { stderr } else { stdout };
            Err(format!("Error de Docker: {detail}"))
        }
    }
}

impl ServerBackend for LocalDockerBackend {
    fn status(&self, project_dir: &str, port: u16) -> ServerStatus {
        if network::check_health(port) {
            return ServerStatus::Online;
        }
        if !Self::is_docker_running() {
            return ServerStatus::DockerUnavailable;
        }
        if Self::is_container_running(project_dir) {
            return ServerStatus::Starting;
        }
        ServerStatus::Offline
    }

    fn start(&self, project_dir: &str) -> Result<(), String> {
        Self::run_compose(project_dir, &["compose", "up", "-d"])
    }

    fn stop(&self, project_dir: &str) -> Result<(), String> {
        Self::run_compose(project_dir, &["compose", "stop"])
    }

    fn restart(&self, project_dir: &str) -> Result<(), String> {
        Self::run_compose(project_dir, &["compose", "up", "-d", "--force-recreate"])
    }

    fn stream_logs(
        &self,
        project_dir: &str,
        stop_flag: Arc<AtomicBool>,
        tx: Sender<String>,
    ) -> Result<(), String> {
        if !Self::is_docker_running() {
            return Err("Docker Desktop no está iniciado.".to_string());
        }

        let mut child = Self::docker_cmd()
            .current_dir(project_dir)
            .args(["compose", "logs", "-f", "--tail", "100", "--no-color"])
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn()
            .map_err(|e| format!("No se pudo abrir los registros: {e}"))?;

        let stdout = child.stdout.take();
        let stderr = child.stderr.take();

        if let Some(out) = stdout {
            let tx_out = tx.clone();
            let flag_out = stop_flag.clone();
            thread::spawn(move || {
                let reader = BufReader::new(out);
                for line in reader.lines().map_while(Result::ok) {
                    if flag_out.load(Ordering::Relaxed) || tx_out.send(line).is_err() {
                        break;
                    }
                }
            });
        }

        if let Some(err) = stderr {
            let tx_err = tx.clone();
            let flag_err = stop_flag.clone();
            thread::spawn(move || {
                let reader = BufReader::new(err);
                for line in reader.lines().map_while(Result::ok) {
                    if flag_err.load(Ordering::Relaxed) || tx_err.send(line).is_err() {
                        break;
                    }
                }
            });
        }

        while !stop_flag.load(Ordering::Relaxed) {
            match child.try_wait() {
                Ok(Some(_)) => break,
                Ok(None) => thread::sleep(Duration::from_millis(150)),
                Err(_) => break,
            }
        }

        let _ = child.kill();
        let _ = child.wait();
        Ok(())
    }
}

/// Remote Ubuntu Server backend powered by a single persistent multiplexed SSH session.
pub struct RemoteUbuntuBackend {
    ssh: Arc<SshManager>,
    host: String,
}

impl RemoteUbuntuBackend {
    pub fn new(ssh: Arc<SshManager>, host: String) -> Self {
        Self { ssh, host }
    }

    fn compose_prefix(remote_dir: &str) -> String {
        let dir = shell_quote(remote_dir);
        format!(
            "D=docker; docker info >/dev/null 2>&1 || D='sudo -n docker'; $D compose -f {dir}/docker-compose.yml --env-file {dir}/.env"
        )
    }

    fn run_remote_compose(&self, remote_dir: &str, subcmd: &str) -> Result<(), String> {
        let cmd = format!("{} {subcmd}", Self::compose_prefix(remote_dir));
        let out = self.ssh.exec_command(&cmd, Duration::from_secs(60))?;
        if out.exit_code == 0 {
            Ok(())
        } else {
            let detail = if !out.stderr.trim().is_empty() {
                out.stderr.trim().to_string()
            } else {
                out.stdout.trim().to_string()
            };
            Err(format!("Error remoto de Docker: {detail}"))
        }
    }

    /// Runs 04-update-app.sh (or fallback git pull + docker compose up -d --build) streaming output.
    pub fn update_app_streaming(
        ssh: &SshManager,
        cfg: &SshConfig,
        app_port: u16,
        stop_flag: Arc<AtomicBool>,
        tx: Sender<String>,
    ) -> Result<(), String> {
        let app_dir = shell_quote(&cfg.remote_app_dir);
        let cmd = format!(
            concat!(
                "set -e; ",
                "if [ -x /usr/local/bin/farmacia-backup.sh ]; then ",
                "echo '==> [1/4] Creando respaldo de seguridad...'; ",
                "sudo -n /usr/local/bin/farmacia-backup.sh || echo 'AVISO: respaldo requiere sudo sin clave; continuando...'; ",
                "fi; ",
                "echo '==> [2/4] Descargando cambios desde GitHub...'; ",
                "git -C {dir} fetch origin main; ",
                "git -C {dir} pull --ff-only origin main; ",
                "echo '==> [3/4] Reconstruyendo y reiniciando contenedor Docker...'; ",
                "D=docker; docker info >/dev/null 2>&1 || D='sudo -n docker'; ",
                "$D compose -f {dir}/docker-compose.yml --env-file {dir}/.env up -d --build; ",
                "$D image prune -f >/dev/null 2>&1 || true; ",
                "echo '==> [4/4] Verificando /api/health...'; ",
                "for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15; do ",
                "if curl -fsS http://127.0.0.1:{port}/api/health >/dev/null 2>&1; then ",
                "echo 'Actualización completada. Servidor saludable.'; exit 0; ",
                "fi; sleep 2; done; ",
                "echo 'ERROR: El servidor no respondió saludable tras actualizar.' >&2; exit 1"
            ),
            dir = app_dir,
            port = app_port
        );

        let code = ssh.exec_streaming(&cmd, stop_flag, tx)?;
        if code == 0 {
            Ok(())
        } else {
            Err(format!("La actualización finalizó con error (código {code}). Revisa la terminal."))
        }
    }

    /// Triggers an immediate online SQLite backup on Ubuntu Server.
    pub fn run_backup_now(
        ssh: &SshManager,
        cfg: &SshConfig,
        sudo_pass: Option<&str>,
    ) -> Result<String, SudoExecError> {
        let app_dir = shell_quote(&cfg.remote_app_dir);
        let backup_dir = shell_quote(&cfg.remote_backup_dir);
        let script = format!(
            "sh -c \"if [ -x /usr/local/bin/farmacia-backup.sh ]; then /usr/local/bin/farmacia-backup.sh; else mkdir -p {bdir} && f={bdir}/farmacia_\\$(date +%Y%m%d_%H%M%S).db && sqlite3 {adir}/data/farmacia.db '.timeout 5000' \\\"VACUUM INTO '\\$f';\\\" && echo \\\"Respaldo creado: \\$f\\\"; fi\"",
            adir = app_dir,
            bdir = backup_dir
        );
        let out = ssh.exec_sudo(&script, sudo_pass, Duration::from_secs(60))?;
        let summary = out
            .stdout
            .lines()
            .rev()
            .find(|l| !l.trim().is_empty())
            .map(|l| l.trim().to_string())
            .unwrap_or_else(|| "Respaldo SQLite creado en el servidor.".to_string());
        Ok(summary)
    }

    /// Finds the newest SQLite backup in `remote_backup_dir` (creating one if empty),
    /// downloads its bytes over SSH, and validates the SQLite header.
    pub fn download_latest_backup(
        ssh: &SshManager,
        cfg: &SshConfig,
        sudo_pass: Option<&str>,
    ) -> Result<(String, Vec<u8>), SudoExecError> {
        let bdir = shell_quote(&cfg.remote_backup_dir);
        let find_cmd = format!(
            "sh -c \"ls -1t {bdir}/farmacia_*.db 2>/dev/null | head -n 1\""
        );

        let mut latest_path = ssh
            .exec_sudo(&find_cmd, sudo_pass, Duration::from_secs(15))?
            .stdout
            .trim()
            .to_string();

        if latest_path.is_empty() {
            // Create a fresh online backup first
            let _ = Self::run_backup_now(ssh, cfg, sudo_pass)?;
            latest_path = ssh
                .exec_sudo(&find_cmd, sudo_pass, Duration::from_secs(15))?
                .stdout
                .trim()
                .to_string();
        }

        if latest_path.is_empty() {
            return Err(SudoExecError::Failed(format!(
                "No se encontraron archivos farmacia_*.db en {}.",
                cfg.remote_backup_dir
            )));
        }

        let bytes = ssh.download_file_bytes(&latest_path, true, sudo_pass)?;
        validate_sqlite_bytes(&bytes).map_err(SudoExecError::Failed)?;

        let filename = latest_path
            .rsplit('/')
            .next()
            .unwrap_or("farmacia_respaldo.db")
            .to_string();

        Ok((filename, bytes))
    }

    /// Safely schedules an Ubuntu Server reboot (1s delay so SSH returns cleanly).
    pub fn reboot_server(ssh: &SshManager, sudo_pass: Option<&str>) -> Result<(), SudoExecError> {
        let _ = ssh.exec_sudo(
            "sh -c 'nohup sh -c \"sleep 1 && reboot\" >/dev/null 2>&1 &'",
            sudo_pass,
            Duration::from_secs(10),
        )?;
        Ok(())
    }
}

impl ServerBackend for RemoteUbuntuBackend {
    fn status(&self, _project_dir: &str, port: u16) -> ServerStatus {
        if !self.ssh.is_connected() {
            if !self.host.is_empty() && network::check_health_host(&self.host, port) {
                return ServerStatus::Online;
            }
            return ServerStatus::SshDisconnected;
        }

        if !self.host.is_empty() && network::check_health_host(&self.host, port) {
            return ServerStatus::Online;
        }

        // Check via SSH on server loopback in case LAN firewall/port differs
        let probe = format!(
            "curl -fsS --max-time 2 http://127.0.0.1:{port}/api/health >/dev/null 2>&1 && echo OK || docker inspect -f '{{{{.State.Status}}}}' inventario_farmacia_hlo 2>/dev/null || echo stopped"
        );
        match self.ssh.exec_command(&probe, Duration::from_secs(5)) {
            Ok(out) => {
                let s = out.stdout.trim();
                if s == "OK" {
                    ServerStatus::Online
                } else if s == "running" || s == "restarting" {
                    ServerStatus::Starting
                } else {
                    ServerStatus::Offline
                }
            }
            Err(_) => ServerStatus::SshDisconnected,
        }
    }

    fn start(&self, project_dir: &str) -> Result<(), String> {
        self.run_remote_compose(project_dir, "up -d")
    }

    fn stop(&self, project_dir: &str) -> Result<(), String> {
        self.run_remote_compose(project_dir, "stop")
    }

    fn restart(&self, project_dir: &str) -> Result<(), String> {
        self.run_remote_compose(project_dir, "up -d --force-recreate")
    }

    fn stream_logs(
        &self,
        project_dir: &str,
        stop_flag: Arc<AtomicBool>,
        tx: Sender<String>,
    ) -> Result<(), String> {
        let cmd = format!(
            "{} logs -f --tail 100 --no-color",
            Self::compose_prefix(project_dir)
        );
        let _ = self.ssh.exec_streaming(&cmd, stop_flag, tx)?;
        Ok(())
    }
}
