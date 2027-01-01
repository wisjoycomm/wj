//! `check`: do the installed coding agents agree? Read-only port of the Go `wj check`.
//! It reports names and gateway host names, never values: configs can hold keys.

use serde_json::Value;
use std::{
    collections::BTreeMap,
    fs,
    path::{Path, PathBuf},
};

struct Agent {
    name: &'static str,
    apps: &'static [&'static str],
    instructions: Option<PathBuf>,
    skill_dirs: Vec<PathBuf>,
    mcp: Vec<(PathBuf, &'static str)>,
    connection: String,
}

pub struct AgentRow {
    pub name: &'static str,
    pub installed: bool,
    pub connection: String,
    /// None: this agent has no user-level instructions file.
    pub instructions: Option<bool>,
    pub mcp: Vec<String>,
    pub skills: Vec<String>,
    pub unreadable: Vec<PathBuf>,
}

pub struct Report {
    pub rows: Vec<AgentRow>,
    pub profiles: Vec<String>,
    pub drift: Vec<String>,
}

/// JSON, JSONC (comments, trailing commas) or TOML; a missing file is an empty document.
fn read_config(path: &Path) -> Result<Value, ()> {
    let Ok(text) = fs::read_to_string(path) else {
        return if path.exists() {
            Err(())
        } else {
            Ok(Value::Object(Default::default()))
        };
    };
    if path
        .extension()
        .is_some_and(|e| e.eq_ignore_ascii_case("toml"))
    {
        let t: toml::Value = text.parse().map_err(|_| ())?;
        return serde_json::to_value(t).map_err(|_| ());
    }
    serde_json::from_str(&strip_jsonc(&text)).map_err(|_| ())
}

/// Remove `//` and `/* */` comments and trailing commas, leaving strings alone.
pub fn strip_jsonc(s: &str) -> String {
    let c: Vec<char> = s.chars().collect();
    let (mut out, mut i, mut in_str) = (String::new(), 0, false);
    while i < c.len() {
        let ch = c[i];
        if in_str {
            out.push(ch);
            if ch == '\\' && i + 1 < c.len() {
                out.push(c[i + 1]);
                i += 1;
            } else if ch == '"' {
                in_str = false;
            }
        } else if ch == '"' {
            in_str = true;
            out.push(ch);
        } else if ch == '/' && c.get(i + 1) == Some(&'/') {
            while i < c.len() && c[i] != '\n' {
                i += 1;
            }
            continue;
        } else if ch == '/' && c.get(i + 1) == Some(&'*') {
            i += 2;
            while i + 1 < c.len() && !(c[i] == '*' && c[i + 1] == '/') {
                i += 1;
            }
            i += 2;
            continue;
        } else if ch == '}' || ch == ']' {
            let kept = out.trim_end().len();
            if out[..kept].ends_with(',') {
                out.remove(kept - 1);
            }
            out.push(ch);
        } else {
            out.push(ch);
        }
        i += 1;
    }
    out
}

/// Only the host: a URL can embed a user name and password.
fn host_of(raw: &str) -> String {
    let rest = raw.split_once("://").map_or(raw, |(_, r)| r);
    let auth = rest.split(['/', '?', '#']).next().unwrap_or("");
    let host = auth.rsplit('@').next().unwrap_or("");
    let host = host
        .rsplit_once(':')
        .filter(|(_, p)| p.chars().all(|c| c.is_ascii_digit()))
        .map_or(host, |(h, _)| h);
    if host.is_empty() {
        "(địa chỉ lạ)".into()
    } else {
        host.to_string()
    }
}

fn str_at<'a>(v: &'a Value, path: &[&str]) -> &'a str {
    path.iter()
        .try_fold(v, |v, k| v.get(k))
        .and_then(Value::as_str)
        .unwrap_or("")
}

fn env_dir(name: &str) -> Option<PathBuf> {
    std::env::var_os(name)
        .filter(|v| !v.is_empty())
        .map(PathBuf::from)
}

fn claude_connection(claude: &Path) -> String {
    match read_config(&claude.join("settings.json")) {
        Err(()) => "không đọc được".into(),
        Ok(d) => match str_at(&d, &["env", "ANTHROPIC_BASE_URL"]) {
            "" => "đăng nhập".into(),
            b => format!("gateway {}", host_of(b)),
        },
    }
}

fn codex_dir(home: &Path) -> PathBuf {
    env_dir("CODEX_HOME").unwrap_or_else(|| home.join(".codex"))
}

fn codex_connection(home: &Path) -> String {
    match read_config(&codex_dir(home).join("config.toml")) {
        Err(()) => "không đọc được".into(),
        Ok(d) => match str_at(&d, &["model_provider"]) {
            "" => "đăng nhập".into(),
            id => match str_at(&d, &["model_providers", id, "base_url"]) {
                "" => format!("provider {id}"),
                b => format!("gateway {}", host_of(b)),
            },
        },
    }
}

fn opencode_connection(dir: &Path) -> String {
    let mut hosts = Vec::<String>::new();
    for n in ["opencode.json", "opencode.jsonc"] {
        let Ok(d) = read_config(&dir.join(n)) else {
            return "không đọc được".into();
        };
        for p in d
            .get("provider")
            .and_then(Value::as_object)
            .into_iter()
            .flat_map(|m| m.values())
        {
            let b = str_at(p, &["options", "baseURL"]);
            if !b.is_empty() && !hosts.contains(&host_of(b)) {
                hosts.push(host_of(b));
            }
        }
    }
    hosts.sort();
    if hosts.is_empty() {
        "đăng nhập".into()
    } else {
        format!("gateway {}", hosts.join(", "))
    }
}

fn agents(home: &Path) -> Vec<Agent> {
    let (codex, gemini, shared) = (
        codex_dir(home),
        home.join(".gemini"),
        home.join(".agents/skills"),
    );
    let oc = env_dir("XDG_CONFIG_HOME")
        .unwrap_or_else(|| home.join(".config"))
        .join("opencode");
    let moved = env_dir("CLAUDE_CONFIG_DIR");
    let claude_state = moved.as_deref().unwrap_or(home).join(".claude.json");
    let claude = moved.unwrap_or_else(|| home.join(".claude"));
    let mcp3 = |n: &str| gemini.join(n).join("mcp_config.json");
    vec![
        Agent {
            name: "Claude",
            apps: &["claude"],
            instructions: Some(claude.join("CLAUDE.md")),
            skill_dirs: vec![claude.join("skills")],
            mcp: vec![(claude_state, "mcpServers")],
            connection: claude_connection(&claude),
        },
        Agent {
            name: "Codex",
            apps: &["codex"],
            instructions: Some(codex.join("AGENTS.md")),
            skill_dirs: vec![shared.clone(), codex.join("skills")],
            mcp: vec![(codex.join("config.toml"), "mcp_servers")],
            connection: codex_connection(home),
        },
        Agent {
            name: "Antigravity",
            apps: &["antigravity", "antigravity-ide"],
            instructions: Some(gemini.join("GEMINI.md")),
            skill_dirs: ["config", "antigravity", "antigravity-cli"]
                .map(|d| gemini.join(d).join("skills"))
                .into(),
            mcp: vec![
                (mcp3("config"), "mcpServers"),
                (mcp3("antigravity"), "mcpServers"),
                (mcp3("antigravity-cli"), "mcpServers"),
            ],
            connection: "trong app".into(),
        },
        Agent {
            name: "Cursor",
            apps: &["cursor-agent", "cursor"],
            instructions: None,
            skill_dirs: vec![shared.clone(), home.join(".cursor/skills")],
            mcp: vec![(home.join(".cursor/mcp.json"), "mcpServers")],
            connection: "trong app".into(),
        },
        Agent {
            name: "OpenCode",
            apps: &["opencode"],
            instructions: Some(oc.join("AGENTS.md")),
            skill_dirs: vec![oc.join("skills"), home.join(".claude/skills"), shared],
            mcp: vec![
                (oc.join("opencode.json"), "mcp"),
                (oc.join("opencode.jsonc"), "mcp"),
            ],
            connection: opencode_connection(&oc),
        },
    ]
}

/// Folders holding a SKILL.md; hidden folders are skipped.
pub(crate) fn skill_names(dir: &Path) -> Vec<String> {
    fs::read_dir(dir)
        .into_iter()
        .flatten()
        .flatten()
        .filter(|e| {
            !e.file_name().to_string_lossy().starts_with('.') && e.path().join("SKILL.md").is_file()
        })
        .map(|e| e.file_name().to_string_lossy().into_owned())
        .collect()
}

fn read_agent(a: Agent, installed: &dyn Fn(&str) -> bool) -> AgentRow {
    let (mut mcp, mut skills, mut unreadable) =
        (Vec::<String>::new(), Vec::<String>::new(), vec![]);
    for d in &a.skill_dirs {
        for n in skill_names(d) {
            if !skills.contains(&n) {
                skills.push(n);
            }
        }
    }
    for (path, key) in &a.mcp {
        match read_config(path) {
            Err(()) => unreadable.push(path.clone()),
            Ok(doc) => {
                for n in doc
                    .get(key)
                    .and_then(Value::as_object)
                    .into_iter()
                    .flat_map(|m| m.keys())
                {
                    if !mcp.contains(n) {
                        mcp.push(n.clone());
                    }
                }
            }
        }
    }
    mcp.sort();
    skills.sort();
    AgentRow {
        name: a.name,
        installed: a.apps.iter().any(|id| installed(id)),
        connection: a.connection,
        instructions: a.instructions.map(|p| p.exists()),
        mcp,
        skills,
        unreadable,
    }
}

/// What some installed agents have and others lack. Agents not installed are left out.
fn drift(rows: &[AgentRow]) -> Vec<String> {
    let active: Vec<&AgentRow> = rows.iter().filter(|r| r.installed).collect();
    let mut lines = Vec::new();
    let mut compare = |label: &str, get: fn(&AgentRow) -> &Vec<String>| {
        let mut owners: BTreeMap<&str, Vec<&str>> = BTreeMap::new();
        for r in &active {
            for n in get(r) {
                owners.entry(n).or_default().push(r.name);
            }
        }
        for (n, have) in owners {
            let missing: Vec<&str> = active
                .iter()
                .map(|r| r.name)
                .filter(|x| !have.contains(x))
                .collect();
            if !missing.is_empty() {
                lines.push(format!(
                    "{label} {n}: có ở {}; thiếu ở {}",
                    have.join(", "),
                    missing.join(", ")
                ));
            }
        }
    };
    compare("MCP", |r| &r.mcp);
    compare("Skill", |r| &r.skills);
    let have: Vec<&str> = active
        .iter()
        .filter(|r| r.instructions == Some(true))
        .map(|r| r.name)
        .collect();
    let lack: Vec<&str> = active
        .iter()
        .filter(|r| r.instructions == Some(false))
        .map(|r| r.name)
        .collect();
    if !lack.is_empty() && !have.is_empty() {
        lines.push(format!(
            "Chỉ dẫn chung: có ở {}; thiếu ở {}",
            have.join(", "),
            lack.join(", ")
        ));
    } else if !lack.is_empty() {
        lines.push(format!(
            "Chỉ dẫn chung: chưa agent nào có ({})",
            lack.join(", ")
        ));
    }
    lines
}

fn profiles(home: &Path) -> Vec<String> {
    let dir = home.join(".wj");
    let dir = if dir.is_dir() {
        dir
    } else {
        home.join(".setup-gateway")
    };
    let mut files: Vec<String> = fs::read_dir(dir.join("profiles"))
        .into_iter()
        .flatten()
        .flatten()
        .map(|e| e.file_name().to_string_lossy().into_owned())
        .collect();
    files.sort(); // by file name, as the Go tool lists them
    files
        .iter()
        .filter_map(|f| f.strip_suffix(".json").map(String::from))
        .collect()
}

// ponytail: PATH lookup only; the Go tool also checks per-app install folders. Add them when a real install is missed.
pub fn on_path(name: &str) -> bool {
    let exts: Vec<String> = if cfg!(windows) {
        std::env::var("PATHEXT")
            .unwrap_or(".EXE;.CMD;.BAT".into())
            .split(';')
            .map(str::to_lowercase)
            .collect()
    } else {
        vec![String::new()]
    };
    std::env::split_paths(&std::env::var_os("PATH").unwrap_or_default())
        .any(|d| exts.iter().any(|e| d.join(format!("{name}{e}")).is_file()))
}

pub fn report(home: &Path, installed: &dyn Fn(&str) -> bool) -> Report {
    let rows: Vec<AgentRow> = agents(home)
        .into_iter()
        .map(|a| read_agent(a, installed))
        .collect();
    let drift = drift(&rows);
    Report {
        rows,
        profiles: profiles(home),
        drift,
    }
}

/// The report as the Go tool prints it: a table, saved profiles, unreadable files, drift.
pub fn render(r: &Report) -> String {
    let yn = |b: bool| if b { "có" } else { "chưa" };
    let dash = |v: &[String]| {
        if v.is_empty() {
            "-".to_string()
        } else {
            v.join(", ")
        }
    };
    let mut table = vec![["AGENT", "CÀI", "KẾT NỐI", "CHỈ DẪN", "MCP", "SKILLS"].map(String::from)];
    for a in &r.rows {
        table.push([
            a.name.into(),
            yn(a.installed).into(),
            a.connection.clone(),
            a.instructions.map_or("-", yn).into(),
            dash(&a.mcp),
            a.skills.len().to_string(),
        ]);
    }
    let widths: Vec<usize> = (0..6)
        .map(|c| {
            table
                .iter()
                .map(|row| row[c].chars().count())
                .max()
                .unwrap_or(0)
        })
        .collect();
    let mut out = String::new();
    for row in &table {
        let line: Vec<String> = row
            .iter()
            .enumerate()
            .map(|(c, s)| format!("{s:<w$}", w = widths[c]))
            .collect();
        out += line.join("  ").trim_end();
        out += "\n";
    }
    out += &if r.profiles.is_empty() {
        "\nProfile đã lưu: chưa có\n".to_string()
    } else {
        format!("\nProfile đã lưu: {}\n", r.profiles.join(", "))
    };
    for a in &r.rows {
        for p in &a.unreadable {
            out += &format!("Không đọc được {} ({})\n", p.display(), a.name);
        }
    }
    if r.drift.is_empty() {
        out += "\nCác agent đã cài đang khớp nhau.\n";
    } else {
        out += "\nLỆCH GIỮA CÁC AGENT ĐÃ CÀI\n";
        for l in &r.drift {
            out += &format!("  {l}\n");
        }
    }
    out
}

/// Check this machine: the home folder, and agents found on PATH.
pub fn run_here() -> String {
    let home = std::env::var_os(if cfg!(windows) { "USERPROFILE" } else { "HOME" })
        .map(PathBuf::from)
        .unwrap_or_default();
    format!(
        "wj check - chỉ đọc, không ghi gì, không cần mạng\n\n{}",
        render(&report(&home, &on_path))
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn jsonc_comments_and_trailing_commas_go_but_strings_stay() {
        let v: Value = serde_json::from_str(&strip_jsonc(
            "{ // c\n \"a\": \"x//y,}\", /* b */ \"b\": [1,2,], }",
        ))
        .unwrap();
        assert_eq!(v["a"], "x//y,}");
        assert_eq!(v["b"][1], 2);
    }

    #[test]
    fn a_comment_after_a_trailing_comma_is_still_valid_jsonc() {
        let text = "{ \"a\": [1, /* x */ ], \"b\": 2, // off\n }";
        let v: Value = serde_json::from_str(&strip_jsonc(text)).unwrap();
        assert_eq!(v["b"], 2);
    }

    #[test]
    fn a_url_never_leaks_its_password() {
        assert_eq!(
            host_of("https://user:pw@ai.example.com:8443/v1"),
            "ai.example.com"
        );
        assert_eq!(host_of("ai.example.com/v1"), "ai.example.com");
    }

    #[test]
    fn drift_names_what_one_agent_lacks_and_ignores_uninstalled() {
        let row = |name, installed, mcp: &[&str]| AgentRow {
            name,
            installed,
            connection: String::new(),
            instructions: None,
            mcp: mcp.iter().map(|s| s.to_string()).collect(),
            skills: vec![],
            unreadable: vec![],
        };
        let rows = [
            row("A", true, &["rea"]),
            row("B", true, &[]),
            row("C", false, &["x"]),
        ];
        assert_eq!(drift(&rows), ["MCP rea: có ở A; thiếu ở B"]);
    }
}
