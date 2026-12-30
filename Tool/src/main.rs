#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod app;
mod backend;
mod config;
mod help_docs;
mod metrics;
mod network;
mod ssh_client;
mod system_net;
mod theme;

use app::FarmaciaApp;

fn main() -> eframe::Result<()> {
    let options = eframe::NativeOptions {
        viewport: eframe::egui::ViewportBuilder::default()
            .with_title("Farmacia HLO — Control del Servidor")
            .with_inner_size([660.0, 560.0])
            .with_min_inner_size([560.0, 480.0]),
        ..Default::default()
    };

    eframe::run_native(
        "Farmacia HLO — Control del Servidor",
        options,
        Box::new(|cc| {
            theme::apply_theme(&cc.egui_ctx);
            Ok(Box::new(FarmaciaApp::new(cc.egui_ctx.clone())))
        }),
    )
}
