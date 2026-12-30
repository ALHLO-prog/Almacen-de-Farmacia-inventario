use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::Sender;
use std::sync::{Arc, Mutex};
use std::time::Duration;

use russh::keys::{self, HashAlg, PrivateKeyWithHashAlg, PublicKeyOrCertificate};
use russh::{client, ChannelMsg, Disconnect};
use tokio::runtime::{Builder, Runtime};

use crate::config::{expand_tilde_path, SshAuthMethod, SshConfig};

const SQLITE_HEADER: &[u8] = b"SQLite format 3\0";

#[derive(Debug, Clone)]
pub struct SshRuntimeCreds {
    pub password: String,
    pub key_passphrase: String,
    pub sudo_password: String,
}

impl Default for SshRuntimeCreds {
    fn default() -> Self {
        Self {
            password: String::new(),
            key_passphrase: String::new(),
            sudo_password: String::new(),
        }
    }
}

#[derive(Debug, Clone)]
pub struct HostKeyVerification {
    pub host_key_id: String,
    pub fingerprint: String,
    pub previous_fingerprint: Option<String>,
}

#[derive(Debug)]
pub enum ConnectOutcome {
    Connected { server_banner: String },
    NeedsHostKeyApproval(HostKeyVerification),
    AuthRequired(String),
    Failed(String),
}

#[derive(Debug, Clone)]
pub struct CommandOutput {
    pub exit_code: u32,
    pub stdout: String,
    pub stderr: String,
}

#[derive(Debug)]
pub enum SudoExecError {
    PasswordRequired,
    Failed(String),
}

struct ClientHandler {
    expected_fp: Option<String>,
    allow_unknown: bool,
    seen_fp: Arc<Mutex<Option<String>>>,
}

impl client::Handler for ClientHandler {
    type Error = russh::Error;

    async fn check_server_key(
        &mut self,
        server_public_key: &PublicKeyOrCertificate,
    ) -> Result<bool, Self::Error> {
        let fp = server_public_key
            .public_key()
            .fingerprint(HashAlg::Sha256)
            .to_string();

        if let Ok(mut guard) = self.seen_fp.lock() {
            *guard = Some(fp.clone());
        }

        if let Some(expected) = &self.expected_fp {
            return Ok(expected == &fp);
        }

        Ok(self.allow_unknown)
    }
}

/// Manages a single persistent multiplexed SSH connection backed by a dedicated
/// lightweight Tokio runtime so UI threads never block.
pub struct SshManager {
    rt: Runtime,
    handle: Mutex<Option<Arc<client::Handle<ClientHandler>>>>,
}

impl SshManager {
    pub fn new() -> Result<Self, String> {
        let rt = Builder::new_multi_thread()
            .worker_threads(2)
            .enable_all()
            .thread_name("farmacia-ssh")
            .build()
            .map_err(|e| format!("No se pudo iniciar el motor SSH: {e}"))?;

        Ok(Self {
            rt,
            handle: Mutex::new(None),
        })
    }

    pub fn is_connected(&self) -> bool {
        self.handle
            .lock()
            .map(|g| g.is_some())
            .unwrap_or(false)
    }

    pub fn disconnect(&self) {
        let taken = self.handle.lock().ok().and_then(|mut g| g.take());
        if let Some(h) = taken {
            let _ = self.rt.block_on(async {
                let _ = tokio::time::timeout(
                    Duration::from_secs(2),
                    h.disconnect(Disconnect::ByApplication, "Cerrando panel", "es"),
                )
                .await;
            });
        }
    }

    /// Connects and authenticates to the Ubuntu Server, verifying its host key via TOFU.
    /// If `trust_fingerprint` is `Some(fp)`, it is treated as the expected fingerprint.
    pub fn connect(
        &self,
        cfg: &SshConfig,
        creds: &SshRuntimeCreds,
        trust_fingerprint: Option<&str>,
    ) -> ConnectOutcome {
        self.disconnect();

        let host = cfg.host.trim();
        let user = cfg.username.trim();
        if host.is_empty() || user.is_empty() || cfg.port == 0 {
            return ConnectOutcome::Failed(
                "Configura la IP/host, puerto y usuario SSH en Configuraciones.".to_string(),
            );
        }

        let host_key_id = cfg.host_key_id();
        let expected_fp = trust_fingerprint
            .map(|s| s.to_string())
            .or_else(|| cfg.known_hosts.get(&host_key_id).cloned());

        let seen_fp: Arc<Mutex<Option<String>>> = Arc::new(Mutex::new(None));
        let handler = ClientHandler {
            expected_fp: expected_fp.clone(),
            allow_unknown: false,
            seen_fp: seen_fp.clone(),
        };

        let mut ssh_cfg = client::Config::default();
        ssh_cfg.keepalive_interval = Some(Duration::from_secs(15));
        ssh_cfg.keepalive_max = 3;
        ssh_cfg.inactivity_timeout = Some(Duration::from_secs(90));
        let ssh_cfg = Arc::new(ssh_cfg);

        let addr = (host.to_string(), cfg.port);

        let connect_res = self.rt.block_on(async {
            tokio::time::timeout(Duration::from_secs(8), client::connect(ssh_cfg, addr, handler))
                .await
        });

        let mut session = match connect_res {
            Ok(Ok(sess)) => sess,
            Ok(Err(err)) => {
                // If host key check rejected the connection, surface a friendly TOFU prompt
                if let Ok(guard) = seen_fp.lock() {
                    if let Some(fp) = guard.clone() {
                        let mismatched = match &expected_fp {
                            None => true,
                            Some(exp) => exp != &fp,
                        };
                        if mismatched {
                            return ConnectOutcome::NeedsHostKeyApproval(HostKeyVerification {
                                host_key_id,
                                fingerprint: fp,
                                previous_fingerprint: expected_fp,
                            });
                        }
                    }
                }
                return ConnectOutcome::Failed(format!("No se pudo conectar por SSH: {err}"));
            }
            Err(_) => {
                return ConnectOutcome::Failed(format!(
                    "Tiempo de espera agotado al conectar a {host}:{} (8s). Verifica red y puerto SSH.",
                    cfg.port
                ));
            }
        };

        // Authenticate using the configured method (with password fallback if needed)
        let auth_result = self.rt.block_on(async {
            match cfg.auth_method {
                SshAuthMethod::KeyFile => {
                    let key_path_str = cfg.key_path.trim();
                    if key_path_str.is_empty() {
                        return Err(AuthFail::NeedsInput(
                            "Selecciona un archivo de clave SSH en Configuraciones o cambia a contraseña.".to_string(),
                        ));
                    }
                    let expanded = expand_tilde_path(key_path_str);
                    if !expanded.exists() {
                        return Err(AuthFail::Fatal(format!(
                            "No existe el archivo de clave SSH: {}",
                            expanded.display()
                        )));
                    }
                    let pass = if creds.key_passphrase.is_empty() {
                        None
                    } else {
                        Some(creds.key_passphrase.as_str())
                    };
                    let key_pair = match keys::load_secret_key(&expanded, pass) {
                        Ok(k) => k,
                        Err(keys::Error::KeyIsEncrypted) => {
                            return Err(AuthFail::NeedsInput(
                                "La clave SSH está cifrada. Ingresa su frase de paso para conectar.".to_string(),
                            ));
                        }
                        Err(e) => {
                            return Err(AuthFail::Fatal(format!(
                                "No se pudo leer la clave SSH ({e}). Verifica que sea la llave privada y su frase de paso."
                            )));
                        }
                    };

                    let best_hash = session
                        .best_supported_rsa_hash()
                        .await
                        .ok()
                        .flatten()
                        .flatten();
                    let res = session
                        .authenticate_publickey(
                            user,
                            PrivateKeyWithHashAlg::new(Arc::new(key_pair), best_hash),
                        )
                        .await
                        .map_err(|e| AuthFail::Fatal(format!("Error autenticando con clave SSH: {e}")))?;

                    if res.success() {
                        Ok(())
                    } else if !creds.password.is_empty() {
                        // Optional fallback to password if user also provided one
                        let pw_res = session
                            .authenticate_password(user, &creds.password)
                            .await
                            .map_err(|e| AuthFail::Fatal(format!("Error autenticando con contraseña: {e}")))?;
                        if pw_res.success() {
                            Ok(())
                        } else {
                            Err(AuthFail::NeedsInput(
                                "La clave SSH y la contraseña fueron rechazadas por el servidor.".to_string(),
                            ))
                        }
                    } else {
                        Err(AuthFail::NeedsInput(
                            "El servidor rechazó la clave SSH. Verifica authorized_keys o ingresa contraseña.".to_string(),
                        ))
                    }
                }
                SshAuthMethod::Password => {
                    if creds.password.is_empty() {
                        return Err(AuthFail::NeedsInput(
                            "Ingresa la contraseña SSH del servidor para conectar.".to_string(),
                        ));
                    }
                    let res = session
                        .authenticate_password(user, &creds.password)
                        .await
                        .map_err(|e| AuthFail::Fatal(format!("Error autenticando con contraseña: {e}")))?;
                    if res.success() {
                        Ok(())
                    } else {
                        Err(AuthFail::NeedsInput(
                            "Usuario o contraseña SSH incorrectos.".to_string(),
                        ))
                    }
                }
            }
        });

        match auth_result {
            Ok(()) => {
                let arc_session = Arc::new(session);
                if let Ok(mut guard) = self.handle.lock() {
                    *guard = Some(arc_session);
                }
                // Quick lightweight probe to get remote hostname
                let host_label = self
                    .exec_command("hostname -s 2>/dev/null || hostname", Duration::from_secs(4))
                    .map(|o| o.stdout.trim().to_string())
                    .unwrap_or_else(|_| host.to_string());
                ConnectOutcome::Connected {
                    server_banner: host_label,
                }
            }
            Err(AuthFail::NeedsInput(msg)) => {
                let _ = self.rt.block_on(async {
                    let _ = session
                        .disconnect(Disconnect::ByApplication, "", "es")
                        .await;
                });
                ConnectOutcome::AuthRequired(msg)
            }
            Err(AuthFail::Fatal(msg)) => {
                let _ = self.rt.block_on(async {
                    let _ = session
                        .disconnect(Disconnect::ByApplication, "", "es")
                        .await;
                });
                ConnectOutcome::Failed(msg)
            }
        }
    }

    fn current_handle(&self) -> Result<Arc<client::Handle<ClientHandler>>, String> {
        self.handle
            .lock()
            .ok()
            .and_then(|g| g.clone())
            .ok_or_else(|| "No hay conexión SSH activa.".to_string())
    }

    fn invalidate_if_disconnected(&self, err_msg: &str) {
        let lower = err_msg.to_ascii_lowercase();
        if lower.contains("disconnect")
            || lower.contains("closed")
            || lower.contains("broken pipe")
            || lower.contains("connection reset")
            || lower.contains("eof")
        {
            if let Ok(mut guard) = self.handle.lock() {
                *guard = None;
            }
        }
    }

    pub fn exec_command(&self, command: &str, timeout: Duration) -> Result<CommandOutput, String> {
        self.exec_with_stdin(command, None, timeout)
    }

    pub fn exec_with_stdin(
        &self,
        command: &str,
        stdin_data: Option<&[u8]>,
        timeout: Duration,
    ) -> Result<CommandOutput, String> {
        let handle = self.current_handle()?;
        let cmd = command.to_string();
        let stdin_owned = stdin_data.map(|b| b.to_vec());

        let res = self.rt.block_on(async move {
            tokio::time::timeout(timeout, async move {
                let mut channel = handle
                    .channel_open_session()
                    .await
                    .map_err(|e| format!("Error abriendo canal SSH: {e}"))?;

                channel
                    .exec(true, cmd)
                    .await
                    .map_err(|e| format!("Error ejecutando comando remoto: {e}"))?;

                if let Some(input) = stdin_owned {
                    channel
                        .data(&input[..])
                        .await
                        .map_err(|e| format!("Error enviando entrada estándar SSH: {e}"))?;
                    let _ = channel.eof().await;
                }

                let mut stdout_bytes = Vec::new();
                let mut stderr_bytes = Vec::new();
                let mut exit_code: u32 = 0;

                while let Some(msg) = channel.wait().await {
                    match msg {
                        ChannelMsg::Data { data } => stdout_bytes.extend_from_slice(&data),
                        ChannelMsg::ExtendedData { data, ext } if ext == 1 => {
                            stderr_bytes.extend_from_slice(&data)
                        }
                        ChannelMsg::ExitStatus { exit_status } => exit_code = exit_status,
                        ChannelMsg::Eof | ChannelMsg::Close => break,
                        _ => {}
                    }
                }

                Ok::<CommandOutput, String>(CommandOutput {
                    exit_code,
                    stdout: String::from_utf8_lossy(&stdout_bytes).to_string(),
                    stderr: String::from_utf8_lossy(&stderr_bytes).to_string(),
                })
            })
            .await
            .map_err(|_| "Tiempo de espera agotado ejecutando comando en Ubuntu Server.".to_string())?
        });

        if let Err(ref e) = res {
            self.invalidate_if_disconnected(e);
        }
        res
    }

    /// Streams lines from stdout/stderr of a long-running remote command (metrics loop,
    /// `docker compose logs -f`, or `04-update-app.sh`) until `stop_flag` is set or command exits.
    pub fn exec_streaming(
        &self,
        command: &str,
        stop_flag: Arc<AtomicBool>,
        tx: Sender<String>,
    ) -> Result<u32, String> {
        let handle = self.current_handle()?;
        let cmd = command.to_string();

        let res = self.rt.block_on(async move {
            let mut channel = handle
                .channel_open_session()
                .await
                .map_err(|e| format!("Error abriendo canal SSH: {e}"))?;

            channel
                .exec(true, cmd)
                .await
                .map_err(|e| format!("Error iniciando flujo remoto: {e}"))?;

            let mut out_buf = String::new();
            let mut err_buf = String::new();
            let mut exit_code: u32 = 0;

            loop {
                if stop_flag.load(Ordering::Relaxed) {
                    let _ = channel.close().await;
                    break;
                }

                match tokio::time::timeout(Duration::from_millis(250), channel.wait()).await {
                    Ok(Some(ChannelMsg::Data { data })) => {
                        let chunk = String::from_utf8_lossy(&data);
                        out_buf.push_str(&chunk);
                        while let Some(pos) = out_buf.find('\n') {
                            let line = out_buf[..pos].trim_end_matches('\r').to_string();
                            out_buf.drain(..=pos);
                            if tx.send(line).is_err() {
                                let _ = channel.close().await;
                                return Ok(exit_code);
                            }
                        }
                    }
                    Ok(Some(ChannelMsg::ExtendedData { data, ext })) if ext == 1 => {
                        let chunk = String::from_utf8_lossy(&data);
                        err_buf.push_str(&chunk);
                        while let Some(pos) = err_buf.find('\n') {
                            let line = err_buf[..pos].trim_end_matches('\r').to_string();
                            err_buf.drain(..=pos);
                            if tx.send(line).is_err() {
                                let _ = channel.close().await;
                                return Ok(exit_code);
                            }
                        }
                    }
                    Ok(Some(ChannelMsg::ExitStatus { exit_status })) => {
                        exit_code = exit_status;
                    }
                    Ok(Some(ChannelMsg::Close)) | Ok(None) => {
                        if !out_buf.trim().is_empty() {
                            let _ = tx.send(out_buf.trim_end_matches('\r').to_string());
                        }
                        if !err_buf.trim().is_empty() {
                            let _ = tx.send(err_buf.trim_end_matches('\r').to_string());
                        }
                        break;
                    }
                    Ok(_) => {}
                    Err(_) => {
                        // 250ms poll timeout to re-check stop_flag
                    }
                }
            }

            Ok::<u32, String>(exit_code)
        });

        if let Err(ref e) = res {
            self.invalidate_if_disconnected(e);
        }
        res
    }

    /// Downloads raw binary bytes of a remote file over a multiplexed SSH exec channel.
    pub fn download_file_bytes(&self, remote_path: &str, use_sudo: bool, sudo_pass: Option<&str>) -> Result<Vec<u8>, SudoExecError> {
        let handle = self
            .current_handle()
            .map_err(SudoExecError::Failed)?;

        let quoted = shell_quote(remote_path);
        let (cmd, stdin_data) = if use_sudo {
            match sudo_pass {
                Some(pw) if !pw.is_empty() => (
                    format!("sudo -S -p '' cat -- {quoted}"),
                    Some(format!("{pw}\n").into_bytes()),
                ),
                _ => (format!("sudo -n cat -- {quoted}"), None),
            }
        } else {
            (format!("cat -- {quoted}"), None)
        };

        let res = self.rt.block_on(async move {
            tokio::time::timeout(Duration::from_secs(120), async move {
                let mut channel = handle
                    .channel_open_session()
                    .await
                    .map_err(|e| SudoExecError::Failed(format!("Error abriendo canal SSH: {e}")))?;

                channel
                    .exec(true, cmd)
                    .await
                    .map_err(|e| SudoExecError::Failed(format!("Error iniciando descarga remota: {e}")))?;

                if let Some(input) = stdin_data {
                    channel
                        .data(&input[..])
                        .await
                        .map_err(|e| SudoExecError::Failed(format!("Error enviando credencial sudo: {e}")))?;
                    let _ = channel.eof().await;
                }

                let mut stdout_bytes = Vec::new();
                let mut stderr_bytes = Vec::new();
                let mut exit_code: u32 = 0;

                while let Some(msg) = channel.wait().await {
                    match msg {
                        ChannelMsg::Data { data } => stdout_bytes.extend_from_slice(&data),
                        ChannelMsg::ExtendedData { data, ext } if ext == 1 => {
                            stderr_bytes.extend_from_slice(&data)
                        }
                        ChannelMsg::ExitStatus { exit_status } => exit_code = exit_status,
                        ChannelMsg::Eof | ChannelMsg::Close => break,
                        _ => {}
                    }
                }

                if exit_code != 0 {
                    let err_txt = String::from_utf8_lossy(&stderr_bytes).trim().to_string();
                    if is_sudo_password_prompt(&err_txt) {
                        return Err(SudoExecError::PasswordRequired);
                    }
                    return Err(SudoExecError::Failed(if err_txt.is_empty() {
                        format!("Error leyendo archivo remoto (código {exit_code}).")
                    } else {
                        err_txt
                    }));
                }

                Ok(stdout_bytes)
            })
            .await
            .map_err(|_| SudoExecError::Failed("Tiempo de espera agotado descargando respaldo.".to_string()))?
        });

        if let Err(SudoExecError::Failed(ref e)) = res {
            self.invalidate_if_disconnected(e);
        }
        res
    }

    /// Runs a command with `sudo`: first tries `sudo -n` (no password). If Ubuntu asks
    /// for a password and `sudo_pass` is available in memory, retries with `sudo -S -p ''`.
    pub fn exec_sudo(
        &self,
        inner_cmd: &str,
        sudo_pass: Option<&str>,
        timeout: Duration,
    ) -> Result<CommandOutput, SudoExecError> {
        // Attempt 1: passwordless sudo
        let non_interactive = format!("sudo -n {inner_cmd}");
        let first = self
            .exec_command(&non_interactive, timeout)
            .map_err(SudoExecError::Failed)?;

        if first.exit_code == 0 {
            return Ok(first);
        }

        if !is_sudo_password_prompt(&first.stderr) {
            let detail = if !first.stderr.trim().is_empty() {
                first.stderr.trim().to_string()
            } else {
                first.stdout.trim().to_string()
            };
            return Err(SudoExecError::Failed(detail));
        }

        // Attempt 2: sudo -S using in-memory password if provided
        let Some(pw) = sudo_pass.filter(|p| !p.is_empty()) else {
            return Err(SudoExecError::PasswordRequired);
        };

        let stdin = format!("{pw}\n");
        let interactive = format!("sudo -S -p '' {inner_cmd}");
        let second = self
            .exec_with_stdin(&interactive, Some(stdin.as_bytes()), timeout)
            .map_err(SudoExecError::Failed)?;

        if second.exit_code == 0 {
            Ok(second)
        } else {
            let detail = second.stderr.trim().to_string();
            if is_sudo_password_prompt(&detail) || detail.to_ascii_lowercase().contains("incorrect password") {
                Err(SudoExecError::PasswordRequired)
            } else {
                Err(SudoExecError::Failed(if detail.is_empty() {
                    second.stdout.trim().to_string()
                } else {
                    detail
                }))
            }
        }
    }
}

enum AuthFail {
    NeedsInput(String),
    Fatal(String),
}

pub fn shell_quote(raw: &str) -> String {
    let escaped = raw.replace('\'', "'\\''");
    format!("'{escaped}'")
}

pub fn validate_sqlite_bytes(bytes: &[u8]) -> Result<(), String> {
    if bytes.len() < SQLITE_HEADER.len() || &bytes[..SQLITE_HEADER.len()] != SQLITE_HEADER {
        return Err("El archivo descargado no tiene una cabecera SQLite válida.".to_string());
    }
    Ok(())
}

fn is_sudo_password_prompt(stderr: &str) -> bool {
    let lower = stderr.to_ascii_lowercase();
    lower.contains("a password is required")
        || lower.contains("terminal is required")
        || lower.contains("sorry, try again")
        || lower.contains("contraseña")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn shell_quote_escapes_single_quotes_safely() {
        assert_eq!(shell_quote("/opt/farmacia-hlo"), "'/opt/farmacia-hlo'");
        assert_eq!(
            shell_quote("/opt/farmacia hlo/o'clock"),
            "'/opt/farmacia hlo/o'\\''clock'"
        );
    }

    #[test]
    fn validates_sqlite_header_before_saving() {
        let mut valid = SQLITE_HEADER.to_vec();
        valid.extend_from_slice(&[0u8; 64]);
        assert!(validate_sqlite_bytes(&valid).is_ok());

        assert!(validate_sqlite_bytes(b"not a sqlite file").is_err());
        assert!(validate_sqlite_bytes(b"").is_err());
    }
}
