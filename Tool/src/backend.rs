use std::io::{BufRead, BufReader};
use std::path::Path;
use std::process::{Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::Sender;
use std::sync::Arc;
use std::thread;

use crate::network;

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
    Checking,
}

impl ServerStatus {
    pub fn label(&self) -> &'static str {
        match self {
            Self::Online => "En línea",
            Self::Starting => "Iniciando...",
            Self::Offline => "Apagado",
            Self::DockerUnavailable => "Docker cerrado",
            Self::Checking => "Comprobando...",
        }
    }
}

/// Abstraction layer so a future Ubuntu Server SSH implementation can plug in
/// without modifying the UI components.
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
                Ok(None) => thread::sleep(std::time::Duration::from_millis(150)),
                Err(_) => break,
            }
        }

        let _ = child.kill();
        let _ = child.wait();
        Ok(())
    }
}

/// Placeholder for the upcoming remote Ubuntu Server (SSH + Docker) backend.
#[allow(dead_code)]
pub struct RemoteUbuntuPlaceholder;
