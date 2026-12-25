//! `apps`: which coding apps are installed, and how to install or update them.
//! Port of the Go `wj apps`. Orca's installer (a GitHub release download) is not ported: the app
//! hands that one to `wj.exe`.

use std::{
    path::{Path, PathBuf},
    process::{Command, Stdio},
};

pub struct App {
    pub id: &'static str,
    pub name: &'static str,
    pub command: &'static str,
    windows_script: &'static str,
    unix_script: &'static str,
    winget: &'static str,
    cask: &'static str,
}

const fn app(
    id: &'static str,
    name: &'static str,
    command: &'static str,
    windows_script: &'static str,
    unix_script: &'static str,
    winget: &'static str,
    cask: &'static str,
) -> App {
    App {
        id,
        name,
        command,
        windows_script,
        unix_script,
        winget,
        cask,
    }
}

pub const CATALOG: [App; 9] = [
    app(
        "claude",
        "Claude Code",
        "claude",
        "https://claude.ai/install.ps1",
        "https://claude.ai/install.sh",
        "",
        "",
    ),
    app(
        "codex",
        "Codex CLI",
        "codex",
        "https://chatgpt.com/codex/install.ps1",
        "https://chatgpt.com/codex/install.sh",
        "",
        "",
    ),
    app(
        "opencode",
        "OpenCode",
        "opencode",
        "",
        "https://opencode.ai/install",
        "SST.opencode",
        "",
    ),
    app(
        "cursor-agent",
        "Cursor CLI",
        "agent",
        "https://cursor.com/install?win32=true",
        "https://cursor.com/install",
        "",
        "",
    ),
    app(
        "cursor",
        "Cursor editor",
        "cursor",
        "",
        "",
        "Anysphere.Cursor",
        "cursor",
    ),
    app(
        "antigravity",
        "Antigravity CLI",
        "agy",
        "https://antigravity.google/cli/install.ps1",
        "https://antigravity.google/cli/install.sh",
        "",
        "",
    ),
    app(
        "antigravity-ide",
        "Antigravity IDE",
        "antigravity-ide",
        "",
        "",
        "Google.AntigravityIDE",
        "antigravity-ide",
    ),
    app("orca", "Orca", "orca", "", "", "", ""),
    app(
        "mitmproxy",
        "mitmproxy",
        "mitmdump",
        "",
        "",
        "mitmproxy.mitmproxy",
        "",
    ),
];

pub fn by_id(id: &str) -> Result<&'static App, String> {
    let id = if id == "agy" { "antigravity" } else { id };
    CATALOG
        .iter()
        .find(|a| a.id == id)
        .ok_or_else(|| format!("không có app {id:?}; xem tên app: wj apps list"))
}

#[derive(Debug, PartialEq)]
pub enum Plan {
    Script(String),
    Command(Vec<String>),
    /// A GitHub release download (repo, asset): planned here, installed by wj.exe.
    Release(String),
}

impl Plan {
    pub fn describe(&self) -> String {
        match self {
            Plan::Script(u) => u.clone(),
            Plan::Command(c) => c.join(" "),
            Plan::Release(r) => r.clone(),
        }
    }
}

fn s(v: &[&str]) -> Vec<String> {
    v.iter().map(|x| x.to_string()).collect()
}

pub fn plan(app: &App, platform: &str, update: bool) -> Result<Plan, String> {
    let action = if update { "upgrade" } else { "install" };
    if app.id == "orca" {
        let arm = std::env::consts::ARCH == "aarch64";
        let asset = match (platform, arm) {
            ("windows", _) => "orca-windows-setup.exe",
            ("macos", true) => "-arm64-mac.zip",
            ("macos", false) => "-mac.zip",
            (_, true) => "orca-linux-arm64.AppImage",
            _ => "orca-linux.AppImage",
        };
        return Ok(Plan::Release(format!("stablyai/orca / {asset}")));
    }
    if app.id == "mitmproxy" && platform != "windows" {
        match platform {
            "macos" => return Ok(Plan::Command(s(&["brew", action, "mitmproxy"]))),
            "linux" => return Ok(Plan::Command(s(&["uv", "tool", action, "mitmproxy"]))),
            _ => {}
        }
    }
    if platform == "windows" {
        if !app.windows_script.is_empty() {
            return Ok(Plan::Script(app.windows_script.into()));
        }
        if !app.winget.is_empty() {
            let mut c = s(&[
                "winget", action, "--id", app.winget, "--exact", "--source", "winget",
            ]);
            c.extend(s(&[
                "--accept-source-agreements",
                "--accept-package-agreements",
                "--disable-interactivity",
            ]));
            return Ok(Plan::Command(c));
        }
    }
    if platform == "macos" || platform == "linux" {
        if !app.unix_script.is_empty() {
            return Ok(Plan::Script(app.unix_script.into()));
        }
        if platform == "macos" && !app.cask.is_empty() {
            return Ok(Plan::Command(s(&["brew", action, "--cask", app.cask])));
        }
    }
    Err(format!(
        "{} chưa cài tự động được trên {platform}; tải từ trang của hãng (xem HUONG-DAN.md)",
        app.name
    ))
}

pub fn platform() -> &'static str {
    match std::env::consts::OS {
        "macos" => "macos",
        "windows" => "windows",
        _ => "linux",
    }
}

fn candidates(app: &App, home: &Path, platform: &str) -> Vec<PathBuf> {
    let name = if app.id == "orca" && platform == "linux" {
        "orca-ide"
    } else {
        app.command
    };
    let mut v = Vec::new();
    let dirs = [
        home.join(".local/bin"),
        home.join(".opencode/bin"),
        home.join(".agy/bin"),
        "/opt/homebrew/bin".into(),
        "/usr/local/bin".into(),
    ];
    for d in &dirs {
        if platform == "windows" {
            v.extend([".exe", ".cmd"].map(|e| d.join(format!("{name}{e}"))));
        } else {
            v.push(d.join(name));
        }
    }
    if platform == "windows" {
        let local = std::env::var_os("LOCALAPPDATA")
            .map_or_else(|| home.join("AppData/Local"), PathBuf::from);
        let extra: &[&str] = match app.id {
            "codex" => &["Programs/OpenAI/Codex/bin/codex.exe"],
            "antigravity" => &["agy/bin/agy.exe"],
            "cursor-agent" => &["cursor-agent/agent.cmd", "cursor-agent/agent.exe"],
            "cursor" => &["Programs/cursor/Cursor.exe"],
            "antigravity-ide" => &["Programs/Antigravity IDE/Antigravity IDE.exe"],
            "orca" => &["Programs/orca/Orca.exe"],
            _ => &[],
        };
        v.extend(extra.iter().map(|x| local.join(x)));
        if app.id == "mitmproxy" {
            let pf = std::env::var_os("ProgramFiles")
                .map_or_else(|| PathBuf::from(r"C:\Program Files"), PathBuf::from);
            v.push(pf.join("mitmproxy/bin/mitmdump.exe"));
        }
        v.push(local.join(format!("Microsoft/WinGet/Links/{name}.exe")));
        v.push(home.join(format!("AppData/Roaming/npm/{name}.cmd")));
    }
    if platform == "macos" {
        let bundle = match app.id {
            "cursor" => "Cursor",
            "antigravity-ide" => "Antigravity IDE",
            "orca" => "Orca",
            _ => "",
        };
        for d in [home.join("Applications"), "/Applications".into()] {
            if !bundle.is_empty() {
                v.push(d.join(format!("{bundle}.app/Contents/MacOS/{bundle}")));
            }
        }
    }
    v
}

fn in_path(name: &str) -> Option<PathBuf> {
    let exts: Vec<String> = if cfg!(windows) {
        std::env::var("PATHEXT")
            .unwrap_or(".EXE;.CMD;.BAT".into())
            .split(';')
            .map(str::to_lowercase)
            .collect()
    } else {
        vec![String::new()]
    };
    std::env::split_paths(&std::env::var_os("PATH")?)
        .flat_map(|d| exts.iter().map(move |e| d.join(format!("{name}{e}"))))
        .find(|p| p.is_file())
}

pub fn find(app: &App, home: &Path) -> Option<PathBuf> {
    let p = platform();
    let name = if app.id == "orca" && p == "linux" {
        "orca-ide"
    } else {
        app.command
    };
    in_path(name).or_else(|| candidates(app, home, p).into_iter().find(|c| c.is_file()))
}

/// "Ứng dụng trên máy" table, as `wj apps list` prints it.
pub fn list_text(home: &Path) -> String {
    let mut out = String::from("Ứng dụng trên máy (chỉ kiểm tra tại máy, không tải gì):\n");
    for (i, a) in CATALOG.iter().enumerate() {
        let state = find(a, home).map_or("chưa cài".to_string(), |p| {
            format!("đã cài: {}", p.display())
        });
        out += &format!("  {:>2}. {:<16} {:<17} {state}\n", i + 1, a.name, a.id);
    }
    out
}

/// Without a clean Claude routing environment an installer could pick up a gateway by accident.
fn is_routing_key(k: &str) -> bool {
    let k = k.to_ascii_uppercase();
    k.starts_with("ANTHROPIC_DEFAULT_")
        || k.starts_with("ANTHROPIC_CUSTOM_MODEL_")
        || k == "SETUP_GATEWAY_KEY"
        || [
            "ANTHROPIC_BASE_URL",
            "ANTHROPIC_AUTH_TOKEN",
            "ANTHROPIC_API_KEY",
            "ANTHROPIC_MODEL",
            "ANTHROPIC_SMALL_FAST_MODEL",
            "ANTHROPIC_CUSTOM_HEADERS",
            "ANTHROPIC_PROFILE",
            "ANTHROPIC_FEDERATION_RULE_ID",
            "ANTHROPIC_ORGANIZATION_ID",
            "CLAUDE_CODE_OAUTH_TOKEN",
            "CLAUDE_CODE_OAUTH_REFRESH_TOKEN",
            "CLAUDE_CODE_OAUTH_SCOPES",
            "CLAUDE_CODE_SUBAGENT_MODEL",
            "CLAUDE_CODE_SUBAGENT_MODEL_FORCE",
            "CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY",
            "CLAUDE_CODE_USE_BEDROCK",
            "CLAUDE_CODE_USE_VERTEX",
            "CLAUDE_CODE_USE_FOUNDRY",
            "CLAUDE_CODE_USE_MANTLE",
        ]
        .contains(&k.as_str())
}

pub(crate) fn run(mut c: Command) -> Result<String, String> {
    for (k, _) in std::env::vars() {
        if is_routing_key(&k) {
            c.env_remove(k);
        }
    }
    let name = format!("{:?}", c.get_program());
    let o = c
        .stdin(Stdio::null())
        .output()
        .map_err(|e| format!("{name}: {e}"))?;
    let text = format!(
        "{}{}",
        String::from_utf8_lossy(&o.stdout),
        String::from_utf8_lossy(&o.stderr)
    );
    if o.status.success() {
        Ok(text)
    } else {
        Err(format!("{name} failed: {}\n{text}", o.status))
    }
}

/// Run an install plan. A script is downloaded to a temp file first, then run by PowerShell or bash.
pub fn execute(app: &App, plan: &Plan) -> Result<String, String> {
    match plan {
        Plan::Release(_) => Err("Orca cài bằng wj.exe: chạy `wj apps install orca`".into()),
        Plan::Command(c) => run({
            let mut cmd = Command::new(&c[0]);
            cmd.args(&c[1..]);
            cmd
        }),
        Plan::Script(url) => {
            let ext = if cfg!(windows) { "ps1" } else { "sh" };
            let file =
                std::env::temp_dir().join(format!("wj-{}-{}.{ext}", app.id, std::process::id()));
            let mut dl = Command::new("curl");
            dl.args(["-fsSL", "--max-filesize", "4194304", "-o"])
                .arg(&file)
                .arg(url);
            run(dl)?;
            let mut cmd = if cfg!(windows) {
                let mut c = Command::new("powershell.exe");
                c.args(["-NoProfile", "-ExecutionPolicy", "Bypass", "-File"])
                    .arg(&file);
                c
            } else {
                let mut c = Command::new("bash");
                c.arg(&file);
                c
            };
            let result = run({
                cmd.stdin(Stdio::null());
                cmd
            });
            let _ = std::fs::remove_file(&file);
            result.map(|t| {
                format!(
                    "{t}Đã cài xong {}. Nếu gõ lệnh chưa thấy, mở terminal mới.\n",
                    app.name
                )
            })
        }
    }
}

/// `apps install|update NAMES [-dry-run]` as text. `names` is "all" or "a,b".
pub fn install_text(verb: &str, names: &str, dry: bool, home: &Path) -> Result<String, String> {
    let ids: Vec<&str> = if names == "all" {
        CATALOG.iter().map(|a| a.id).collect()
    } else {
        names
            .split(',')
            .map(str::trim)
            .filter(|x| !x.is_empty())
            .collect()
    };
    if ids.is_empty() {
        return Err("chưa chọn app nào".into());
    }
    let apps = ids
        .iter()
        .map(|i| by_id(i))
        .collect::<Result<Vec<_>, _>>()?;
    let (mut out, mut failed) = (String::new(), 0);
    for a in apps {
        let found = find(a, home);
        if let (Some(p), "install") = (&found, verb) {
            out += &format!(
                "SKIP {}: đã có sẵn ({}) - muốn lên bản mới dùng apps update\n",
                a.name,
                p.display()
            );
            continue;
        }
        match plan(a, platform(), verb == "update" && found.is_some()) {
            Ok(p) => {
                out += &format!("{verb} {}: {}\n", a.name, p.describe());
                if !dry {
                    match execute(a, &p) {
                        Ok(t) => out += &t,
                        Err(e) => {
                            out += &format!("LỖI {}: {e}\n", a.name);
                            failed += 1;
                        }
                    }
                }
            }
            Err(e) => {
                out += &format!("LỖI {}: {e}\n", a.name);
                failed += 1;
            }
        }
    }
    if dry {
        out += "Dry run: chỉ xem trước, không tải, không cài.\n";
    }
    if failed > 0 { Err(out) } else { Ok(out) }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn plans_follow_the_platform() {
        let claude = by_id("claude").unwrap();
        assert_eq!(
            plan(claude, "windows", false).unwrap(),
            Plan::Script("https://claude.ai/install.ps1".into())
        );
        assert_eq!(
            plan(claude, "linux", false).unwrap(),
            Plan::Script("https://claude.ai/install.sh".into())
        );
        let cursor = by_id("cursor").unwrap();
        assert!(
            matches!(plan(cursor, "windows", true).unwrap(), Plan::Command(c) if c[1] == "upgrade")
        );
        assert_eq!(
            plan(by_id("mitmproxy").unwrap(), "linux", false).unwrap(),
            Plan::Command(s(&["uv", "tool", "install", "mitmproxy"]))
        );
        assert!(
            plan(cursor, "linux", false).is_err(),
            "no installer for it there"
        );
    }

    #[test]
    fn agy_is_antigravity_and_unknown_names_are_refused() {
        assert_eq!(by_id("agy").unwrap().id, "antigravity");
        assert!(by_id("nope").is_err());
    }

    #[test]
    fn dry_run_changes_nothing_and_says_so() {
        let t = install_text("install", "nope", true, Path::new(".")).unwrap_err();
        assert!(t.contains("nope"));
        let t = install_text("update", "claude", true, Path::new("/no/such/home")).unwrap();
        assert!(t.contains("Dry run"));
    }

    #[test]
    fn routing_keys_are_removed_from_installers() {
        assert!(
            is_routing_key("anthropic_base_url")
                && is_routing_key("ANTHROPIC_DEFAULT_OPUS_MODEL")
                && !is_routing_key("PATH")
        );
    }
}
