//! wj app (egui): the only crate that draws. All behaviour lives in wj-core.
use eframe::egui;
use std::{
    fs,
    path::{Path, PathBuf},
    sync::{Arc, Mutex},
};
use wj_core::*;

/// A job that can fail still shows its text.
fn text_of(r: Result<String, String>) -> String {
    r.unwrap_or_else(|e| e)
}

// ───────────────────────── UI ─────────────────────────
// Layout: sidebar | page (header, scrolling content) | status bar.
// Every page is a header plus cards; a card is a titled section.

const ACCENT: egui::Color32 = egui::Color32::from_rgb(45, 129, 255);
const GREEN: egui::Color32 = egui::Color32::from_rgb(52, 199, 120);
const RED: egui::Color32 = egui::Color32::from_rgb(240, 100, 100);
const BG: egui::Color32 = egui::Color32::from_rgb(24, 26, 31);
const SIDEBAR: egui::Color32 = egui::Color32::from_rgb(18, 20, 24);
const CARD: egui::Color32 = egui::Color32::from_rgb(33, 36, 42);
const CONSOLE: egui::Color32 = egui::Color32::from_rgb(14, 15, 18);
const LINE: egui::Color32 = egui::Color32::from_rgb(50, 54, 62);
const PAGE_W: f32 = 820.0;
const GAP: f32 = 16.0;

fn dim(s: &str) -> egui::RichText {
    egui::RichText::new(s)
        .color(egui::Color32::from_gray(140))
        .size(13.0)
}

/// A titled section: title (+ optional hint) over its body.
fn card(ui: &mut egui::Ui, title: &str, hint: &str, add: impl FnOnce(&mut egui::Ui)) {
    egui::Frame::new()
        .fill(CARD)
        .corner_radius(10.0)
        .stroke(egui::Stroke::new(1.0_f32, LINE))
        .inner_margin(16.0)
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            ui.label(egui::RichText::new(title).strong().size(16.0));
            if !hint.is_empty() {
                ui.label(dim(hint));
            }
            ui.add_space(10.0);
            add(ui);
        });
    ui.add_space(GAP);
}

fn primary(ui: &mut egui::Ui, enabled: bool, text: &str) -> bool {
    let b = egui::Button::new(
        egui::RichText::new(text)
            .strong()
            .color(egui::Color32::WHITE),
    )
    .fill(if enabled { ACCENT } else { LINE })
    .min_size(egui::vec2(120.0, 34.0));
    ui.add_enabled(enabled, b).clicked()
}

fn secondary(ui: &mut egui::Ui, text: &str) -> bool {
    ui.add(egui::Button::new(text).min_size(egui::vec2(0.0, 34.0)))
        .clicked()
}

/// A label column + a field column; every form uses it so fields line up.
fn form(ui: &mut egui::Ui, id: &str, rows: impl FnOnce(&mut egui::Ui)) {
    egui::Grid::new(id)
        .num_columns(2)
        .spacing([14.0, 10.0])
        .min_col_width(110.0)
        .show(ui, rows);
}

/// A status dot drawn by hand, so it needs no font glyph.
fn dot(ui: &mut egui::Ui, ok: bool) {
    let (r, _) = ui.allocate_exact_size(egui::vec2(20.0, 20.0), egui::Sense::hover());
    let c = r.center();
    let p = ui.painter();
    if ok {
        p.circle_filled(c, 8.5, GREEN);
        let s = egui::Stroke::new(2.0_f32, egui::Color32::BLACK);
        p.line_segment([c + egui::vec2(-3.5, 0.0), c + egui::vec2(-1.0, 3.0)], s);
        p.line_segment([c + egui::vec2(-1.0, 3.0), c + egui::vec2(4.0, -3.0)], s);
    } else {
        p.circle_stroke(
            c,
            8.0,
            egui::Stroke::new(1.5_f32, egui::Color32::from_gray(110)),
        );
    }
}

/// One sidebar entry: left-aligned text, accent bar when selected.
fn nav_item(ui: &mut egui::Ui, on: bool, label: &str) -> bool {
    let (rect, resp) =
        ui.allocate_exact_size(egui::vec2(ui.available_width(), 38.0), egui::Sense::click());
    let p = ui.painter();
    if on || resp.hovered() {
        p.rect_filled(
            rect,
            8.0,
            if on {
                egui::Color32::from_rgb(38, 44, 56)
            } else {
                egui::Color32::from_rgb(28, 31, 37)
            },
        );
    }
    if on {
        p.rect_filled(
            egui::Rect::from_min_size(
                rect.left_top() + egui::vec2(0.0, 8.0),
                egui::vec2(3.0, 22.0),
            ),
            2.0,
            ACCENT,
        );
    }
    p.text(
        rect.left_center() + egui::vec2(16.0, 0.0),
        egui::Align2::LEFT_CENTER,
        label,
        egui::FontId::proportional(15.0),
        if on {
            egui::Color32::WHITE
        } else {
            egui::Color32::from_gray(180)
        },
    );
    resp.clicked()
}

/// egui's built-in font has no Vietnamese letters: borrow a system font that does.
fn setup_look(ctx: &egui::Context) {
    let mut fonts = egui::FontDefinitions::default();
    let dirs = [
        "C:/Windows/Fonts",
        "/usr/share/fonts/truetype/dejavu",
        "/System/Library/Fonts/Supplemental",
    ];
    let names = [
        "segoeui.ttf",
        "tahoma.ttf",
        "arial.ttf",
        "DejaVuSans.ttf",
        "Arial Unicode.ttf",
    ];
    'found: for d in dirs {
        for n in names {
            if let Ok(bytes) = fs::read(Path::new(d).join(n)) {
                fonts
                    .font_data
                    .insert("ui".into(), Arc::new(egui::FontData::from_owned(bytes)));
                let fam = &mut fonts.families;
                fam.entry(egui::FontFamily::Proportional)
                    .or_default()
                    .insert(0, "ui".into());
                fam.entry(egui::FontFamily::Monospace)
                    .or_default()
                    .push("ui".into());
                break 'found;
            }
        }
    }
    ctx.set_fonts(fonts);
    let mut v = egui::Visuals::dark();
    v.panel_fill = BG;
    v.selection.bg_fill = ACCENT;
    v.extreme_bg_color = CONSOLE;
    for w in [
        &mut v.widgets.noninteractive,
        &mut v.widgets.inactive,
        &mut v.widgets.hovered,
        &mut v.widgets.active,
    ] {
        w.corner_radius = 8.0.into();
    }
    v.widgets.inactive.bg_fill = egui::Color32::from_rgb(48, 52, 60);
    v.widgets.inactive.weak_bg_fill = egui::Color32::from_rgb(48, 52, 60);
    ctx.set_visuals(v);
    ctx.style_mut(|s| {
        s.spacing.item_spacing = egui::vec2(10.0, 8.0);
        s.spacing.button_padding = egui::vec2(14.0, 6.0);
        s.spacing.interact_size.y = 32.0;
        use egui::{FontId, TextStyle};
        s.text_styles
            .insert(TextStyle::Body, FontId::proportional(15.0));
        s.text_styles
            .insert(TextStyle::Button, FontId::proportional(15.0));
        s.text_styles
            .insert(TextStyle::Heading, FontId::proportional(26.0));
        s.text_styles
            .insert(TextStyle::Monospace, FontId::monospace(13.0));
    });
}

#[derive(PartialEq, Clone, Copy)]
enum Tab {
    Setup,
    Connect,
    Usage,
    Apps,
    More,
}

impl Tab {
    fn title(self) -> (&'static str, &'static str) {
        match self {
            Tab::Setup => (
                "Setup dự án",
                "Cài quy tắc cho agent (Claude, Codex, Antigravity) vào một project.",
            ),
            Tab::Connect => (
                "Kết nối",
                "Chọn gateway hoặc tài khoản mà Claude Code và Codex dùng.",
            ),
            Tab::Usage => ("Token", "Token đã dùng trên máy này, theo project."),
            Tab::Apps => ("Ứng dụng", "Cài và cập nhật Claude Code, Codex, OpenCode…"),
            Tab::More => ("Khác", "Kiểm tra cấu hình và đo token bằng proxy."),
        }
    }
}

type Shared<T> = Arc<Mutex<T>>;

struct App {
    tab: Tab,
    dir: String,
    stacks: Vec<(&'static str, bool)>,
    log: String,
    out: Arc<Mutex<String>>,
    busy: Arc<Mutex<bool>>,
    profiles: Shared<Vec<(String, String)>>,
    domain: String,
    profile: String,
    key: String,
    dry: bool,
    orca: bool,
    period: usize,
    app_names: String,
    loaded: Vec<Tab>,
}

const PERIODS: [(&str, &str); 4] = [
    ("24 giờ", "24h"),
    ("7 ngày", "168h"),
    ("30 ngày", "720h"),
    ("Tất cả", ""),
];

impl App {
    fn new() -> Self {
        let mut a = App {
            tab: Tab::Setup,
            dir: std::env::current_dir()
                .map(|p| p.display().to_string())
                .unwrap_or_default(),
            stacks: vec![],
            log: String::new(),
            out: Arc::default(),
            busy: Arc::default(),
            profiles: Arc::default(),
            domain: String::new(),
            profile: String::new(),
            key: String::new(),
            dry: true,
            orca: false,
            period: 0,
            app_names: "all".into(),
            loaded: vec![],
        };
        a.redetect();
        a
    }

    fn redetect(&mut self) {
        let found = detect(Path::new(&self.dir));
        self.stacks = STACKS.iter().map(|s| (s.0, found.contains(&s.0))).collect();
        self.orca = has_orca(Path::new(&self.dir));
    }

    fn chosen(&self) -> Vec<&'static str> {
        self.stacks.iter().filter(|s| s.1).map(|s| s.0).collect()
    }

    /// Run wj in the background; its output lands in the console card.
    fn wj(
        &self,
        ctx: &egui::Context,
        args: &[&str],
        stdin: Option<String>,
        then: Option<Shared<Vec<(String, String)>>>,
    ) {
        if *self.busy.lock().unwrap() {
            return;
        }
        *self.busy.lock().unwrap() = true;
        *self.out.lock().unwrap() = format!("$ wj {}\n…", args.join(" "));
        let (out, busy, ctx) = (self.out.clone(), self.busy.clone(), ctx.clone());
        let args: Vec<String> = args.iter().map(|s| s.to_string()).collect();
        std::thread::spawn(move || {
            let text = run_wj(&args, stdin);
            if let Some(p) = then {
                *p.lock().unwrap() = parse_profiles(&text);
            }
            *out.lock().unwrap() = text;
            *busy.lock().unwrap() = false;
            ctx.request_repaint();
        });
    }

    /// Run a wj-core job in the background; its text lands in the console card (no wj.exe).
    fn native(&self, ctx: &egui::Context, job: impl FnOnce(&Path) -> String + Send + 'static) {
        if *self.busy.lock().unwrap() {
            return;
        }
        *self.busy.lock().unwrap() = true;
        *self.out.lock().unwrap() = "…".into();
        let (out, busy, ctx) = (self.out.clone(), self.busy.clone(), ctx.clone());
        std::thread::spawn(move || {
            let home = std::env::var_os(if cfg!(windows) { "USERPROFILE" } else { "HOME" })
                .map(PathBuf::from)
                .unwrap_or_default();
            *out.lock().unwrap() = job(&home);
            *busy.lock().unwrap() = false;
            ctx.request_repaint();
        });
    }

    fn run_usage(&self, ctx: &egui::Context) {
        match PERIODS[self.period].1 {
            "" => self.wj(ctx, &["usage", "-all"], None, None),
            s => self.wj(ctx, &["usage", "-since", s], None, None),
        }
    }

    /// The console card: wj's last output. `fill` = use all the height left.
    fn console(&self, ui: &mut egui::Ui, title: &str, fill: bool) {
        let h = if fill {
            (ui.available_height() - 60.0).max(160.0)
        } else {
            200.0
        };
        egui::Frame::new()
            .fill(CONSOLE)
            .corner_radius(10.0)
            .stroke(egui::Stroke::new(1.0_f32, LINE))
            .inner_margin(14.0)
            .show(ui, |ui| {
                ui.set_width(ui.available_width());
                ui.horizontal(|ui| {
                    ui.label(egui::RichText::new(title).strong());
                    if *self.busy.lock().unwrap() {
                        ui.spinner();
                    }
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if ui.small_button("Sao chép").clicked() {
                            ui.ctx().copy_text(self.out.lock().unwrap().clone());
                        }
                    });
                });
                ui.add_space(6.0);
                egui::ScrollArea::both()
                    .id_salt(title)
                    .max_height(h)
                    .min_scrolled_height(h)
                    .auto_shrink([false, false])
                    .show(ui, |ui| {
                        let t = self.out.lock().unwrap();
                        if t.is_empty() {
                            ui.label(dim("Chưa có kết quả."));
                        } else {
                            ui.add(
                                egui::Label::new(egui::RichText::new(t.as_str()).monospace())
                                    .extend(),
                            );
                        }
                    });
            });
    }

    fn setup_ui(&mut self, ui: &mut egui::Ui) {
        card(
            ui,
            "Project",
            "Chọn thư mục. Stack được nhận tự động, bạn có thể bật hoặc tắt.",
            |ui| {
                let field_w = (ui.available_width() - 190.0).max(160.0);
                form(ui, "proj", |ui| {
                    ui.label("Thư mục");
                    ui.horizontal(|ui| {
                        let w = field_w - 100.0;
                        if ui
                            .add(egui::TextEdit::singleline(&mut self.dir).desired_width(w))
                            .changed()
                        {
                            self.redetect();
                        }
                        if secondary(ui, "Chọn…")
                            && let Some(p) = rfd::FileDialog::new().pick_folder()
                        {
                            self.dir = p.display().to_string();
                            self.redetect();
                        }
                    });
                    ui.end_row();
                    ui.label("Stack");
                    ui.horizontal_wrapped(|ui| {
                        for (id, on) in &mut self.stacks {
                            if ui.selectable_label(*on, *id).clicked() {
                                *on = !*on;
                            }
                        }
                    });
                    ui.end_row();
                    ui.label("Orca");
                    ui.add_enabled(
                        !has_orca(Path::new(&self.dir)),
                        egui::Checkbox::new(
                            &mut self.orca,
                            "Thêm orca-orchestrator: bảng task ngắn, mỗi task một tab Orca",
                        ),
                    );
                    ui.end_row();
                });
            },
        );
        let dir = PathBuf::from(&self.dir);
        if !dir.is_dir() {
            ui.colored_label(RED, "Đường dẫn này không phải thư mục.");
            return;
        }
        let list = steps(&dir, &self.chosen(), self.orca);
        let total = list.len();
        let pending = list.iter().filter(|s| !s.done(&dir)).count();
        let done = total - pending;
        card(
            ui,
            "Các bước",
            &format!("{done} trên {total} bước đã xong"),
            |ui| {
                ui.add(
                    egui::ProgressBar::new(done as f32 / total.max(1) as f32)
                        .fill(if pending == 0 { GREEN } else { ACCENT })
                        .desired_height(8.0),
                );
                ui.add_space(8.0);
                for s in &list {
                    let ok = s.done(&dir);
                    ui.horizontal(|ui| {
                        dot(ui, ok);
                        let t = s.label();
                        ui.label(if ok { dim(&t) } else { egui::RichText::new(t) });
                    });
                }
            },
        );
        ui.horizontal(|ui| {
            let text = if pending == 0 {
                "Đã đủ".to_string()
            } else {
                format!("Áp dụng {pending} việc")
            };
            if primary(ui, pending > 0, &text) {
                self.log = list
                    .iter()
                    .filter(|s| !s.done(&dir))
                    .map(|s| {
                        s.apply(&dir)
                            .map_or_else(|e| format!("LỖI {e}"), |_| format!("xong: {}", s.label()))
                    })
                    .chain(
                        old_calls(&dir)
                            .into_iter()
                            .map(|line| format!("CÒN gọi lệnh wj đã bỏ, cần sửa tay: {line}")),
                    )
                    .collect::<Vec<_>>()
                    .join("\n");
            }
            if pending == 0 {
                ui.label(dim(
                    "Project đã có đủ mọi thứ. Chạy lại cũng không ghi đè gì.",
                ));
            }
        });
        if !self.log.is_empty() {
            ui.add_space(GAP);
            egui::Frame::new()
                .fill(CONSOLE)
                .corner_radius(10.0)
                .inner_margin(14.0)
                .show(ui, |ui| {
                    ui.set_width(ui.available_width());
                    ui.monospace(&self.log);
                });
        }
    }

    fn connect_ui(&mut self, ui: &mut egui::Ui, ctx: &egui::Context) {
        card(
            ui,
            "Kết nối đã lưu",
            "Bấm Dùng để đổi sang kết nối đó.",
            |ui| {
                let list = self.profiles.lock().unwrap().clone();
                if list.is_empty() {
                    ui.label(dim("Chưa có kết nối nào được lưu."));
                }
                for (name, detail) in &list {
                    ui.horizontal(|ui| {
                        ui.label(egui::RichText::new(name).strong());
                        ui.label(dim(detail));
                        ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                            if secondary(ui, "Dùng") {
                                self.wj(ctx, &["-use-profile", name], None, None);
                            }
                        });
                    });
                }
                ui.add_space(6.0);
                ui.horizontal(|ui| {
                    if secondary(ui, "Tải lại danh sách") {
                        self.wj(ctx, &["-list-profiles"], None, Some(self.profiles.clone()));
                    }
                    if secondary(ui, "Lấy lại model") {
                        self.wj(ctx, &["models"], None, None);
                    }
                });
            },
        );
        card(
            ui,
            "Thêm gateway",
            "Cho Claude Code. Key đi qua stdin, không lộ trên dòng lệnh.",
            |ui| {
                let field_w = (ui.available_width() - 190.0).max(160.0);
                form(ui, "gw", |ui| {
                    ui.label("Domain");
                    ui.add(
                        egui::TextEdit::singleline(&mut self.domain)
                            .hint_text("ai.example.com")
                            .desired_width(field_w),
                    );
                    ui.end_row();
                    ui.label("Tên profile");
                    ui.add(
                        egui::TextEdit::singleline(&mut self.profile)
                            .hint_text("adnx")
                            .desired_width(field_w),
                    );
                    ui.end_row();
                    ui.label("API key");
                    ui.add(
                        egui::TextEdit::singleline(&mut self.key)
                            .password(true)
                            .desired_width(field_w),
                    );
                    ui.end_row();
                });
                ui.add_space(4.0);
                ui.checkbox(
                    &mut self.dry,
                    "Chỉ xem trước (không ghi file, không gọi mạng)",
                );
                ui.add_space(6.0);
                let ready = !self.domain.trim().is_empty()
                    && !self.profile.trim().is_empty()
                    && !self.key.is_empty();
                if primary(ui, ready, "Kết nối") {
                    let (d, p) = (
                        self.domain.trim().to_string(),
                        self.profile.trim().to_string(),
                    );
                    let mut args = vec![
                        "auth",
                        "-auth",
                        "gateway",
                        "-only",
                        "claude",
                        "-base-url",
                        &d,
                        "-profile",
                        &p,
                        "-key-stdin",
                    ];
                    if self.dry {
                        args.push("-dry-run");
                    }
                    self.wj(ctx, &args, Some(self.key.clone()), None);
                }
            },
        );
        self.console(ui, "Kết quả", false);
    }

    fn usage_ui(&mut self, ui: &mut egui::Ui, ctx: &egui::Context) {
        ui.horizontal(|ui| {
            for (i, (label, _)) in PERIODS.iter().enumerate() {
                if ui.selectable_label(self.period == i, *label).clicked() {
                    self.period = i;
                    self.run_usage(ctx);
                }
            }
            ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                if secondary(ui, "Làm mới") {
                    self.run_usage(ctx);
                }
            });
        });
        ui.add_space(GAP - 4.0);
        self.console(ui, "Token theo project", true);
    }

    fn apps_ui(&mut self, ui: &mut egui::Ui, ctx: &egui::Context) {
        card(
            ui,
            "Chọn ứng dụng",
            "Tên cách nhau dấu phẩy (claude,codex), hoặc all.",
            |ui| {
                ui.add(
                    egui::TextEdit::singleline(&mut self.app_names)
                        .hint_text("all")
                        .desired_width((ui.available_width() - 8.0).max(160.0)),
                );
                ui.add_space(6.0);
                let names = self.app_names.trim().to_string();
                ui.horizontal(|ui| {
                    if secondary(ui, "Xem danh sách") {
                        self.native(ctx, wj_core::apps::list_text);
                    }
                    let has = !names.is_empty();
                    ui.add_enabled_ui(has, |ui| {
                        if secondary(ui, "Xem trước cập nhật") {
                            let n = names.clone();
                            self.native(ctx, move |h| {
                                text_of(wj_core::apps::install_text("update", &n, true, h))
                            });
                        }
                        if secondary(ui, "Cài") {
                            let n = names.clone();
                            self.native(ctx, move |h| {
                                text_of(wj_core::apps::install_text("install", &n, false, h))
                            });
                        }
                        if secondary(ui, "Cập nhật") {
                            let n = names.clone();
                            self.native(ctx, move |h| {
                                text_of(wj_core::apps::install_text("update", &n, false, h))
                            });
                        }
                    });
                });
            },
        );
        self.console(ui, "Ứng dụng trên máy", true);
    }

    fn more_ui(&mut self, ui: &mut egui::Ui, ctx: &egui::Context) {
        let items: [(&str, &str, &str, &[&str]); 5] = [
            (
                "So cấu hình agent",
                "Claude, Codex… có khớp nhau không (chỉ đọc).",
                "Chạy",
                &["check"],
            ),
            (
                "Proxy: trạng thái",
                "mitmproxy đo token cho app khác.",
                "Xem",
                &["proxy", "status"],
            ),
            (
                "Proxy: cài đặt",
                "Cài mitmproxy và tạo chứng chỉ (một lần).",
                "Cài",
                &["proxy", "setup"],
            ),
            (
                "Claude gọi thẳng gateway",
                "Bỏ proxy đo token.",
                "Bật",
                &["direct"],
            ),
            (
                "Phiên bản wj",
                "Phiên bản wj.exe đang dùng.",
                "Xem",
                &["version"],
            ),
        ];
        card(ui, "Công cụ", "", |ui| {
            for (i, (name, desc, btn, args)) in items.iter().enumerate() {
                if i > 0 {
                    ui.separator();
                }
                ui.horizontal(|ui| {
                    ui.vertical(|ui| {
                        ui.label(egui::RichText::new(*name).strong());
                        ui.label(dim(desc));
                    });
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if secondary(ui, btn) {
                            if args == &["check"] {
                                *self.out.lock().unwrap() = wj_core::check::run_here(); // native: no wj.exe
                            } else {
                                self.wj(ctx, args, None, None);
                            }
                        }
                    });
                });
            }
        });
        ui.label(dim("Cập nhật wj, overlay token, proxy run: chạy trong terminal (wj update, wj overlay, wj proxy run claude)."));
        ui.add_space(GAP);
        self.console(ui, "Kết quả", false);
    }
}

impl eframe::App for App {
    fn update(&mut self, ctx: &egui::Context, _: &mut eframe::Frame) {
        egui::SidePanel::left("nav")
            .exact_width(200.0)
            .resizable(false)
            .frame(egui::Frame::new().fill(SIDEBAR).inner_margin(14.0))
            .show(ctx, |ui| {
                ui.add_space(6.0);
                ui.label(egui::RichText::new("wj").size(30.0).strong().color(ACCENT));
                ui.label(dim("setup gateway"));
                ui.add_space(18.0);
                for (t, l) in [
                    (Tab::Setup, "Setup dự án"),
                    (Tab::Connect, "Kết nối"),
                    (Tab::Usage, "Token"),
                    (Tab::Apps, "Ứng dụng"),
                    (Tab::More, "Khác"),
                ] {
                    if nav_item(ui, self.tab == t, l) {
                        self.tab = t;
                    }
                }
                ui.with_layout(egui::Layout::bottom_up(egui::Align::LEFT), |ui| {
                    ui.label(dim(concat!("wj-app ", env!("CARGO_PKG_VERSION"))));
                });
            });

        egui::TopBottomPanel::bottom("status")
            .exact_height(30.0)
            .frame(
                egui::Frame::new()
                    .fill(SIDEBAR)
                    .inner_margin(egui::Margin::symmetric(16, 6)),
            )
            .show(ctx, |ui| {
                ui.horizontal(|ui| {
                    if *self.busy.lock().unwrap() {
                        ui.spinner();
                        ui.label(dim("Đang chạy wj…"));
                    } else {
                        ui.label(dim("Sẵn sàng"));
                    }
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        ui.label(dim(&format!("wj: {}", wj_path().display())));
                    });
                });
            });

        // First visit to a tab loads what it shows.
        if !self.loaded.contains(&self.tab) {
            self.loaded.push(self.tab);
            match self.tab {
                Tab::Connect => {
                    self.wj(ctx, &["-list-profiles"], None, Some(self.profiles.clone()))
                }
                Tab::Usage => self.run_usage(ctx),
                Tab::Apps => self.native(ctx, wj_core::apps::list_text),
                _ => {}
            }
        }

        egui::CentralPanel::default()
            .frame(
                egui::Frame::new()
                    .fill(BG)
                    .inner_margin(egui::Margin::symmetric(28, 22)),
            )
            .show(ctx, |ui| {
                let (title, sub) = self.tab.title();
                ui.label(egui::RichText::new(title).size(26.0).strong());
                ui.label(dim(sub));
                ui.add_space(14.0);
                ui.separator();
                ui.add_space(14.0);
                let page_w = (ui.available_width() - 20.0).min(PAGE_W);
                egui::ScrollArea::vertical()
                    .auto_shrink([false, false])
                    .show(ui, |ui| {
                        ui.set_width(page_w);
                        match self.tab {
                            Tab::Setup => self.setup_ui(ui),
                            Tab::Connect => self.connect_ui(ui, ctx),
                            Tab::Usage => self.usage_ui(ui, ctx),
                            Tab::Apps => self.apps_ui(ui, ctx),
                            Tab::More => self.more_ui(ui, ctx),
                        }
                    });
            });
    }
}

fn main() -> eframe::Result {
    eframe::run_native(
        "wj",
        eframe::NativeOptions {
            viewport: egui::ViewportBuilder::default()
                .with_inner_size([900.0, 620.0])
                .with_min_inner_size([640.0, 480.0]),
            ..Default::default()
        },
        Box::new(|cc| {
            setup_look(&cc.egui_ctx);
            Ok(Box::new(App::new()))
        }),
    )
}
