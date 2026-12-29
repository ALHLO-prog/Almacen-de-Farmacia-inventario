#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod app;
mod backend;
mod config;
mod help_docs;
mod network;
mod system_net;
mod theme;

use app::FarmaciaApp;

fn main() -> eframe::Result<()> {
    let options = eframe::NativeOptions {
        viewport: eframe::egui::ViewportBuilder::default()
            .with_title("Farmacia HLO — Control del Servidor")
            .with_inner_size([620.0, 500.0])
            .with_min_inner_size([540.0, 460.0]),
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
