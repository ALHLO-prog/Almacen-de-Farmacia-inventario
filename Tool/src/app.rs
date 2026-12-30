use std::collections::VecDeque;
use std::fs;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::Arc;
use std::thread;
use std::time::{Duration, Instant};

use eframe::egui::{self, Color32, CornerRadius, RichText, Stroke};

use crate::backend::{LocalDockerBackend, RemoteUbuntuBackend, ServerBackend, ServerStatus};
use crate::config::{AppSettings, ServerMode, SshAuthMethod};
use crate::help_docs::{self, HelpTopic};
use crate::metrics::{self, CpuSample, ServerMetrics, REMOTE_METRICS_SCRIPT};
use crate::network;
use crate::ssh_client::{ConnectOutcome, HostKeyVerification, SshManager, SshRuntimeCreds, SudoExecError};
use crate::system_net::{self, DomainState, FirewallState};
use crate::theme::{
    self, BG_SUBTLE, BG_TERMINAL, BORDER, DANGER, DANGER_BG, FG_TERMINAL, PRIMARY, PRIMARY_LIGHT,
    SUCCESS, SUCCESS_BG, TEXT_PRIMARY, TEXT_SECONDARY, WARNING, WARNING_BG,
};

const MAX_LOG_LINES: usize = 500;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum PendingSudoAction {
    BackupNow,
    DownloadBackup,
    RebootServer,
}

impl PendingSudoAction {
    fn label(self) -> &'static str {
        match self {
            Self::BackupNow => "Respaldo SQLite ahora",
            Self::DownloadBackup => "Descargar respaldo .db",
            Self::RebootServer => "Reiniciar servidor Ubuntu",
        }
    }
}

enum WorkerMsg {
    Status(ServerStatus),
    NetStatus {
        firewall: FirewallState,
        domain: DomainState,
    },
    ActionDone {
        label: String,
        result: Result<(), String>,
    },
    NetActionDone {
        label: String,
        result: Result<String, String>,
    },
    LogLine(String),
    LogEnded,
    SshConnectResult(ConnectOutcome),
    SshTestResult {
        ok: bool,
        message: String,
        host_key_prompt: Option<HostKeyVerification>,
    },
    MetricsSample(ServerMetrics),
    MetricsEnded(Option<String>),
    BackupCreated(Result<String, SudoExecError>),
    BackupDownloaded(Result<(String, Vec<u8>), SudoExecError>),
    RebootDone(Result<(), SudoExecError>),
}

pub struct FarmaciaApp {
    ctx: egui::Context,
    backend: Arc<dyn ServerBackend>,
    ssh_manager: Option<Arc<SshManager>>,
    ssh_creds: SshRuntimeCreds,
    ssh_connected: bool,
    ssh_connecting: bool,
    ssh_server_banner: Option<String>,
    ssh_auth_notice: Option<String>,
    quick_secret_input: String,

    settings: AppSettings,
    draft: AppSettings,
    draft_port: String,
    draft_session_days: String,
    draft_ssh_port: String,
    draft_ssh_password: String,
    draft_ssh_passphrase: String,
    ssh_test_busy: bool,
    ssh_test_status: Option<(bool, String)>,

    status: ServerStatus,
    firewall_state: FirewallState,
    domain_state: DomainState,
    busy_label: Option<String>,
    toast: Option<(String, bool, Instant)>, // (message, is_error, created_at)

    metrics: Option<ServerMetrics>,
    metrics_stop: Option<Arc<AtomicBool>>,

    show_terminal: bool,
    log_lines: VecDeque<String>,
    log_stop: Option<Arc<AtomicBool>>,

    show_settings: bool,
    confirm_stop: bool,
    confirm_reboot: bool,
    confirm_reboot_ack: bool,
    pending_host_key: Option<HostKeyVerification>,
    pending_host_key_from_test: bool,
    pending_sudo_action: Option<PendingSudoAction>,
    sudo_input: String,
    sudo_error: Option<String>,
    open_help: Option<HelpTopic>,

    msg_tx: Sender<WorkerMsg>,
    msg_rx: Receiver<WorkerMsg>,
    last_status_poll: Instant,
    poll_in_flight: Arc<AtomicBool>,
}

impl FarmaciaApp {
    pub fn new(ctx: egui::Context) -> Self {
        let settings = AppSettings::load();
        let ssh_manager = SshManager::new().ok().map(Arc::new);
        let backend = Self::build_backend(&settings, &ssh_manager);

        let draft = settings.clone();
        let draft_port = settings.app_port.to_string();
        let draft_session_days = settings.session_days.to_string();
        let draft_ssh_port = settings.ssh.port.to_string();
        let (msg_tx, msg_rx) = mpsc::channel();

        let initial_status = match settings.server_mode {
            ServerMode::LocalDocker => ServerStatus::Checking,
            ServerMode::RemoteUbuntu => ServerStatus::SshDisconnected,
        };

        let mut app = Self {
            ctx,
            backend,
            ssh_manager,
            ssh_creds: SshRuntimeCreds::default(),
            ssh_connected: false,
            ssh_connecting: false,
            ssh_server_banner: None,
            ssh_auth_notice: None,
            quick_secret_input: String::new(),
            settings,
            draft,
            draft_port,
            draft_session_days,
            draft_ssh_port,
            draft_ssh_password: String::new(),
            draft_ssh_passphrase: String::new(),
            ssh_test_busy: false,
            ssh_test_status: None,
            status: initial_status,
            firewall_state: FirewallState::Checking,
            domain_state: DomainState::Checking,
            busy_label: None,
            toast: None,
            metrics: None,
            metrics_stop: None,
            show_terminal: false,
            log_lines: VecDeque::with_capacity(MAX_LOG_LINES),
            log_stop: None,
            show_settings: false,
            confirm_stop: false,
            confirm_reboot: false,
            confirm_reboot_ack: false,
            pending_host_key: None,
            pending_host_key_from_test: false,
            pending_sudo_action: None,
            sudo_input: String::new(),
            sudo_error: None,
            open_help: None,
            msg_tx,
            msg_rx,
            last_status_poll: Instant::now() - Duration::from_secs(10),
            poll_in_flight: Arc::new(AtomicBool::new(false)),
        };

        app.adjust_window_size();

        match app.settings.server_mode {
            ServerMode::LocalDocker => {
                app.trigger_status_poll();
                app.trigger_net_status_check();
            }
            ServerMode::RemoteUbuntu => {
                // Auto-connect seamlessly if SSH key is configured (no password needed upfront)
                if app.settings.ssh.is_configured()
                    && app.settings.ssh.auth_method == SshAuthMethod::KeyFile
                    && !app.settings.ssh.key_path.trim().is_empty()
                {
                    app.connect_ssh(None);
                } else {
                    app.trigger_status_poll();
                }
            }
        }

        app
    }

    fn build_backend(
        settings: &AppSettings,
        ssh_manager: &Option<Arc<SshManager>>,
    ) -> Arc<dyn ServerBackend> {
        match settings.server_mode {
            ServerMode::LocalDocker => Arc::new(LocalDockerBackend),
            ServerMode::RemoteUbuntu => {
                if let Some(mgr) = ssh_manager {
                    Arc::new(RemoteUbuntuBackend::new(
                        mgr.clone(),
                        settings.ssh.host.trim().to_string(),
                    ))
                } else {
                    Arc::new(LocalDockerBackend)
                }
            }
        }
    }

    fn active_project_dir(&self) -> String {
        match self.settings.server_mode {
            ServerMode::LocalDocker => self.settings.project_dir.clone(),
            ServerMode::RemoteUbuntu => self.settings.ssh.remote_app_dir.clone(),
        }
    }

    fn adjust_window_size(&self) {
        let size = match (self.settings.server_mode, self.show_terminal) {
            (ServerMode::LocalDocker, false) => egui::vec2(620.0, 510.0),
            (ServerMode::LocalDocker, true) => egui::vec2(760.0, 700.0),
            (ServerMode::RemoteUbuntu, false) => egui::vec2(680.0, 650.0),
            (ServerMode::RemoteUbuntu, true) => egui::vec2(780.0, 800.0),
        };
        self.ctx
            .send_viewport_cmd(egui::ViewportCommand::InnerSize(size));
    }

    fn notify(&mut self, msg: impl Into<String>, is_error: bool) {
        self.toast = Some((msg.into(), is_error, Instant::now()));
    }

    fn push_log_line(&mut self, line: String) {
        if self.log_lines.len() >= MAX_LOG_LINES {
            self.log_lines.pop_front();
        }
        self.log_lines.push_back(line);
    }

    fn drain_messages(&mut self) {
        while let Ok(msg) = self.msg_rx.try_recv() {
            match msg {
                WorkerMsg::Status(st) => {
                    if !self.ssh_connecting {
                        self.status = st;
                    }
                    self.poll_in_flight.store(false, Ordering::Relaxed);
                }
                WorkerMsg::NetStatus { firewall, domain } => {
                    self.firewall_state = firewall;
                    self.domain_state = domain;
                }
                WorkerMsg::NetActionDone { label, result } => {
                    self.busy_label = None;
                    match result {
                        Ok(msg) => self.notify(msg, false),
                        Err(err) => self.notify(format!("{label}: {err}"), true),
                    }
                    self.trigger_net_status_check();
                }
                WorkerMsg::ActionDone { label, result } => {
                    self.busy_label = None;
                    match result {
                        Ok(()) => {
                            self.notify(format!("{label} completado."), false);
                            self.trigger_status_poll();
                            if self.show_terminal && self.log_stop.is_none() {
                                self.start_log_stream();
                            }
                        }
                        Err(err) => {
                            self.notify(err, true);
                            self.trigger_status_poll();
                        }
                    }
                }
                WorkerMsg::LogLine(line) => self.push_log_line(line),
                WorkerMsg::LogEnded => {
                    self.log_stop = None;
                }
                WorkerMsg::SshConnectResult(outcome) => {
                    self.ssh_connecting = false;
                    match outcome {
                        ConnectOutcome::Connected { server_banner } => {
                            self.ssh_connected = true;
                            self.ssh_server_banner = Some(server_banner.clone());
                            self.ssh_auth_notice = None;
                            self.quick_secret_input.clear();
                            self.notify(format!("Conectado por SSH a {server_banner}."), false);
                            self.start_metrics_stream();
                            self.trigger_status_poll();
                            if self.show_terminal {
                                self.start_log_stream();
                            }
                        }
                        ConnectOutcome::NeedsHostKeyApproval(info) => {
                            self.ssh_connected = false;
                            self.status = ServerStatus::SshDisconnected;
                            self.pending_host_key = Some(info);
                            self.pending_host_key_from_test = false;
                        }
                        ConnectOutcome::AuthRequired(reason) => {
                            self.ssh_connected = false;
                            self.status = ServerStatus::SshAuthRequired;
                            self.ssh_auth_notice = Some(reason);
                        }
                        ConnectOutcome::Failed(err) => {
                            self.ssh_connected = false;
                            self.status = ServerStatus::SshDisconnected;
                            self.ssh_auth_notice = Some(err.clone());
                            self.notify(err, true);
                        }
                    }
                }
                WorkerMsg::SshTestResult {
                    ok,
                    message,
                    host_key_prompt,
                } => {
                    self.ssh_test_busy = false;
                    if let Some(info) = host_key_prompt {
                        self.pending_host_key = Some(info);
                        self.pending_host_key_from_test = true;
                    }
                    self.ssh_test_status = Some((ok, message));
                }
                WorkerMsg::MetricsSample(sample) => {
                    // Derive live status directly when container health is reported
                    if self.settings.server_mode == ServerMode::RemoteUbuntu
                        && self.ssh_connected
                        && self.busy_label.is_none()
                    {
                        if sample.is_container_running() {
                            if sample.container_health == "healthy"
                                || sample.container_health.is_empty()
                            {
                                self.status = ServerStatus::Online;
                            } else {
                                self.status = ServerStatus::Starting;
                            }
                        } else if sample.container_status == "stopped"
                            || sample.container_status == "exited"
                        {
                            self.status = ServerStatus::Offline;
                        }
                    }
                    self.metrics = Some(sample);
                }
                WorkerMsg::MetricsEnded(reason) => {
                    self.metrics_stop = None;
                    if let Some(err) = reason {
                        if self.ssh_connected
                            && !self
                                .ssh_manager
                                .as_ref()
                                .map(|m| m.is_connected())
                                .unwrap_or(false)
                        {
                            self.ssh_connected = false;
                            self.status = ServerStatus::SshDisconnected;
                            self.ssh_auth_notice = Some(format!("Conexión SSH interrumpida: {err}"));
                        }
                    }
                }
                WorkerMsg::BackupCreated(res) => {
                    self.busy_label = None;
                    match res {
                        Ok(summary) => {
                            self.push_log_line(format!("[Respaldo] {summary}"));
                            self.notify(summary, false);
                        }
                        Err(SudoExecError::PasswordRequired) => {
                            self.open_sudo_prompt(PendingSudoAction::BackupNow);
                        }
                        Err(SudoExecError::Failed(err)) => {
                            self.notify(format!("Error creando respaldo: {err}"), true);
                        }
                    }
                }
                WorkerMsg::BackupDownloaded(res) => {
                    self.busy_label = None;
                    match res {
                        Ok((filename, bytes)) => {
                            let size_kb = bytes.len() / 1024;
                            if let Some(dest) = rfd::FileDialog::new()
                                .set_file_name(&filename)
                                .add_filter("Base de datos SQLite", &["db"])
                                .save_file()
                            {
                                match fs::write(&dest, &bytes) {
                                    Ok(()) => self.notify(
                                        format!(
                                            "Respaldo guardado ({size_kb} KB) en {}",
                                            dest.display()
                                        ),
                                        false,
                                    ),
                                    Err(e) => self.notify(
                                        format!("No se pudo guardar el archivo: {e}"),
                                        true,
                                    ),
                                }
                            } else {
                                self.notify("Descarga cancelada por el usuario.", false);
                            }
                        }
                        Err(SudoExecError::PasswordRequired) => {
                            self.open_sudo_prompt(PendingSudoAction::DownloadBackup);
                        }
                        Err(SudoExecError::Failed(err)) => {
                            self.notify(format!("Error descargando respaldo: {err}"), true);
                        }
                    }
                }
                WorkerMsg::RebootDone(res) => {
                    self.busy_label = None;
                    match res {
                        Ok(()) => {
                            self.disconnect_ssh();
                            self.notify(
                                "Reinicio enviado a Ubuntu Server. Espera ~1 minuto y vuelve a conectar.",
                                false,
                            );
                        }
                        Err(SudoExecError::PasswordRequired) => {
                            self.open_sudo_prompt(PendingSudoAction::RebootServer);
                        }
                        Err(SudoExecError::Failed(err)) => {
                            self.notify(format!("No se pudo reiniciar Ubuntu: {err}"), true);
                        }
                    }
                }
            }
        }
    }

    fn connect_ssh(&mut self, trust_fp: Option<String>) {
        if self.ssh_connecting {
            return;
        }
        let Some(mgr) = self.ssh_manager.clone() else {
            self.notify("El motor SSH no pudo inicializarse.", true);
            return;
        };

        self.stop_metrics_stream();
        self.stop_log_stream();
        self.ssh_connecting = true;
        self.ssh_connected = false;
        self.status = ServerStatus::Connecting;
        self.ssh_auth_notice = None;

        let cfg = self.settings.ssh.clone();
        let creds = self.ssh_creds.clone();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let outcome = mgr.connect(&cfg, &creds, trust_fp.as_deref());
            let _ = tx.send(WorkerMsg::SshConnectResult(outcome));
            ctx.request_repaint();
        });
    }

    fn disconnect_ssh(&mut self) {
        self.stop_metrics_stream();
        self.stop_log_stream();
        if let Some(mgr) = &self.ssh_manager {
            mgr.disconnect();
        }
        self.ssh_connected = false;
        self.ssh_connecting = false;
        self.ssh_server_banner = None;
        self.metrics = None;
        if self.settings.server_mode == ServerMode::RemoteUbuntu {
            self.status = ServerStatus::SshDisconnected;
        }
    }

    fn start_metrics_stream(&mut self) {
        self.stop_metrics_stream();
        let Some(mgr) = self.ssh_manager.clone() else {
            return;
        };
        if !mgr.is_connected() {
            return;
        }

        let stop_flag = Arc::new(AtomicBool::new(false));
        self.metrics_stop = Some(stop_flag.clone());

        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        let (line_tx, line_rx) = mpsc::channel::<String>();
        let tx_parser = tx.clone();
        let ctx_parser = ctx.clone();

        thread::spawn(move || {
            let mut prev_cpu: Option<CpuSample> = None;
            while let Ok(line) = line_rx.recv() {
                if let Some(sample) = metrics::parse_metrics_line(&line, &mut prev_cpu) {
                    let _ = tx_parser.send(WorkerMsg::MetricsSample(sample));
                    ctx_parser.request_repaint();
                }
            }
        });

        thread::spawn(move || {
            let err_opt = mgr
                .exec_streaming(REMOTE_METRICS_SCRIPT, stop_flag, line_tx)
                .err();
            let _ = tx.send(WorkerMsg::MetricsEnded(err_opt));
            ctx.request_repaint();
        });
    }

    fn stop_metrics_stream(&mut self) {
        if let Some(flag) = self.metrics_stop.take() {
            flag.store(true, Ordering::Relaxed);
        }
    }

    fn trigger_status_poll(&mut self) {
        if self.ssh_connecting || self.poll_in_flight.swap(true, Ordering::Relaxed) {
            return;
        }
        self.last_status_poll = Instant::now();

        let backend = self.backend.clone();
        let dir = self.active_project_dir();
        let port = self.settings.app_port;
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();
        let flag = self.poll_in_flight.clone();

        thread::spawn(move || {
            let st = backend.status(&dir, port);
            flag.store(false, Ordering::Relaxed);
            let _ = tx.send(WorkerMsg::Status(st));
            ctx.request_repaint();
        });
    }

    fn trigger_net_status_check(&mut self) {
        if self.settings.server_mode != ServerMode::LocalDocker {
            return;
        }
        let port = self.settings.app_port;
        let domain = self.settings.app_domain.clone();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let firewall = system_net::check_firewall_port(port);
            let domain_st = system_net::check_domain_state(&domain);
            let _ = tx.send(WorkerMsg::NetStatus {
                firewall,
                domain: domain_st,
            });
            ctx.request_repaint();
        });
    }

    fn run_open_firewall(&mut self) {
        if self.busy_label.is_some() {
            return;
        }
        let port = self.settings.app_port;
        self.busy_label = Some("Abriendo puerto...".to_string());
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let res = system_net::open_firewall_port_elevated(port)
                .map(|_| format!("Puerto LAN {port} abierto en el Firewall de Windows."));
            let _ = tx.send(WorkerMsg::NetActionDone {
                label: "Firewall".to_string(),
                result: res,
            });
            ctx.request_repaint();
        });
    }

    fn run_apply_domain(&mut self) {
        if self.busy_label.is_some() {
            return;
        }
        let ip = self.settings.server_ip.clone();
        let domain = self.settings.app_domain.clone();
        self.busy_label = Some("Configurando dominio...".to_string());
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let res = system_net::apply_hosts_domain_elevated(&ip, &domain)
                .map(|mapped| format!("Dominio '{domain}' activado en esta PC ({mapped})."));
            let _ = tx.send(WorkerMsg::NetActionDone {
                label: "Dominio".to_string(),
                result: res,
            });
            ctx.request_repaint();
        });
    }

    fn run_action(&mut self, action_kind: &'static str, label: &'static str) {
        if self.busy_label.is_some() {
            return;
        }
        self.busy_label = Some(label.to_string());
        if action_kind == "stop" {
            self.stop_log_stream();
        }

        let backend = self.backend.clone();
        let dir = self.active_project_dir();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let result = match action_kind {
                "start" => backend.start(&dir),
                "stop" => backend.stop(&dir),
                "restart" => backend.restart(&dir),
                _ => Ok(()),
            };
            let _ = tx.send(WorkerMsg::ActionDone {
                label: label.to_string(),
                result,
            });
            ctx.request_repaint();
        });
    }

    fn run_remote_update(&mut self) {
        if self.busy_label.is_some() || !self.ssh_connected {
            return;
        }
        let Some(mgr) = self.ssh_manager.clone() else {
            return;
        };

        // Open terminal automatically so user sees live progress
        if !self.show_terminal {
            self.show_terminal = true;
            self.adjust_window_size();
        }
        self.stop_log_stream();
        self.push_log_line("--- Iniciando actualización remota desde GitHub ---".to_string());
        self.busy_label = Some("Actualizando aplicación...".to_string());

        let stop_flag = Arc::new(AtomicBool::new(false));
        self.log_stop = Some(stop_flag.clone());

        let cfg = self.settings.ssh.clone();
        let port = self.settings.app_port;
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        let (line_tx, line_rx) = mpsc::channel::<String>();
        let tx_fwd = tx.clone();
        let ctx_fwd = ctx.clone();
        thread::spawn(move || {
            while let Ok(line) = line_rx.recv() {
                let _ = tx_fwd.send(WorkerMsg::LogLine(line));
                ctx_fwd.request_repaint();
            }
        });

        thread::spawn(move || {
            let result =
                RemoteUbuntuBackend::update_app_streaming(&mgr, &cfg, port, stop_flag, line_tx);
            let _ = tx.send(WorkerMsg::LogEnded);
            let _ = tx.send(WorkerMsg::ActionDone {
                label: "Actualización".to_string(),
                result,
            });
            ctx.request_repaint();
        });
    }

    fn effective_sudo_password(&self) -> Option<String> {
        if !self.ssh_creds.sudo_password.is_empty() {
            Some(self.ssh_creds.sudo_password.clone())
        } else if !self.ssh_creds.password.is_empty() {
            Some(self.ssh_creds.password.clone())
        } else {
            None
        }
    }

    fn run_remote_backup(&mut self) {
        if self.busy_label.is_some() || !self.ssh_connected {
            return;
        }
        let Some(mgr) = self.ssh_manager.clone() else {
            return;
        };
        self.busy_label = Some("Creando respaldo SQLite...".to_string());
        let cfg = self.settings.ssh.clone();
        let sudo_pw = self.effective_sudo_password();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let res = RemoteUbuntuBackend::run_backup_now(&mgr, &cfg, sudo_pw.as_deref());
            let _ = tx.send(WorkerMsg::BackupCreated(res));
            ctx.request_repaint();
        });
    }

    fn run_download_backup(&mut self) {
        if self.busy_label.is_some() || !self.ssh_connected {
            return;
        }
        let Some(mgr) = self.ssh_manager.clone() else {
            return;
        };
        self.busy_label = Some("Descargando respaldo .db...".to_string());
        let cfg = self.settings.ssh.clone();
        let sudo_pw = self.effective_sudo_password();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let res = RemoteUbuntuBackend::download_latest_backup(&mgr, &cfg, sudo_pw.as_deref());
            let _ = tx.send(WorkerMsg::BackupDownloaded(res));
            ctx.request_repaint();
        });
    }

    fn run_remote_reboot(&mut self) {
        if self.busy_label.is_some() || !self.ssh_connected {
            return;
        }
        let Some(mgr) = self.ssh_manager.clone() else {
            return;
        };
        self.busy_label = Some("Reiniciando Ubuntu...".to_string());
        let sudo_pw = self.effective_sudo_password();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let res = RemoteUbuntuBackend::reboot_server(&mgr, sudo_pw.as_deref());
            let _ = tx.send(WorkerMsg::RebootDone(res));
            ctx.request_repaint();
        });
    }

    fn open_sudo_prompt(&mut self, action: PendingSudoAction) {
        self.pending_sudo_action = Some(action);
        self.sudo_input.clear();
        self.sudo_error = None;
    }

    fn execute_pending_sudo_action(&mut self, action: PendingSudoAction) {
        match action {
            PendingSudoAction::BackupNow => self.run_remote_backup(),
            PendingSudoAction::DownloadBackup => self.run_download_backup(),
            PendingSudoAction::RebootServer => self.run_remote_reboot(),
        }
    }

    fn start_log_stream(&mut self) {
        self.stop_log_stream();
        if self.settings.server_mode == ServerMode::RemoteUbuntu && !self.ssh_connected {
            self.push_log_line("[Aviso] Conéctate por SSH para ver los registros en vivo.".to_string());
            return;
        }

        let stop_flag = Arc::new(AtomicBool::new(false));
        self.log_stop = Some(stop_flag.clone());

        let backend = self.backend.clone();
        let dir = self.active_project_dir();
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        let (line_tx, line_rx) = mpsc::channel::<String>();
        let tx_forward = tx.clone();
        let ctx_forward = ctx.clone();

        thread::spawn(move || {
            while let Ok(line) = line_rx.recv() {
                let _ = tx_forward.send(WorkerMsg::LogLine(line));
                ctx_forward.request_repaint();
            }
        });

        thread::spawn(move || {
            if let Err(err) = backend.stream_logs(&dir, stop_flag, line_tx) {
                let _ = tx.send(WorkerMsg::LogLine(format!("[Aviso] {err}")));
            }
            let _ = tx.send(WorkerMsg::LogEnded);
            ctx.request_repaint();
        });
    }

    fn stop_log_stream(&mut self) {
        if let Some(flag) = self.log_stop.take() {
            flag.store(true, Ordering::Relaxed);
        }
    }

    fn toggle_terminal(&mut self) {
        self.show_terminal = !self.show_terminal;
        if self.show_terminal {
            self.start_log_stream();
        } else {
            self.stop_log_stream();
        }
        self.adjust_window_size();
    }

    fn open_settings_modal(&mut self) {
        self.draft = self.settings.clone();
        self.draft_port = self.settings.app_port.to_string();
        self.draft_session_days = self.settings.session_days.to_string();
        self.draft_ssh_port = self.settings.ssh.port.to_string();
        self.draft_ssh_password = self.ssh_creds.password.clone();
        self.draft_ssh_passphrase = self.ssh_creds.key_passphrase.clone();
        self.ssh_test_status = None;
        self.ssh_test_busy = false;
        self.show_settings = true;
    }

    fn run_test_ssh_connection(&mut self, trust_fp: Option<String>) {
        if self.ssh_test_busy {
            return;
        }
        let host = match network::validate_ip_or_host(&self.draft.ssh.host) {
            Ok(v) => v,
            Err(e) => {
                self.ssh_test_status = Some((false, e));
                return;
            }
        };
        let ssh_port = match network::validate_port(&self.draft_ssh_port) {
            Ok(v) => v,
            Err(e) => {
                self.ssh_test_status = Some((false, format!("Puerto SSH inválido: {e}")));
                return;
            }
        };
        let user = self.draft.ssh.username.trim().to_string();
        if user.is_empty() {
            self.ssh_test_status = Some((false, "Ingresa el usuario SSH.".to_string()));
            return;
        }

        let mut test_cfg = self.draft.ssh.clone();
        test_cfg.host = host;
        test_cfg.port = ssh_port;
        test_cfg.username = user;

        let creds = SshRuntimeCreds {
            password: self.draft_ssh_password.clone(),
            key_passphrase: self.draft_ssh_passphrase.clone(),
            sudo_password: String::new(),
        };

        self.ssh_test_busy = true;
        self.ssh_test_status = None;
        let tx = self.msg_tx.clone();
        let ctx = self.ctx.clone();

        thread::spawn(move || {
            let started = Instant::now();
            let result = match SshManager::new() {
                Ok(temp_mgr) => match temp_mgr.connect(&test_cfg, &creds, trust_fp.as_deref()) {
                    ConnectOutcome::Connected { server_banner } => {
                        let ms = started.elapsed().as_millis();
                        temp_mgr.disconnect();
                        WorkerMsg::SshTestResult {
                            ok: true,
                            message: format!("Conexión SSH exitosa con '{server_banner}' ({ms} ms)."),
                            host_key_prompt: None,
                        }
                    }
                    ConnectOutcome::NeedsHostKeyApproval(info) => WorkerMsg::SshTestResult {
                        ok: false,
                        message: "Confirma la huella del servidor para completar la prueba.".to_string(),
                        host_key_prompt: Some(info),
                    },
                    ConnectOutcome::AuthRequired(msg) | ConnectOutcome::Failed(msg) => {
                        WorkerMsg::SshTestResult {
                            ok: false,
                            message: msg,
                            host_key_prompt: None,
                        }
                    }
                },
                Err(e) => WorkerMsg::SshTestResult {
                    ok: false,
                    message: e,
                    host_key_prompt: None,
                },
            };
            let _ = tx.send(result);
            ctx.request_repaint();
        });
    }

    fn save_draft(&mut self, restart_after: bool) {
        let port = match network::validate_port(&self.draft_port) {
            Ok(v) => v,
            Err(e) => {
                self.notify(e, true);
                return;
            }
        };
        let domain = match system_net::validate_domain(&self.draft.app_domain) {
            Ok(v) => v,
            Err(e) => {
                self.notify(e, true);
                return;
            }
        };

        let mut next = self.draft.clone();
        next.app_port = port;
        next.app_domain = domain;

        match next.server_mode {
            ServerMode::LocalDocker => {
                let ip = match network::validate_ip_or_host(&self.draft.server_ip) {
                    Ok(v) => v,
                    Err(e) => {
                        self.notify(e, true);
                        return;
                    }
                };
                let days: u32 = match self.draft_session_days.trim().parse::<u32>() {
                    Ok(d) if (1..=365).contains(&d) => d,
                    _ => {
                        self.notify("La duración de sesión debe ser entre 1 y 365 días.", true);
                        return;
                    }
                };
                next.server_ip = ip;
                next.session_days = days;
            }
            ServerMode::RemoteUbuntu => {
                let ssh_host = match network::validate_ip_or_host(&self.draft.ssh.host) {
                    Ok(v) => v,
                    Err(_) => {
                        self.notify("Ingresa una IP o hostname válido para Ubuntu Server.", true);
                        return;
                    }
                };
                let ssh_port = match network::validate_port(&self.draft_ssh_port) {
                    Ok(v) => v,
                    Err(e) => {
                        self.notify(format!("Puerto SSH inválido: {e}"), true);
                        return;
                    }
                };
                let user = self.draft.ssh.username.trim().to_string();
                if user.is_empty() {
                    self.notify("El usuario SSH no puede estar vacío.", true);
                    return;
                }
                let app_dir = self.draft.ssh.remote_app_dir.trim().to_string();
                if app_dir.is_empty() || !app_dir.starts_with('/') {
                    self.notify("La carpeta remota debe ser una ruta absoluta (ej. /opt/farmacia-hlo).", true);
                    return;
                }
                let backup_dir = self.draft.ssh.remote_backup_dir.trim().to_string();
                if backup_dir.is_empty() || !backup_dir.starts_with('/') {
                    self.notify("La carpeta de respaldos debe ser una ruta absoluta (ej. /var/backups/farmacia-hlo).", true);
                    return;
                }
                next.ssh.host = ssh_host;
                next.ssh.port = ssh_port;
                next.ssh.username = user;
                next.ssh.key_path = self.draft.ssh.key_path.trim().to_string();
                next.ssh.remote_app_dir = app_dir;
                next.ssh.remote_backup_dir = backup_dir;
            }
        }

        if let Err(err) = next.save() {
            self.notify(err, true);
            return;
        }

        // Update in-memory secrets (never written to disk)
        self.ssh_creds.password = self.draft_ssh_password.clone();
        self.ssh_creds.key_passphrase = self.draft_ssh_passphrase.clone();

        let prev_mode = self.settings.server_mode;
        self.settings = next;
        self.show_settings = false;

        // Rebuild backend for the new mode/host
        self.disconnect_ssh();
        self.backend = Self::build_backend(&self.settings, &self.ssh_manager);
        self.adjust_window_size();

        match self.settings.server_mode {
            ServerMode::LocalDocker => {
                if restart_after && prev_mode == ServerMode::LocalDocker {
                    self.trigger_net_status_check();
                    self.run_action("restart", "Aplicando cambios");
                } else {
                    self.notify("Configuración guardada (Modo Local).", false);
                    self.trigger_status_poll();
                    self.trigger_net_status_check();
                }
            }
            ServerMode::RemoteUbuntu => {
                self.notify("Configuración SSH guardada. Conectando...", false);
                self.connect_ssh(None);
            }
        }
    }

    fn status_palette(&self) -> (Color32, Color32) {
        match self.status {
            ServerStatus::Online => (SUCCESS, SUCCESS_BG),
            ServerStatus::Starting | ServerStatus::Checking | ServerStatus::Connecting => {
                (WARNING, WARNING_BG)
            }
            ServerStatus::Offline
            | ServerStatus::DockerUnavailable
            | ServerStatus::SshDisconnected
            | ServerStatus::SshAuthRequired => (DANGER, DANGER_BG),
        }
    }

    fn render_resource_bar(ui: &mut egui::Ui, label: &str, right_text: &str, percent: f32) {
        let clamped = percent.clamp(0.0, 100.0);
        let fill = if clamped >= 85.0 {
            DANGER
        } else if clamped >= 70.0 {
            WARNING
        } else {
            PRIMARY
        };

        ui.horizontal(|ui| {
            ui.label(RichText::new(label).strong().size(13.0));
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                ui.label(
                    RichText::new(right_text)
                        .size(12.5)
                        .color(if clamped >= 85.0 {
                            DANGER
                        } else {
                            TEXT_SECONDARY
                        }),
                );
            });
        });

        let bar = egui::ProgressBar::new(clamped / 100.0)
            .fill(fill)
            .desired_height(9.0)
            .corner_radius(CornerRadius::same(5));
        ui.add(bar);
    }

    fn render_metrics_card(&mut self, ui: &mut egui::Ui) {
        theme::card_frame().show(ui, |ui| {
            ui.set_width(ui.available_width());

            ui.horizontal(|ui| {
                ui.label(RichText::new("Recursos del servidor").strong().size(14.5));
                help_docs::help_button(ui, HelpTopic::ServerMetrics, &mut self.open_help);
                ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                    let badge = if self.ssh_connected && self.metrics.is_some() {
                        ("● En vivo (1.5 s)", SUCCESS, SUCCESS_BG)
                    } else if self.ssh_connected {
                        ("● Esperando datos...", WARNING, WARNING_BG)
                    } else {
                        ("● Sin conexión SSH", TEXT_SECONDARY, BG_SUBTLE)
                    };
                    egui::Frame::new()
                        .fill(badge.2)
                        .stroke(Stroke::new(1.0_f32, badge.1.gamma_multiply(0.3)))
                        .corner_radius(CornerRadius::same(14))
                        .inner_margin(egui::Margin::symmetric(8, 2))
                        .show(ui, |ui| {
                            ui.label(RichText::new(badge.0).size(11.5).strong().color(badge.1));
                        });
                });
            });

            ui.add_space(8.0);

            if let Some(m) = &self.metrics {
                let cpu_right = format!(
                    "{:.0}%  ·  {} núcleos  ·  Carga {:.2}",
                    m.cpu_percent, m.cpu_cores, m.load_1m
                );
                Self::render_resource_bar(ui, "CPU", &cpu_right, m.cpu_percent);
                ui.add_space(6.0);

                let ram_pct = m.mem_percent();
                let ram_right = format!(
                    "{} / {} ({:.0}%)",
                    metrics::format_kb(m.mem_used_kb),
                    metrics::format_kb(m.mem_total_kb),
                    ram_pct
                );
                Self::render_resource_bar(ui, "Memoria RAM", &ram_right, ram_pct);
                ui.add_space(6.0);

                let disk_pct = m.disk_percent();
                let disk_right = if m.disk_total_kb > 0 {
                    format!(
                        "{} / {} ({:.0}%)",
                        metrics::format_kb(m.disk_used_kb),
                        metrics::format_kb(m.disk_total_kb),
                        disk_pct
                    )
                } else {
                    "Calculando...".to_string()
                };
                Self::render_resource_bar(ui, "Disco (/)", &disk_right, disk_pct);

                ui.add_space(8.0);
                ui.separator();
                ui.add_space(6.0);

                ui.horizontal_wrapped(|ui| {
                    let (c_fg, c_bg) = if m.is_container_running() {
                        (SUCCESS, SUCCESS_BG)
                    } else {
                        (DANGER, DANGER_BG)
                    };
                    Self::info_pill(
                        ui,
                        &format!("Contenedor: {}", m.container_display()),
                        c_fg,
                        c_bg,
                    );
                    Self::info_pill(
                        ui,
                        &format!("Encendido: {}", metrics::format_uptime(m.uptime_secs)),
                        TEXT_PRIMARY,
                        BG_SUBTLE,
                    );
                    if let Some(temp) = m.temp_celsius {
                        let (t_fg, t_bg) = if temp >= 85.0 {
                            (DANGER, DANGER_BG)
                        } else if temp >= 75.0 {
                            (WARNING, WARNING_BG)
                        } else {
                            (TEXT_PRIMARY, BG_SUBTLE)
                        };
                        Self::info_pill(ui, &format!("Temp: {temp:.1} °C"), t_fg, t_bg);
                    }
                });
            } else {
                let msg = if self.ssh_connected {
                    "Leyendo métricas iniciales del servidor Ubuntu..."
                } else {
                    "Conéctate por SSH para ver CPU, memoria RAM, disco y estado del contenedor en tiempo real."
                };
                ui.label(RichText::new(msg).size(12.5).color(TEXT_SECONDARY));
            }
        });
    }

    fn info_pill(ui: &mut egui::Ui, text: &str, fg: Color32, bg: Color32) {
        egui::Frame::new()
            .fill(bg)
            .stroke(Stroke::new(1.0_f32, BORDER))
            .corner_radius(CornerRadius::same(14))
            .inner_margin(egui::Margin::symmetric(9, 3))
            .show(ui, |ui| {
                ui.label(RichText::new(text).size(11.5).strong().color(fg));
            });
    }

    fn render_remote_maintenance_card(&mut self, ui: &mut egui::Ui) {
        theme::card_frame().show(ui, |ui| {
            ui.set_width(ui.available_width());

            ui.horizontal(|ui| {
                ui.label(RichText::new("Mantenimiento de Ubuntu Server").strong().size(14.5));
                help_docs::help_button(ui, HelpTopic::RemoteMaintenance, &mut self.open_help);
            });
            ui.add_space(8.0);

            let enabled = self.ssh_connected && self.busy_label.is_none();
            let col_w = ((ui.available_width() - 12.0) / 2.0).max(160.0);

            egui::Grid::new("remote_maintenance_grid")
                .num_columns(2)
                .spacing([12.0, 10.0])
                .show(ui, |ui| {
                    if ui
                        .add_enabled(
                            enabled,
                            theme::primary_button("Actualizar aplicación", PRIMARY)
                                .min_size(egui::vec2(col_w, 36.0)),
                        )
                        .on_hover_text(
                            "Respalda SQLite, descarga la última versión de GitHub y reconstruye Docker.",
                        )
                        .clicked()
                    {
                        self.run_remote_update();
                    }

                    if ui
                        .add_enabled(
                            enabled,
                            theme::secondary_button("Respaldo SQLite ahora")
                                .min_size(egui::vec2(col_w, 36.0)),
                        )
                        .on_hover_text("Ejecuta un respaldo seguro en caliente de la base de datos en Ubuntu.")
                        .clicked()
                    {
                        self.run_remote_backup();
                    }
                    ui.end_row();

                    if ui
                        .add_enabled(
                            enabled,
                            theme::secondary_button("Descargar último respaldo .db")
                                .min_size(egui::vec2(col_w, 36.0)),
                        )
                        .on_hover_text("Descarga la copia SQLite más reciente del servidor a esta PC.")
                        .clicked()
                    {
                        self.run_download_backup();
                    }

                    let reboot_btn = egui::Button::new(
                        RichText::new("Reiniciar servidor Ubuntu")
                            .color(DANGER)
                            .strong(),
                    )
                    .fill(DANGER_BG)
                    .stroke(Stroke::new(1.0_f32, DANGER.gamma_multiply(0.45)))
                    .corner_radius(CornerRadius::same(8))
                    .min_size(egui::vec2(col_w, 36.0));

                    if ui
                        .add_enabled(enabled, reboot_btn)
                        .on_hover_text("Reinicia el sistema operativo Ubuntu Server (pide doble confirmación).")
                        .clicked()
                    {
                        self.confirm_reboot = true;
                        self.confirm_reboot_ack = false;
                    }
                    ui.end_row();
                });

            if !self.ssh_connected {
                ui.add_space(4.0);
                ui.label(
                    RichText::new("Conéctate por SSH para habilitar las acciones de mantenimiento remoto.")
                        .size(11.5)
                        .color(TEXT_SECONDARY),
                );
            }
        });
    }

    fn render_local_network_card(&mut self, ui: &mut egui::Ui) {
        theme::card_frame().show(ui, |ui| {
            ui.set_width(ui.available_width());
            let is_busy = self.busy_label.is_some();
            let port = self.settings.app_port;
            let domain = self.settings.app_domain.clone();
            let current_ip = self.settings.server_ip.clone();

            // Row 1: Firewall LAN port
            ui.horizontal(|ui| {
                ui.label(RichText::new(format!("Puerto LAN (TCP {port})")).strong());
                help_docs::help_button(ui, HelpTopic::LanFirewall, &mut self.open_help);

                let (fw_txt, fw_color, fw_bg) = match self.firewall_state {
                    FirewallState::Open => ("● Abierto", SUCCESS, SUCCESS_BG),
                    FirewallState::Closed => ("● Cerrado", DANGER, DANGER_BG),
                    FirewallState::Checking => ("● Revisando...", WARNING, WARNING_BG),
                    FirewallState::Unknown => ("● Sin datos", TEXT_SECONDARY, BG_SUBTLE),
                };
                egui::Frame::new()
                    .fill(fw_bg)
                    .stroke(Stroke::new(1.0_f32, fw_color.gamma_multiply(0.3)))
                    .corner_radius(CornerRadius::same(14))
                    .inner_margin(egui::Margin::symmetric(8, 2))
                    .show(ui, |ui| {
                        ui.label(RichText::new(fw_txt).size(11.5).strong().color(fw_color));
                    });

                ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                    let btn_label = if self.firewall_state == FirewallState::Open {
                        "Reaplicar puerto"
                    } else {
                        "Abrir puerto LAN"
                    };
                    let btn = if self.firewall_state == FirewallState::Open {
                        theme::secondary_button(btn_label)
                    } else {
                        theme::primary_button(btn_label, PRIMARY)
                    };
                    if ui
                        .add_enabled(!is_busy, btn)
                        .on_hover_text("Crea la regla en el Firewall de Windows (pide permiso UAC).")
                        .clicked()
                    {
                        self.run_open_firewall();
                    }
                });
            });

            ui.add_space(6.0);
            ui.separator();
            ui.add_space(6.0);

            // Row 2: Local domain in Windows hosts file
            ui.horizontal(|ui| {
                ui.label(RichText::new(format!("Dominio ({domain})")).strong());
                help_docs::help_button(ui, HelpTopic::LocalDomainSetup, &mut self.open_help);

                let (dom_txt, dom_color, dom_bg, needs_update) = match &self.domain_state {
                    DomainState::Configured(mapped) if mapped == &current_ip => {
                        ("● Activo en esta PC", SUCCESS, SUCCESS_BG, false)
                    }
                    DomainState::Configured(_) => ("● IP distinta", WARNING, WARNING_BG, true),
                    DomainState::NotConfigured => ("● Sin configurar", DANGER, DANGER_BG, true),
                    DomainState::Checking => ("● Revisando...", WARNING, WARNING_BG, false),
                };
                egui::Frame::new()
                    .fill(dom_bg)
                    .stroke(Stroke::new(1.0_f32, dom_color.gamma_multiply(0.3)))
                    .corner_radius(CornerRadius::same(14))
                    .inner_margin(egui::Margin::symmetric(8, 2))
                    .show(ui, |ui| {
                        ui.label(RichText::new(dom_txt).size(11.5).strong().color(dom_color));
                    });

                ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                    let btn_label = if needs_update {
                        "Activar dominio"
                    } else {
                        "Actualizar dominio"
                    };
                    let btn = if needs_update {
                        theme::primary_button(btn_label, PRIMARY)
                    } else {
                        theme::secondary_button(btn_label)
                    };
                    if ui
                        .add_enabled(!is_busy, btn)
                        .on_hover_text("Registra el dominio en el archivo hosts de esta PC (pide permiso UAC).")
                        .clicked()
                    {
                        self.run_apply_domain();
                    }
                });
            });

            ui.add_space(4.0);
            ui.label(
                RichText::new("Nota: el dominio se activa en esta PC. Para teléfonos y otras PCs, usa la IP o regístralo en el router (DNS local).")
                    .size(11.5)
                    .color(TEXT_SECONDARY),
            );
        });
    }

    fn render_settings_modal(&mut self, ctx: &egui::Context) {
        if !self.show_settings {
            return;
        }
        let mut keep_open = true;

        egui::Window::new("Configuraciones del servidor")
            .collapsible(false)
            .resizable(false)
            .anchor(egui::Align2::CENTER_CENTER, egui::vec2(0.0, 0.0))
            .fixed_size(egui::vec2(530.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                egui::Grid::new("settings_mode_grid")
                    .num_columns(2)
                    .spacing([14.0, 10.0])
                    .show(ui, |ui| {
                        ui.horizontal(|ui| {
                            ui.label(RichText::new("Modo de servidor").strong());
                            help_docs::help_button(ui, HelpTopic::ServerMode, &mut self.open_help);
                        });
                        let mode_label = match self.draft.server_mode {
                            ServerMode::LocalDocker => "Local (Docker en esta PC)",
                            ServerMode::RemoteUbuntu => "Ubuntu Server (SSH)",
                        };
                        egui::ComboBox::from_id_salt("server_mode_combo")
                            .selected_text(mode_label)
                            .width(260.0)
                            .show_ui(ui, |ui| {
                                ui.selectable_value(
                                    &mut self.draft.server_mode,
                                    ServerMode::LocalDocker,
                                    "Local (Docker en esta PC)",
                                );
                                ui.selectable_value(
                                    &mut self.draft.server_mode,
                                    ServerMode::RemoteUbuntu,
                                    "Ubuntu Server (SSH)",
                                );
                            });
                        ui.end_row();
                    });

                ui.add_space(6.0);
                ui.separator();
                ui.add_space(8.0);

                match self.draft.server_mode {
                    ServerMode::LocalDocker => {
                        egui::Grid::new("settings_local_grid")
                            .num_columns(2)
                            .spacing([14.0, 10.0])
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    ui.label("IP del servidor");
                                    help_docs::help_button(ui, HelpTopic::ServerIp, &mut self.open_help);
                                });
                                ui.horizontal(|ui| {
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft.server_ip)
                                            .desired_width(185.0),
                                    );
                                    if ui.add(theme::secondary_button("Refrescar")).clicked() {
                                        match network::detect_lan_ip() {
                                            Ok(ip) => {
                                                self.draft.server_ip = ip.clone();
                                                self.notify(format!("IP detectada: {ip}"), false);
                                            }
                                            Err(err) => self.notify(err, true),
                                        }
                                    }
                                });
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Dominio local");
                                    help_docs::help_button(ui, HelpTopic::Domain, &mut self.open_help);
                                });
                                ui.add(
                                    egui::TextEdit::singleline(&mut self.draft.app_domain)
                                        .desired_width(260.0),
                                );
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Puerto web");
                                    help_docs::help_button(ui, HelpTopic::Port, &mut self.open_help);
                                });
                                ui.add(
                                    egui::TextEdit::singleline(&mut self.draft_port)
                                        .desired_width(90.0),
                                );
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Sesión (días)");
                                    help_docs::help_button(ui, HelpTopic::SessionDays, &mut self.open_help);
                                });
                                ui.add(
                                    egui::TextEdit::singleline(&mut self.draft_session_days)
                                        .desired_width(90.0),
                                );
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Cookies HTTPS");
                                    help_docs::help_button(ui, HelpTopic::CookieSecure, &mut self.open_help);
                                });
                                ui.checkbox(&mut self.draft.cookie_secure, "Solo conexiones HTTPS");
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Carpeta");
                                    help_docs::help_button(ui, HelpTopic::ProjectDir, &mut self.open_help);
                                });
                                ui.horizontal(|ui| {
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft.project_dir)
                                            .desired_width(205.0),
                                    );
                                    if ui.add(theme::secondary_button("Elegir...")).clicked() {
                                        if let Some(folder) = rfd::FileDialog::new()
                                            .set_directory(&self.draft.project_dir)
                                            .pick_folder()
                                        {
                                            self.draft.project_dir =
                                                folder.to_string_lossy().to_string();
                                        }
                                    }
                                });
                                ui.end_row();
                            });
                    }
                    ServerMode::RemoteUbuntu => {
                        egui::Grid::new("settings_ssh_grid")
                            .num_columns(2)
                            .spacing([14.0, 9.0])
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    ui.label("IP / Host Ubuntu");
                                    help_docs::help_button(ui, HelpTopic::SshHost, &mut self.open_help);
                                });
                                ui.horizontal(|ui| {
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft.ssh.host)
                                            .hint_text("192.168.100.50")
                                            .desired_width(185.0),
                                    );
                                    ui.label("Puerto");
                                    help_docs::help_button(ui, HelpTopic::SshPort, &mut self.open_help);
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft_ssh_port)
                                            .desired_width(52.0),
                                    );
                                });
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Usuario SSH");
                                    help_docs::help_button(ui, HelpTopic::SshUser, &mut self.open_help);
                                });
                                ui.add(
                                    egui::TextEdit::singleline(&mut self.draft.ssh.username)
                                        .hint_text("ubuntu")
                                        .desired_width(210.0),
                                );
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Autenticación");
                                    help_docs::help_button(ui, HelpTopic::SshAuth, &mut self.open_help);
                                });
                                ui.horizontal(|ui| {
                                    ui.radio_value(
                                        &mut self.draft.ssh.auth_method,
                                        SshAuthMethod::KeyFile,
                                        "Clave SSH (recomendado)",
                                    );
                                    ui.radio_value(
                                        &mut self.draft.ssh.auth_method,
                                        SshAuthMethod::Password,
                                        "Contraseña",
                                    );
                                });
                                ui.end_row();

                                if self.draft.ssh.auth_method == SshAuthMethod::KeyFile {
                                    ui.horizontal(|ui| {
                                        ui.label("Clave privada");
                                        help_docs::help_button(
                                            ui,
                                            HelpTopic::SshKeyPath,
                                            &mut self.open_help,
                                        );
                                    });
                                    ui.horizontal(|ui| {
                                        ui.add(
                                            egui::TextEdit::singleline(&mut self.draft.ssh.key_path)
                                                .hint_text("~/.ssh/id_ed25519")
                                                .desired_width(210.0),
                                        );
                                        if ui.add(theme::secondary_button("Elegir...")).clicked() {
                                            let mut dlg = rfd::FileDialog::new();
                                            if let Some(ssh_dir) = crate::config::default_ssh_dir() {
                                                dlg = dlg.set_directory(ssh_dir);
                                            }
                                            if let Some(file) = dlg.pick_file() {
                                                self.draft.ssh.key_path =
                                                    file.to_string_lossy().to_string();
                                            }
                                        }
                                    });
                                    ui.end_row();

                                    ui.label(
                                        RichText::new("Frase de paso (opc.)")
                                            .size(12.5)
                                            .color(TEXT_SECONDARY),
                                    );
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft_ssh_passphrase)
                                            .password(true)
                                            .hint_text("Solo si la llave está cifrada (en memoria)")
                                            .desired_width(260.0),
                                    );
                                    ui.end_row();
                                } else {
                                    ui.label("Contraseña SSH");
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft_ssh_password)
                                            .password(true)
                                            .hint_text("Solo en memoria (no se guarda en disco)")
                                            .desired_width(260.0),
                                    );
                                    ui.end_row();
                                }

                                ui.horizontal(|ui| {
                                    ui.label("Carpeta remota");
                                    help_docs::help_button(
                                        ui,
                                        HelpTopic::RemoteAppDir,
                                        &mut self.open_help,
                                    );
                                });
                                ui.add(
                                    egui::TextEdit::singleline(&mut self.draft.ssh.remote_app_dir)
                                        .desired_width(260.0),
                                );
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Carpeta respaldos");
                                    help_docs::help_button(
                                        ui,
                                        HelpTopic::RemoteBackupDir,
                                        &mut self.open_help,
                                    );
                                });
                                ui.add(
                                    egui::TextEdit::singleline(&mut self.draft.ssh.remote_backup_dir)
                                        .desired_width(260.0),
                                );
                                ui.end_row();

                                ui.horizontal(|ui| {
                                    ui.label("Dominio / Puerto web");
                                    help_docs::help_button(ui, HelpTopic::Domain, &mut self.open_help);
                                });
                                ui.horizontal(|ui| {
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft.app_domain)
                                            .desired_width(195.0),
                                    );
                                    ui.add(
                                        egui::TextEdit::singleline(&mut self.draft_port)
                                            .desired_width(55.0),
                                    );
                                });
                                ui.end_row();
                            });

                        ui.add_space(6.0);
                        ui.horizontal(|ui| {
                            let test_label = if self.ssh_test_busy {
                                "Probando conexión..."
                            } else {
                                "Probar conexión SSH"
                            };
                            if ui
                                .add_enabled(!self.ssh_test_busy, theme::secondary_button(test_label))
                                .clicked()
                            {
                                self.run_test_ssh_connection(None);
                            }
                            if let Some((ok, msg)) = &self.ssh_test_status {
                                let color = if *ok { SUCCESS } else { DANGER };
                                ui.label(RichText::new(msg).size(12.0).color(color));
                            }
                        });
                    }
                }

                ui.add_space(10.0);
                ui.separator();
                ui.add_space(8.0);

                ui.horizontal(|ui| {
                    let primary_lbl = match self.draft.server_mode {
                        ServerMode::LocalDocker => "Guardar y aplicar",
                        ServerMode::RemoteUbuntu => "Guardar y conectar",
                    };
                    if ui.add(theme::primary_button(primary_lbl, PRIMARY)).clicked() {
                        self.save_draft(true);
                    }
                    if self.draft.server_mode == ServerMode::LocalDocker
                        && ui.add(theme::secondary_button("Solo guardar")).clicked()
                    {
                        self.save_draft(false);
                    }
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if ui.add(theme::secondary_button("Cerrar")).clicked() {
                            self.show_settings = false;
                        }
                    });
                });
            });

        if !keep_open {
            self.show_settings = false;
        }
    }

    fn render_confirm_stop_modal(&mut self, ctx: &egui::Context) {
        if !self.confirm_stop {
            return;
        }
        let mut keep_open = true;

        egui::Window::new("Confirmar apagado")
            .collapsible(false)
            .resizable(false)
            .anchor(egui::Align2::CENTER_CENTER, egui::vec2(0.0, 0.0))
            .fixed_size(egui::vec2(390.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                ui.label("¿Seguro que deseas apagar el servicio de Farmacia HLO?");
                ui.label(
                    RichText::new("Los teléfonos y computadoras conectadas perderán acceso hasta que vuelvas a encenderlo. Los datos no se borran.")
                        .size(12.5)
                        .color(TEXT_SECONDARY),
                );
                ui.add_space(12.0);
                ui.horizontal(|ui| {
                    if ui.add(theme::primary_button("Sí, apagar", DANGER)).clicked() {
                        self.confirm_stop = false;
                        self.run_action("stop", "Apagando servidor");
                    }
                    if ui.add(theme::secondary_button("Cancelar")).clicked() {
                        self.confirm_stop = false;
                    }
                });
            });

        if !keep_open {
            self.confirm_stop = false;
        }
    }

    fn render_confirm_reboot_modal(&mut self, ctx: &egui::Context) {
        if !self.confirm_reboot {
            return;
        }
        let mut keep_open = true;

        egui::Window::new("Confirmar reinicio de Ubuntu Server")
            .collapsible(false)
            .resizable(false)
            .anchor(egui::Align2::CENTER_CENTER, egui::vec2(0.0, 0.0))
            .fixed_size(egui::vec2(430.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                theme::subtle_frame(DANGER_BG, DANGER.gamma_multiply(0.4)).show(ui, |ui| {
                    ui.label(
                        RichText::new(
                            "Esto reiniciará el sistema operativo completo del servidor Ubuntu, no solo la aplicación.",
                        )
                        .color(DANGER)
                        .strong()
                        .size(12.5),
                    );
                });
                ui.add_space(8.0);
                ui.checkbox(
                    &mut self.confirm_reboot_ack,
                    "Entiendo que todo el personal perderá acceso durante ~1 minuto.",
                );
                ui.add_space(12.0);
                ui.horizontal(|ui| {
                    if ui
                        .add_enabled(
                            self.confirm_reboot_ack,
                            theme::primary_button("Sí, reiniciar Ubuntu", DANGER),
                        )
                        .clicked()
                    {
                        self.confirm_reboot = false;
                        self.confirm_reboot_ack = false;
                        self.run_remote_reboot();
                    }
                    if ui.add(theme::secondary_button("Cancelar")).clicked() {
                        self.confirm_reboot = false;
                        self.confirm_reboot_ack = false;
                    }
                });
            });

        if !keep_open {
            self.confirm_reboot = false;
            self.confirm_reboot_ack = false;
        }
    }

    fn render_host_key_modal(&mut self, ctx: &egui::Context) {
        let Some(info) = self.pending_host_key.clone() else {
            return;
        };
        let mut keep_open = true;
        let is_changed = info.previous_fingerprint.is_some();
        let title = if is_changed {
            "Alerta: cambió la huella del servidor SSH"
        } else {
            "Confirmar servidor SSH nuevo"
        };

        egui::Window::new(title)
            .collapsible(false)
            .resizable(false)
            .anchor(egui::Align2::CENTER_CENTER, egui::vec2(0.0, 0.0))
            .fixed_size(egui::vec2(460.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                if is_changed {
                    theme::subtle_frame(DANGER_BG, DANGER.gamma_multiply(0.45)).show(ui, |ui| {
                        ui.label(
                            RichText::new(
                                "La huella digital de este servidor cambió respecto a la guardada. Acepta solo si reinstalaste Ubuntu Server.",
                            )
                            .color(DANGER)
                            .size(12.5),
                        );
                    });
                } else {
                    ui.label(format!(
                        "Es la primera vez que te conectas a {}. ¿Deseas confiar en este servidor?",
                        info.host_key_id
                    ));
                }

                ui.add_space(8.0);
                theme::subtle_frame(BG_SUBTLE, BORDER).show(ui, |ui| {
                    ui.label(RichText::new("Huella SHA-256 recibida:").size(11.5).color(TEXT_SECONDARY));
                    ui.label(RichText::new(&info.fingerprint).monospace().size(11.5));
                    if let Some(prev) = &info.previous_fingerprint {
                        ui.add_space(4.0);
                        ui.label(RichText::new("Huella anterior guardada:").size(11.5).color(TEXT_SECONDARY));
                        ui.label(RichText::new(prev).monospace().size(11.5).color(TEXT_SECONDARY));
                    }
                });

                ui.add_space(12.0);
                ui.horizontal(|ui| {
                    let btn_color = if is_changed { DANGER } else { PRIMARY };
                    let btn_txt = if is_changed {
                        "Actualizar huella y conectar"
                    } else {
                        "Confiar y conectar"
                    };
                    if ui.add(theme::primary_button(btn_txt, btn_color)).clicked() {
                        let from_test = self.pending_host_key_from_test;
                        self.pending_host_key = None;
                        self.draft
                            .ssh
                            .known_hosts
                            .insert(info.host_key_id.clone(), info.fingerprint.clone());
                        let _ = self
                            .settings
                            .save_known_host(&info.host_key_id, &info.fingerprint);
                        if from_test {
                            self.run_test_ssh_connection(Some(info.fingerprint));
                        } else {
                            self.connect_ssh(Some(info.fingerprint));
                        }
                    }
                    if ui.add(theme::secondary_button("Cancelar")).clicked() {
                        self.pending_host_key = None;
                    }
                });
            });

        if !keep_open {
            self.pending_host_key = None;
        }
    }

    fn render_sudo_prompt_modal(&mut self, ctx: &egui::Context) {
        let Some(action) = self.pending_sudo_action else {
            return;
        };
        let mut keep_open = true;

        egui::Window::new("Permiso de administrador en Ubuntu (sudo)")
            .collapsible(false)
            .resizable(false)
            .anchor(egui::Align2::CENTER_CENTER, egui::vec2(0.0, 0.0))
            .fixed_size(egui::vec2(410.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                ui.label(format!(
                    "Ubuntu solicita contraseña de administrador (sudo) para ejecutar: {}",
                    action.label()
                ));
                ui.label(
                    RichText::new("Solo se mantiene en memoria durante esta sesión; nunca se guarda en disco.")
                        .size(12.0)
                        .color(TEXT_SECONDARY),
                );
                ui.add_space(8.0);
                if let Some(err) = &self.sudo_error {
                    ui.label(RichText::new(err).color(DANGER).size(12.0));
                }
                let resp = ui.add(
                    egui::TextEdit::singleline(&mut self.sudo_input)
                        .password(true)
                        .hint_text("Contraseña del usuario en Ubuntu")
                        .desired_width(f32::INFINITY),
                );
                let submit = resp.lost_focus() && ui.input(|i| i.key_pressed(egui::Key::Enter));

                ui.add_space(10.0);
                ui.horizontal(|ui| {
                    if ui.add(theme::primary_button("Continuar", PRIMARY)).clicked() || submit {
                        if self.sudo_input.is_empty() {
                            self.sudo_error = Some("Escribe la contraseña para continuar.".to_string());
                        } else {
                            self.ssh_creds.sudo_password = self.sudo_input.clone();
                            self.sudo_input.clear();
                            self.sudo_error = None;
                            self.pending_sudo_action = None;
                            self.execute_pending_sudo_action(action);
                        }
                    }
                    if ui.add(theme::secondary_button("Cancelar")).clicked() {
                        self.pending_sudo_action = None;
                        self.sudo_input.clear();
                    }
                });
            });

        if !keep_open {
            self.pending_sudo_action = None;
            self.sudo_input.clear();
        }
    }
}

impl Drop for FarmaciaApp {
    fn drop(&mut self) {
        self.disconnect_ssh();
    }
}

impl eframe::App for FarmaciaApp {
    fn update(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        self.drain_messages();

        // Poll status periodically in Local mode or when SSH is disconnected
        let poll_interval = match self.settings.server_mode {
            ServerMode::LocalDocker => Duration::from_secs(4),
            ServerMode::RemoteUbuntu => {
                if self.ssh_connected {
                    Duration::from_secs(12)
                } else {
                    Duration::from_secs(6)
                }
            }
        };
        if self.last_status_poll.elapsed() >= poll_interval {
            self.trigger_status_poll();
        }

        // Expire non-error toast after 5s, error toast after 10s
        if let Some((_, is_err, ts)) = &self.toast {
            let max_age = if *is_err {
                Duration::from_secs(10)
            } else {
                Duration::from_secs(5)
            };
            if ts.elapsed() > max_age {
                self.toast = None;
            }
        }

        // Low-overhead repaint heartbeat (metrics channel triggers immediate repaint every 1.5s)
        let repaint_every = match self.settings.server_mode {
            ServerMode::LocalDocker => Duration::from_millis(500),
            ServerMode::RemoteUbuntu => Duration::from_secs(1),
        };
        ctx.request_repaint_after(repaint_every);

        egui::CentralPanel::default().show(ctx, |ui| {
            // Header
            ui.horizontal(|ui| {
                ui.vertical(|ui| {
                    ui.heading(RichText::new("Farmacia HLO — Servidor").strong());
                    let subtitle = match self.settings.server_mode {
                        ServerMode::LocalDocker => {
                            "Panel de control local del inventario".to_string()
                        }
                        ServerMode::RemoteUbuntu => {
                            if let Some(banner) = &self.ssh_server_banner {
                                format!(
                                    "Ubuntu Server (SSH) · {}@{} ({banner})",
                                    self.settings.ssh.username, self.settings.ssh.host
                                )
                            } else if !self.settings.ssh.host.trim().is_empty() {
                                format!(
                                    "Ubuntu Server (SSH) · {}@{}",
                                    self.settings.ssh.username, self.settings.ssh.host
                                )
                            } else {
                                "Ubuntu Server (SSH) · sin configurar".to_string()
                            }
                        }
                    };
                    ui.label(RichText::new(subtitle).size(12.5).color(TEXT_SECONDARY));
                });

                ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                    help_docs::help_button(ui, HelpTopic::ServerStatus, &mut self.open_help);
                    let (fg, bg) = self.status_palette();
                    let label = self
                        .busy_label
                        .as_deref()
                        .unwrap_or_else(|| self.status.label());
                    egui::Frame::new()
                        .fill(bg)
                        .stroke(Stroke::new(1.0_f32, fg.gamma_multiply(0.35)))
                        .corner_radius(CornerRadius::same(20))
                        .inner_margin(egui::Margin::symmetric(12, 5))
                        .show(ui, |ui| {
                            ui.label(RichText::new(format!("● {label}")).strong().color(fg));
                        });
                });
            });

            ui.add_space(10.0);

            // Toast notification banner
            if let Some((msg, is_err, _)) = self.toast.clone() {
                let (fg, bg) = if is_err {
                    (DANGER, DANGER_BG)
                } else {
                    (SUCCESS, SUCCESS_BG)
                };
                theme::subtle_frame(bg, fg.gamma_multiply(0.35)).show(ui, |ui| {
                    ui.horizontal(|ui| {
                        ui.label(RichText::new(msg).color(fg).size(13.0));
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            if ui.small_button("×").clicked() {
                                self.toast = None;
                            }
                        });
                    });
                });
                ui.add_space(8.0);
            }

            // Docker unavailable guidance (Local mode)
            if self.settings.server_mode == ServerMode::LocalDocker
                && self.status == ServerStatus::DockerUnavailable
            {
                theme::subtle_frame(WARNING_BG, WARNING.gamma_multiply(0.45)).show(ui, |ui| {
                    ui.label(
                        RichText::new(
                            "Docker Desktop está cerrado. Ábrelo desde el menú Inicio y espera unos segundos antes de encender el servidor.",
                        )
                        .color(Color32::from_rgb(146, 64, 14))
                        .size(13.0),
                    );
                });
                ui.add_space(8.0);
            }

            // Quick SSH connect banner when in RemoteUbuntu mode and not yet connected
            if self.settings.server_mode == ServerMode::RemoteUbuntu && !self.ssh_connected {
                theme::subtle_frame(PRIMARY_LIGHT, PRIMARY.gamma_multiply(0.35)).show(ui, |ui| {
                    ui.set_width(ui.available_width());
                    if !self.settings.ssh.is_configured() {
                        ui.horizontal(|ui| {
                            ui.label(
                                RichText::new("Falta configurar la IP y usuario del servidor Ubuntu.")
                                    .size(12.5)
                                    .color(TEXT_PRIMARY),
                            );
                            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                                if ui
                                    .add(theme::primary_button("Abrir Configuraciones", PRIMARY))
                                    .clicked()
                                {
                                    self.open_settings_modal();
                                }
                            });
                        });
                    } else {
                        if let Some(notice) = &self.ssh_auth_notice {
                            ui.label(RichText::new(notice).size(12.5).color(Color32::from_rgb(146, 64, 14)));
                            ui.add_space(4.0);
                        }
                        ui.horizontal(|ui| {
                            let needs_secret = self.settings.ssh.auth_method == SshAuthMethod::Password
                                || self.status == ServerStatus::SshAuthRequired;
                            let mut enter_pressed = false;
                            if needs_secret {
                                let hint = if self.settings.ssh.auth_method == SshAuthMethod::KeyFile {
                                    "Frase de paso o contraseña SSH (en memoria)"
                                } else {
                                    "Contraseña SSH (en memoria)"
                                };
                                let resp = ui.add(
                                    egui::TextEdit::singleline(&mut self.quick_secret_input)
                                        .password(true)
                                        .hint_text(hint)
                                        .desired_width(260.0),
                                );
                                enter_pressed =
                                    resp.lost_focus() && ui.input(|i| i.key_pressed(egui::Key::Enter));
                            } else {
                                ui.label(
                                    RichText::new(format!(
                                        "Listo para conectar a {}:{}",
                                        self.settings.ssh.host, self.settings.ssh.port
                                    ))
                                    .size(12.5),
                                );
                            }

                            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                                let lbl = if self.ssh_connecting {
                                    "Conectando..."
                                } else {
                                    "Conectar SSH"
                                };
                                if (ui
                                    .add_enabled(!self.ssh_connecting, theme::primary_button(lbl, PRIMARY))
                                    .clicked()
                                    || enter_pressed)
                                    && !self.ssh_connecting
                                {
                                    if !self.quick_secret_input.is_empty() {
                                        if self.settings.ssh.auth_method == SshAuthMethod::KeyFile {
                                            self.ssh_creds.key_passphrase =
                                                self.quick_secret_input.clone();
                                            self.ssh_creds.password = self.quick_secret_input.clone();
                                        } else {
                                            self.ssh_creds.password = self.quick_secret_input.clone();
                                        }
                                    }
                                    self.connect_ssh(None);
                                }
                            });
                        });
                    }
                });
                ui.add_space(8.0);
            }

            // Access URL card
            theme::card_frame().show(ui, |ui| {
                ui.set_width(ui.available_width());
                let ip_url = self.settings.ip_url();
                let domain_url = self.settings.domain_url();

                ui.horizontal(|ui| {
                    ui.vertical(|ui| {
                        let title = match self.settings.server_mode {
                            ServerMode::LocalDocker => "Dirección en la red local (Wi-Fi)",
                            ServerMode::RemoteUbuntu => "Acceso al sistema en Ubuntu Server",
                        };
                        ui.label(RichText::new(title).size(12.0).color(TEXT_SECONDARY));
                        ui.label(RichText::new(&ip_url).size(17.0).strong().color(PRIMARY));
                        ui.label(
                            RichText::new(format!("Dominio: {domain_url}"))
                                .size(12.0)
                                .color(TEXT_SECONDARY),
                        );
                    });

                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        let online = self.status == ServerStatus::Online;
                        if ui
                            .add_enabled(online, theme::primary_button("Abrir", PRIMARY))
                            .clicked()
                        {
                            if let Err(err) = open::that(&ip_url) {
                                self.notify(format!("No se pudo abrir el navegador: {err}"), true);
                            }
                        }
                        if ui.add(theme::secondary_button("Copiar")).clicked() {
                            ui.ctx().copy_text(ip_url.clone());
                            self.notify(format!("Dirección copiada: {ip_url}"), false);
                        }
                        if self.settings.server_mode == ServerMode::RemoteUbuntu && self.ssh_connected {
                            if ui
                                .add(theme::secondary_button("Desconectar"))
                                .on_hover_text("Cierra la sesión SSH con Ubuntu Server.")
                                .clicked()
                            {
                                self.disconnect_ssh();
                                self.notify("Sesión SSH cerrada.", false);
                            }
                        }
                    });
                });
            });

            ui.add_space(10.0);

            // Primary actions card
            theme::card_frame().show(ui, |ui| {
                ui.set_width(ui.available_width());
                let is_busy = self.busy_label.is_some();
                let control_ready = match self.settings.server_mode {
                    ServerMode::LocalDocker => true,
                    ServerMode::RemoteUbuntu => self.ssh_connected,
                };
                let can_start = control_ready
                    && !is_busy
                    && matches!(
                        self.status,
                        ServerStatus::Offline | ServerStatus::DockerUnavailable
                    );
                let can_stop = control_ready
                    && !is_busy
                    && matches!(self.status, ServerStatus::Online | ServerStatus::Starting);

                ui.horizontal_wrapped(|ui| {
                    if ui
                        .add_enabled(can_start, theme::primary_button("Encender", SUCCESS))
                        .on_hover_text("Inicia el servidor para que los dispositivos puedan entrar.")
                        .clicked()
                    {
                        self.run_action("start", "Encendiendo servidor");
                    }

                    if ui
                        .add_enabled(can_stop, theme::primary_button("Apagar", DANGER))
                        .on_hover_text("Detiene el servidor de forma segura sin borrar datos.")
                        .clicked()
                    {
                        self.confirm_stop = true;
                    }

                    let term_label = if self.show_terminal {
                        "Ocultar terminal"
                    } else {
                        "Mostrar terminal"
                    };
                    if ui
                        .add(theme::secondary_button(term_label))
                        .on_hover_text("Muestra u oculta los registros en vivo del servidor.")
                        .clicked()
                    {
                        self.toggle_terminal();
                    }

                    if ui
                        .add(theme::secondary_button("Configuraciones"))
                        .on_hover_text("Ajusta el modo de servidor (Local o SSH), IP, puerto y rutas.")
                        .clicked()
                    {
                        self.open_settings_modal();
                    }

                    help_docs::help_button(ui, HelpTopic::StartStop, &mut self.open_help);
                });
            });

            ui.add_space(10.0);

            // Mode-specific cards
            match self.settings.server_mode {
                ServerMode::LocalDocker => {
                    self.render_local_network_card(ui);
                }
                ServerMode::RemoteUbuntu => {
                    self.render_metrics_card(ui);
                    ui.add_space(10.0);
                    self.render_remote_maintenance_card(ui);
                }
            }

            // Collapsible integrated terminal/logs panel
            if self.show_terminal {
                ui.add_space(10.0);
                ui.horizontal(|ui| {
                    let term_title = match self.settings.server_mode {
                        ServerMode::LocalDocker => "Terminal de registros (Local)",
                        ServerMode::RemoteUbuntu => "Terminal de registros (Ubuntu SSH)",
                    };
                    ui.label(RichText::new(term_title).strong());
                    help_docs::help_button(ui, HelpTopic::Terminal, &mut self.open_help);
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if ui.add(theme::secondary_button("Limpiar")).clicked() {
                            self.log_lines.clear();
                        }
                        if ui.add(theme::secondary_button("Copiar")).clicked() {
                            let all = self.log_lines.iter().cloned().collect::<Vec<_>>().join("\n");
                            ui.ctx().copy_text(all);
                            self.notify("Registros copiados al portapapeles.", false);
                        }
                    });
                });
                ui.add_space(4.0);

                let remaining_h = (ui.available_height() - 6.0).max(140.0);
                egui::Frame::new()
                    .fill(BG_TERMINAL)
                    .corner_radius(CornerRadius::same(10))
                    .inner_margin(egui::Margin::same(10))
                    .show(ui, |ui| {
                        ui.set_min_height(remaining_h);
                        ui.set_width(ui.available_width());
                        egui::ScrollArea::vertical()
                            .max_height(remaining_h)
                            .stick_to_bottom(true)
                            .show(ui, |ui| {
                                if self.log_lines.is_empty() {
                                    ui.label(
                                        RichText::new("Esperando registros del servidor...")
                                            .monospace()
                                            .color(Color32::from_rgb(161, 161, 170)),
                                    );
                                } else {
                                    for line in &self.log_lines {
                                        ui.label(
                                            RichText::new(line)
                                                .monospace()
                                                .size(11.5)
                                                .color(FG_TERMINAL),
                                        );
                                    }
                                }
                            });
                    });
            }
        });

        self.render_settings_modal(ctx);
        self.render_confirm_stop_modal(ctx);
        self.render_confirm_reboot_modal(ctx);
        self.render_host_key_modal(ctx);
        self.render_sudo_prompt_modal(ctx);
        help_docs::render_help_modal(ctx, &mut self.open_help);
    }
}
