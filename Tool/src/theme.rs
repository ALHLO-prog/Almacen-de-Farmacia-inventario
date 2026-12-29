use eframe::egui::{self, Color32, CornerRadius, FontId, Margin, Stroke, TextStyle};

pub const BG_PAGE: Color32 = Color32::from_rgb(249, 250, 251); // #F9FAFB
pub const BG_CARD: Color32 = Color32::from_rgb(255, 255, 255); // #FFFFFF
pub const BG_SUBTLE: Color32 = Color32::from_rgb(243, 244, 246); // #F3F4F6
pub const BG_TERMINAL: Color32 = Color32::from_rgb(24, 24, 27); // #18181B
pub const FG_TERMINAL: Color32 = Color32::from_rgb(228, 228, 231); // #E4E4E7

pub const BORDER: Color32 = Color32::from_rgb(229, 231, 235); // #E5E7EB
pub const TEXT_PRIMARY: Color32 = Color32::from_rgb(17, 24, 39); // #111827
pub const TEXT_SECONDARY: Color32 = Color32::from_rgb(75, 85, 99); // #4B5563

pub const PRIMARY: Color32 = Color32::from_rgb(25, 118, 210); // #1976D2
pub const PRIMARY_LIGHT: Color32 = Color32::from_rgb(227, 242, 253); // #E3F2FD

pub const SUCCESS: Color32 = Color32::from_rgb(22, 163, 74); // #16A34A
pub const SUCCESS_BG: Color32 = Color32::from_rgb(220, 252, 231); // #DCFCE7

pub const DANGER: Color32 = Color32::from_rgb(220, 38, 38); // #DC2626
pub const DANGER_BG: Color32 = Color32::from_rgb(254, 226, 226); // #FEE2E2

pub const WARNING: Color32 = Color32::from_rgb(217, 119, 6); // #D97706
pub const WARNING_BG: Color32 = Color32::from_rgb(254, 243, 199); // #FEF3C7

pub fn apply_theme(ctx: &egui::Context) {
    let mut visuals = egui::Visuals::light();
    visuals.panel_fill = BG_PAGE;
    visuals.window_fill = BG_CARD;
    visuals.window_stroke = Stroke::new(1.0_f32, BORDER);
    visuals.window_corner_radius = CornerRadius::same(12);
    visuals.override_text_color = Some(TEXT_PRIMARY);
    visuals.selection.bg_fill = PRIMARY_LIGHT;
    visuals.selection.stroke = Stroke::new(1.0_f32, PRIMARY);

    visuals.widgets.noninteractive.bg_fill = BG_CARD;
    visuals.widgets.noninteractive.fg_stroke = Stroke::new(1.0_f32, TEXT_PRIMARY);
    visuals.widgets.noninteractive.bg_stroke = Stroke::new(1.0_f32, BORDER);
    visuals.widgets.noninteractive.corner_radius = CornerRadius::same(8);

    visuals.widgets.inactive.bg_fill = BG_SUBTLE;
    visuals.widgets.inactive.fg_stroke = Stroke::new(1.0_f32, TEXT_PRIMARY);
    visuals.widgets.inactive.bg_stroke = Stroke::new(1.0_f32, BORDER);
    visuals.widgets.inactive.corner_radius = CornerRadius::same(8);

    visuals.widgets.hovered.bg_fill = Color32::from_rgb(235, 238, 242);
    visuals.widgets.hovered.fg_stroke = Stroke::new(1.0_f32, TEXT_PRIMARY);
    visuals.widgets.hovered.bg_stroke = Stroke::new(1.0_f32, PRIMARY);
    visuals.widgets.hovered.corner_radius = CornerRadius::same(8);

    visuals.widgets.active.bg_fill = PRIMARY_LIGHT;
    visuals.widgets.active.fg_stroke = Stroke::new(1.0_f32, PRIMARY);
    visuals.widgets.active.bg_stroke = Stroke::new(1.0_f32, PRIMARY);
    visuals.widgets.active.corner_radius = CornerRadius::same(8);

    ctx.set_visuals(visuals);

    let mut style = (*ctx.style()).clone();
    style.spacing.item_spacing = egui::vec2(10.0, 10.0);
    style.spacing.button_padding = egui::vec2(14.0, 8.0);
    style.spacing.window_margin = Margin::same(16);
    style.text_styles.insert(TextStyle::Heading, FontId::proportional(20.0));
    style.text_styles.insert(TextStyle::Body, FontId::proportional(14.0));
    style.text_styles.insert(TextStyle::Button, FontId::proportional(14.0));
    style.text_styles.insert(TextStyle::Small, FontId::proportional(12.0));
    style.text_styles.insert(TextStyle::Monospace, FontId::monospace(12.0));
    ctx.set_style(style);
}

pub fn card_frame() -> egui::Frame {
    egui::Frame::new()
        .fill(BG_CARD)
        .stroke(Stroke::new(1.0_f32, BORDER))
        .corner_radius(CornerRadius::same(12))
        .inner_margin(Margin::same(16))
}

pub fn subtle_frame(bg: Color32, border: Color32) -> egui::Frame {
    egui::Frame::new()
        .fill(bg)
        .stroke(Stroke::new(1.0_f32, border))
        .corner_radius(CornerRadius::same(8))
        .inner_margin(Margin::symmetric(12, 8))
}

pub fn primary_button(text: &str, fill: Color32) -> egui::Button<'_> {
    egui::Button::new(egui::RichText::new(text).color(Color32::WHITE).strong())
        .fill(fill)
        .stroke(Stroke::NONE)
        .corner_radius(CornerRadius::same(8))
}

pub fn secondary_button(text: &str) -> egui::Button<'_> {
    egui::Button::new(egui::RichText::new(text).color(TEXT_PRIMARY))
        .fill(BG_CARD)
        .stroke(Stroke::new(1.0_f32, BORDER))
        .corner_radius(CornerRadius::same(8))
}
