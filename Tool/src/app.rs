use std::collections::VecDeque;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::Arc;
use std::thread;
use std::time::{Duration, Instant};

use eframe::egui::{self, Color32, CornerRadius, RichText, Stroke};

use crate::backend::{LocalDockerBackend, ServerBackend, ServerStatus};
use crate::config::{AppSettings, ServerMode};
use crate::help_docs::{self, HelpTopic};
use crate::network;
use crate::system_net::{self, DomainState, FirewallState};
use crate::theme::{
    self, BG_TERMINAL, DANGER, DANGER_BG, FG_TERMINAL, PRIMARY, SUCCESS, SUCCESS_BG,
    TEXT_SECONDARY, WARNING, WARNING_BG,
};

const MAX_LOG_LINES: usize = 400;

enum WorkerMsg {
    Status(ServerStatus),
    NetStatus { firewall: FirewallState, domain: DomainState },
    ActionDone { label: String, result: Result<(), String> },
    NetActionDone { label: String, result: Result<String, String> },
    LogLine(String),
    LogEnded,
}

pub struct FarmaciaApp {
    ctx: egui::Context,
    backend: Arc<dyn ServerBackend>,
    settings: AppSettings,
    draft: AppSettings,
    draft_port: String,
    draft_session_days: String,

    status: ServerStatus,
    firewall_state: FirewallState,
    domain_state: DomainState,
    busy_label: Option<String>,
    toast: Option<(String, bool, Instant)>, // (message, is_error, created_at)

    show_terminal: bool,
    log_lines: VecDeque<String>,
    log_stop: Option<Arc<AtomicBool>>,

    show_settings: bool,
    confirm_stop: bool,
    open_help: Option<HelpTopic>,

    msg_tx: Sender<WorkerMsg>,
    msg_rx: Receiver<WorkerMsg>,
    last_status_poll: Instant,
    poll_in_flight: Arc<AtomicBool>,
}

impl FarmaciaApp {
    pub fn new(ctx: egui::Context) -> Self {
        let settings = AppSettings::load();
        let draft = settings.clone();
        let draft_port = settings.app_port.to_string();
        let draft_session_days = settings.session_days.to_string();
        let (msg_tx, msg_rx) = mpsc::channel();

        let mut app = Self {
            ctx,
            backend: Arc::new(LocalDockerBackend),
            settings,
            draft,
            draft_port,
            draft_session_days,
            status: ServerStatus::Checking,
            firewall_state: FirewallState::Checking,
            domain_state: DomainState::Checking,
            busy_label: None,
            toast: None,
            show_terminal: false,
            log_lines: VecDeque::with_capacity(MAX_LOG_LINES),
            log_stop: None,
            show_settings: false,
            confirm_stop: false,
            open_help: None,
            msg_tx,
            msg_rx,
            last_status_poll: Instant::now() - Duration::from_secs(10),
            poll_in_flight: Arc::new(AtomicBool::new(false)),
        };
        app.trigger_status_poll();
        app.trigger_net_status_check();
        app
    }

    fn notify(&mut self, msg: impl Into<String>, is_error: bool) {
        self.toast = Some((msg.into(), is_error, Instant::now()));
    }

    fn drain_messages(&mut self) {
        while let Ok(msg) = self.msg_rx.try_recv() {
            match msg {
                WorkerMsg::Status(st) => {
                    self.status = st;
                    self.poll_in_flight.store(false, Ordering::Relaxed);
                }
                WorkerMsg::NetStatus { firewall, domain } => {
                    self.firewall_state = firewall;
                    self.domain_state = domain;
                }
                WorkerMsg::NetActionDone { label, result } => {
                    self.busy_label = None;
                    match result {
                        Ok(msg) => {
                            self.notify(msg, false);
                        }
                        Err(err) => {
                            self.notify(format!("{label}: {err}"), true);
                        }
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
                WorkerMsg::LogLine(line) => {
                    if self.log_lines.len() >= MAX_LOG_LINES {
                        self.log_lines.pop_front();
                    }
                    self.log_lines.push_back(line);
                }
                WorkerMsg::LogEnded => {
                    self.log_stop = None;
                }
            }
        }
    }

    fn trigger_status_poll(&mut self) {
        if self.poll_in_flight.swap(true, Ordering::Relaxed) {
            return;
        }
        self.last_status_poll = Instant::now();

        let backend = self.backend.clone();
        let dir = self.settings.project_dir.clone();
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
        let dir = self.settings.project_dir.clone();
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

    fn start_log_stream(&mut self) {
        self.stop_log_stream();
        let stop_flag = Arc::new(AtomicBool::new(false));
        self.log_stop = Some(stop_flag.clone());

        let backend = self.backend.clone();
        let dir = self.settings.project_dir.clone();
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
            self.ctx.send_viewport_cmd(egui::ViewportCommand::InnerSize(egui::vec2(760.0, 690.0)));
        } else {
            self.stop_log_stream();
            self.ctx.send_viewport_cmd(egui::ViewportCommand::InnerSize(egui::vec2(620.0, 500.0)));
        }
    }

    fn open_settings_modal(&mut self) {
        self.draft = self.settings.clone();
        self.draft_port = self.settings.app_port.to_string();
        self.draft_session_days = self.settings.session_days.to_string();
        self.show_settings = true;
    }

    fn save_draft(&mut self, restart_after: bool) {
        let ip = match network::validate_ip_or_host(&self.draft.server_ip) {
            Ok(v) => v,
            Err(e) => {
                self.notify(e, true);
                return;
            }
        };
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
        let days: u32 = match self.draft_session_days.trim().parse::<u32>() {
            Ok(d) if d >= 1 && d <= 365 => d,
            _ => {
                self.notify("La duración de sesión debe ser entre 1 y 365 días.", true);
                return;
            }
        };

        let mut next = self.draft.clone();
        next.server_ip = ip;
        next.app_port = port;
        next.app_domain = domain;
        next.session_days = days;
        next.server_mode = ServerMode::LocalDocker;

        if let Err(err) = next.save() {
            self.notify(err, true);
            return;
        }

        self.settings = next;
        self.show_settings = false;

        if restart_after {
            self.trigger_net_status_check();
            self.run_action("restart", "Aplicando cambios");
        } else {
            self.notify("Configuración guardada en .env.", false);
            self.trigger_status_poll();
            self.trigger_net_status_check();
        }
    }

    fn status_palette(&self) -> (Color32, Color32) {
        match self.status {
            ServerStatus::Online => (SUCCESS, SUCCESS_BG),
            ServerStatus::Starting | ServerStatus::Checking => (WARNING, WARNING_BG),
            ServerStatus::Offline | ServerStatus::DockerUnavailable => (DANGER, DANGER_BG),
        }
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
            .fixed_size(egui::vec2(490.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                egui::Grid::new("settings_grid")
                    .num_columns(2)
                    .spacing([14.0, 12.0])
                    .show(ui, |ui| {
                        // Server IP + Refresh button
                        ui.horizontal(|ui| {
                            ui.label("IP del servidor");
                            help_docs::help_button(ui, HelpTopic::ServerIp, &mut self.open_help);
                        });
                        ui.horizontal(|ui| {
                            ui.add(
                                egui::TextEdit::singleline(&mut self.draft.server_ip)
                                    .desired_width(180.0),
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

                        // Local domain
                        ui.horizontal(|ui| {
                            ui.label("Dominio local");
                            help_docs::help_button(ui, HelpTopic::Domain, &mut self.open_help);
                        });
                        ui.add(
                            egui::TextEdit::singleline(&mut self.draft.app_domain)
                                .desired_width(250.0),
                        );
                        ui.end_row();

                        // Web port
                        ui.horizontal(|ui| {
                            ui.label("Puerto web");
                            help_docs::help_button(ui, HelpTopic::Port, &mut self.open_help);
                        });
                        ui.add(
                            egui::TextEdit::singleline(&mut self.draft_port)
                                .desired_width(90.0),
                        );
                        ui.end_row();

                        // Session duration (days)
                        ui.horizontal(|ui| {
                            ui.label("Sesión (días)");
                            help_docs::help_button(ui, HelpTopic::SessionDays, &mut self.open_help);
                        });
                        ui.add(
                            egui::TextEdit::singleline(&mut self.draft_session_days)
                                .desired_width(90.0),
                        );
                        ui.end_row();

                        // Secure cookies
                        ui.horizontal(|ui| {
                            ui.label("Cookies HTTPS");
                            help_docs::help_button(ui, HelpTopic::CookieSecure, &mut self.open_help);
                        });
                        ui.checkbox(&mut self.draft.cookie_secure, "Solo conexiones HTTPS");
                        ui.end_row();

                        // Project directory
                        ui.horizontal(|ui| {
                            ui.label("Carpeta");
                            help_docs::help_button(ui, HelpTopic::ProjectDir, &mut self.open_help);
                        });
                        ui.horizontal(|ui| {
                            ui.add(
                                egui::TextEdit::singleline(&mut self.draft.project_dir)
                                    .desired_width(190.0),
                            );
                            if ui.add(theme::secondary_button("Elegir...")).clicked() {
                                if let Some(folder) = rfd::FileDialog::new()
                                    .set_directory(&self.draft.project_dir)
                                    .pick_folder()
                                {
                                    self.draft.project_dir = folder.to_string_lossy().to_string();
                                }
                            }
                        });
                        ui.end_row();

                        // Server mode (prepared for future Ubuntu Server SSH)
                        ui.horizontal(|ui| {
                            ui.label("Modo");
                            help_docs::help_button(ui, HelpTopic::ServerMode, &mut self.open_help);
                        });
                        egui::ComboBox::from_id_salt("server_mode_combo")
                            .selected_text("Local (Docker en esta PC)")
                            .width(230.0)
                            .show_ui(ui, |ui| {
                                ui.selectable_value(
                                    &mut self.draft.server_mode,
                                    ServerMode::LocalDocker,
                                    "Local (Docker en esta PC)",
                                );
                                ui.add_enabled(
                                    false,
                                    egui::Button::new("Ubuntu Server (SSH) — próximamente"),
                                );
                            });
                        ui.end_row();
                    });

                ui.add_space(12.0);
                ui.separator();
                ui.add_space(8.0);

                ui.horizontal(|ui| {
                    if ui.add(theme::primary_button("Guardar y aplicar", PRIMARY)).clicked() {
                        self.save_draft(true);
                    }
                    if ui.add(theme::secondary_button("Solo guardar")).clicked() {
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
            .fixed_size(egui::vec2(380.0, 0.0))
            .open(&mut keep_open)
            .show(ctx, |ui| {
                ui.label("¿Seguro que deseas apagar el servidor?");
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
}

impl Drop for FarmaciaApp {
    fn drop(&mut self) {
        self.stop_log_stream();
    }
}

impl eframe::App for FarmaciaApp {
    fn update(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        self.drain_messages();

        // Poll server status periodically without blocking UI
        if self.last_status_poll.elapsed() >= Duration::from_secs(4) {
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

        // Keep light heartbeat repaint so status & logs stay live
        ctx.request_repaint_after(Duration::from_millis(500));

        egui::CentralPanel::default().show(ctx, |ui| {
            // Header
            ui.horizontal(|ui| {
                ui.vertical(|ui| {
                    ui.heading(RichText::new("Farmacia HLO — Servidor").strong());
                    ui.label(
                        RichText::new("Panel de control local del inventario")
                            .size(12.5)
                            .color(TEXT_SECONDARY),
                    );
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

            ui.add_space(12.0);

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

            // Docker unavailable guidance
            if self.status == ServerStatus::DockerUnavailable {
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

            // Access URL card
            theme::card_frame().show(ui, |ui| {
                ui.set_width(ui.available_width());
                let ip_url = self.settings.ip_url();
                let domain_url = self.settings.domain_url();

                ui.horizontal(|ui| {
                    ui.vertical(|ui| {
                        ui.label(
                            RichText::new("Dirección en la red local (Wi-Fi)")
                                .size(12.0)
                                .color(TEXT_SECONDARY),
                        );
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
                    });
                });
            });

            ui.add_space(12.0);

            // Primary actions card
            theme::card_frame().show(ui, |ui| {
                ui.set_width(ui.available_width());
                let is_busy = self.busy_label.is_some();
                let can_start = !is_busy
                    && matches!(
                        self.status,
                        ServerStatus::Offline | ServerStatus::DockerUnavailable
                    );
                let can_stop = !is_busy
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
                        .on_hover_text("Ajusta la IP, dominio local, puerto y sesión.")
                        .clicked()
                    {
                        self.open_settings_modal();
                    }

                    help_docs::help_button(ui, HelpTopic::StartStop, &mut self.open_help);
                });
            });

            ui.add_space(12.0);

            // LAN port & local domain one-click setup card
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
                        FirewallState::Unknown => ("● Sin datos", TEXT_SECONDARY, theme::BG_SUBTLE),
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
                        DomainState::Configured(mapped) => {
                            // Mapped to a different IP (e.g. Wi-Fi changed)
                            let _ = mapped;
                            ("● IP distinta", WARNING, WARNING_BG, true)
                        }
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

            // Collapsible integrated terminal/logs panel
            if self.show_terminal {
                ui.add_space(12.0);
                ui.horizontal(|ui| {
                    ui.label(RichText::new("Terminal de registros").strong());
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

                let remaining_h = (ui.available_height() - 6.0).max(160.0);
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
        help_docs::render_help_modal(ctx, &mut self.open_help);
    }
}
