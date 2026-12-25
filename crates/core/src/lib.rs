//! wj-core: what setting up a project means, with no UI. The app and the CLI both call it.
//! Layer rule: this crate never depends on egui, eframe or rfd (`cargo xtask layers`).
pub mod apps;
pub mod check;
pub mod usage;
use std::{
    fs,
    io::ErrorKind,
    path::{Path, PathBuf},
    process::Command,
};

pub const AGENTS: &str = include_str!("../../../kit/base/AGENTS.md");
pub const CLAUDE: &str = include_str!("../../../kit/base/CLAUDE.md");
pub const GEMINI: &str = include_str!("../../../kit/base/GEMINI.md");
pub const PITFALLS: &str = include_str!("../../../kit/base/pitfalls.md");
pub const CHANGES: &str = include_str!("../../../.docs/changes/README.md");
pub const BASE_IGNORE: &str =
    ".tmp/\n.claude/settings.local.json\n.claude/worktrees/\nCLAUDE.local.md\n";

/// (id, marker file that shows the stack, rules, gitignore lines)
pub const STACKS: [(&str, &str, &str, &str); 6] = [
    (
        "go",
        "go.mod",
        include_str!("../../../kit/stacks/go/rules.md"),
        include_str!("../../../kit/stacks/go/gitignore"),
    ),
    (
        "web",
        "package.json",
        include_str!("../../../kit/stacks/web/rules.md"),
        include_str!("../../../kit/stacks/web/gitignore"),
    ),
    (
        "python",
        "pyproject.toml",
        include_str!("../../../kit/stacks/python/rules.md"),
        include_str!("../../../kit/stacks/python/gitignore"),
    ),
    (
        "dotnet",
        "global.json",
        include_str!("../../../kit/stacks/dotnet/rules.md"),
        include_str!("../../../kit/stacks/dotnet/gitignore"),
    ),
    (
        "rust",
        "Cargo.toml",
        include_str!("../../../kit/stacks/rust/rules.md"),
        include_str!("../../../kit/stacks/rust/gitignore"),
    ),
    (
        "unity",
        "ProjectSettings",
        include_str!("../../../kit/stacks/unity/rules.md"),
        include_str!("../../../kit/stacks/unity/gitignore"),
    ),
];

pub fn begin(id: &str) -> String {
    format!("<!-- wj:begin {id} -->")
}
pub fn end(id: &str) -> String {
    format!("<!-- wj:end {id} -->")
}

pub fn upsert_block(text: &str, id: &str, body: &str) -> String {
    let block = format!("{}\n{}\n{}", begin(id), body.trim_end(), end(id));
    if let (Some(a), Some(b)) = (text.find(&begin(id)), text.find(&end(id)))
        && a < b
    {
        return format!("{}{}{}", &text[..a], block, &text[b + end(id).len()..]);
    }
    if text.trim().is_empty() {
        block + "\n"
    } else {
        format!("{}\n\n{}\n", text.trim_end(), block)
    }
}

pub fn has_block(text: &str, id: &str, body: &str) -> bool {
    upsert_block(text, id, body).replace("\r\n", "\n") == text.replace("\r\n", "\n")
}

pub enum Step {
    Block {
        file: &'static str,
        id: String,
        body: String,
    },
    Create {
        rel: &'static str,
        body: &'static str,
    },
    Ignore(String),
}

impl Step {
    pub fn label(&self) -> String {
        match self {
            Step::Block { file, id, .. } => format!("{file}: khối rule «{id}»"),
            Step::Create { rel, .. } => format!("tạo {rel} (không ghi đè nếu đã có)"),
            Step::Ignore(_) => ".gitignore: thêm các dòng còn thiếu".into(),
        }
    }

    /// true = nothing left to do.
    pub fn done(&self, dir: &Path) -> bool {
        let read = |f: &str| fs::read_to_string(dir.join(f)).unwrap_or_default();
        match self {
            Step::Block { file, id, body } => has_block(&read(file), id, body),
            Step::Create { rel, .. } => dir.join(rel).exists(),
            Step::Ignore(lines) => {
                let cur = read(".gitignore");
                lines
                    .lines()
                    .all(|l| cur.lines().any(|c| c.trim() == l.trim()))
            }
        }
    }

    pub fn apply(&self, dir: &Path) -> Result<(), String> {
        let w = |rel: &str, s: String| {
            let p = dir.join(rel);
            if let Some(d) = p.parent() {
                fs::create_dir_all(d).map_err(|e| format!("{rel}: {e}"))?;
            }
            fs::write(&p, s).map_err(|e| format!("{rel}: {e}"))
        };
        match self {
            Step::Block { file, id, body } => {
                let cur = read_or_empty(&dir.join(file))?;
                let crlf = cur.contains("\r\n");
                let out = upsert_block(&cur.replace("\r\n", "\n"), id, body);
                w(file, if crlf { out.replace('\n', "\r\n") } else { out })
            }
            Step::Create { rel, body } => {
                if dir.join(rel).exists() {
                    Ok(())
                } else {
                    w(rel, (*body).to_string())
                }
            }
            Step::Ignore(lines) => {
                let mut cur = read_or_empty(&dir.join(".gitignore"))?;
                for l in lines.lines().filter(|l| !l.trim().is_empty()) {
                    if !cur.lines().any(|c| c.trim() == l.trim()) {
                        if !cur.is_empty() && !cur.ends_with('\n') {
                            cur.push('\n');
                        }
                        cur.push_str(l);
                        cur.push('\n');
                    }
                }
                w(".gitignore", cur)
            }
        }
    }
}

fn read_or_empty(path: &Path) -> Result<String, String> {
    match fs::read_to_string(path) {
        Err(e) if e.kind() == ErrorKind::NotFound => Ok(String::new()),
        read => read.map_err(|e| {
            format!(
                "{}: không đọc được nên giữ nguyên file ({e})",
                path.display()
            )
        }),
    }
}

pub fn quiet(_c: &mut Command) {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        _c.creation_flags(0x0800_0000); // CREATE_NO_WINDOW
    }
}

pub fn detect(dir: &Path) -> Vec<&'static str> {
    let has_ext = |ext: &str| {
        fs::read_dir(dir)
            .map(|d| {
                d.flatten()
                    .any(|e| e.path().extension().is_some_and(|x| x == ext))
            })
            .unwrap_or(false)
    };
    STACKS
        .iter()
        .filter(|(id, marker, ..)| {
            dir.join(marker).exists()
                || (*id == "dotnet" && (has_ext("csproj") || has_ext("sln")))
                || (*id == "python" && dir.join("requirements.txt").exists())
        })
        .map(|s| s.0)
        .collect()
}

pub fn steps(stacks: &[&str]) -> Vec<Step> {
    let mut v = vec![Step::Block {
        file: "AGENTS.md",
        id: "base".into(),
        body: AGENTS
            .replacen("# AGENTS.md\n", "", 1)
            .replacen("# AGENTS.md\r\n", "", 1)
            .trim()
            .to_string(),
    }];
    let mut ignore = BASE_IGNORE.to_string();
    for (id, _, rules, ig) in STACKS.iter().filter(|s| stacks.contains(&s.0)) {
        v.push(Step::Block {
            file: "AGENTS.md",
            id: (*id).into(),
            body: rules.trim().to_string(),
        });
        ignore.push_str(ig);
    }
    v.push(Step::Create {
        rel: "CLAUDE.md",
        body: CLAUDE,
    });
    v.push(Step::Create {
        rel: "GEMINI.md",
        body: GEMINI,
    });
    v.push(Step::Create {
        rel: ".docs/pitfalls.md",
        body: PITFALLS,
    });
    v.push(Step::Create {
        rel: ".docs/changes/README.md",
        body: CHANGES,
    });
    v.push(Step::Ignore(ignore));
    v
}

/// Where wj lives: next to this app, else on PATH.
pub fn wj_path() -> PathBuf {
    std::env::current_exe()
        .ok()
        .and_then(|e| {
            e.parent()
                .map(|d| d.join(if cfg!(windows) { "wj.exe" } else { "wj" }))
        })
        .filter(|p| p.exists())
        .unwrap_or_else(|| "wj".into())
}

/// Parse `wj -list-profiles` lines ("  name: kind detail") into (name, detail).
pub fn parse_profiles(text: &str) -> Vec<(String, String)> {
    text.lines()
        .filter(|l| l.starts_with("  "))
        .filter_map(|l| l.trim().split_once(':'))
        .filter(|(n, _)| !n.is_empty() && !n.contains(' '))
        .map(|(n, d)| (n.to_string(), d.trim().to_string()))
        .collect()
}

pub fn run_wj(args: &[String], stdin: Option<String>) -> String {
    use std::io::Write;
    use std::process::Stdio;
    let mut c = Command::new(wj_path());
    c.args(args)
        .env("NO_COLOR", "1")
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    quiet(&mut c);
    let mut child = match c.spawn() {
        Ok(c) => c,
        Err(e) => return format!("Không chạy được wj ({e}). Đặt wj.exe cạnh app hoặc vào PATH."),
    };
    if let Some(mut si) = child.stdin.take()
        && let Some(s) = stdin
    {
        let _ = writeln!(si, "{s}");
    } // stdin closes here: a prompt gets EOF, never hangs
    match child.wait_with_output() {
        Ok(o) => format!(
            "{}{}",
            String::from_utf8_lossy(&o.stdout),
            String::from_utf8_lossy(&o.stderr)
        ),
        Err(e) => format!("lỗi: {e}"),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn block_is_idempotent_and_keeps_user_text() {
        let once = upsert_block("mine\n", "base", "rules");
        assert!(once.starts_with("mine"));
        assert!(has_block(&once, "base", "rules"));
        let twice = upsert_block(&once, "base", "rules");
        assert_eq!(once, twice);
        assert!(
            upsert_block(&once, "base", "new").contains("new")
                && !upsert_block(&once, "base", "new").contains("rules")
        );
    }

    #[test]
    fn profiles_are_parsed_from_list_output() {
        assert_eq!(
            parse_profiles("Kết nối đã lưu:\n  adnx: gateway https://x/v1\n  home: login\n"),
            [
                ("adnx".to_string(), "gateway https://x/v1".to_string()),
                ("home".to_string(), "login".to_string())
            ]
        );
    }

    #[test]
    pub fn apply_sets_up_empty_dir_then_nothing_left() {
        let d = std::env::temp_dir().join(format!("wjapp{}", std::process::id()));
        fs::create_dir_all(&d).unwrap();
        fs::write(d.join("go.mod"), "module x").unwrap();
        let l = steps(&detect(&d));
        for s in &l {
            s.apply(&d).unwrap();
        }
        assert!(l.iter().all(|s| s.done(&d)));
        assert!(!d.join(".githooks").exists());
        fs::remove_dir_all(&d).ok();
    }

    #[test]
    fn a_file_that_is_not_utf8_is_never_overwritten() {
        let d = std::env::temp_dir().join(format!("wjutf16{}", std::process::id()));
        fs::create_dir_all(&d).unwrap();
        let utf16 = [0xFF, 0xFE, b'm', 0, b'y', 0];
        for s in steps(&["go"]) {
            let file = match &s {
                Step::Block { file, .. } => *file,
                Step::Ignore(_) => ".gitignore",
                Step::Create { .. } => continue,
            };
            fs::write(d.join(file), utf16).unwrap();
            assert!(s.apply(&d).is_err());
            assert_eq!(fs::read(d.join(file)).unwrap(), utf16);
        }
        fs::remove_dir_all(&d).ok();
    }
}
