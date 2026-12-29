//! wj-core: what setting up a project means, with no UI. The app and the CLI both call it.
//! Layer rule: this crate never depends on egui, eframe or rfd (`cargo xtask layers`).
pub mod apps;
pub mod check;
pub mod usage;
use serde_json::{Value, json};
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
const SETTINGS: &str = include_str!("../../../kit/base/claude-settings.json");
const GUARD: &str = include_str!("../../../.tools/guard/guard.mjs");
const ANTIGRAVITY_HOOKS: &str = include_str!("../../../.agents/hooks.json");
const CODEX_HOOKS_FILE: &str = ".codex/hooks.json";
const CODEX_HOOKS: &str = include_str!("../../../.codex/hooks.json");
const SPEC_RULES: &str = include_str!("../../../kit/specs/rules.md");
const SPEC_SKILL: &str = include_str!("../../../kit/specs/SKILL.md");
const ORCA_RULES: &str = include_str!("../../../kit/orca/rules.md");
const ORCA_FILES: [(&str, &str); 4] = [
    (
        ".claude/skills/orca-orchestrator/SKILL.md",
        include_str!("../../../kit/orca/orchestrator.md"),
    ),
    (
        ".claude/agents/orca-worker.md",
        include_str!("../../../kit/orca/worker.md"),
    ),
    (
        ".claude/models.md",
        include_str!("../../../kit/orca/models.md"),
    ),
    (
        ".tools/task-table/task-table.mjs",
        include_str!("../../../kit/orca/task-table.mjs"),
    ),
];
const UNITY_CALLER: (&str, &str) = (
    ".tools/unity-editor-kitwright/call-kitwright-tool.ps1",
    include_str!("../../../kit/stacks/unity/call-kitwright-tool.ps1"),
);
const OLD_KIT: &str = ".claude/wj-kit";
const OLD_KIT_FILES: [&str; 8] = [
    ".claude/skills/orca-orchestrator",
    ".claude/skills/orca-dream",
    ".agents/skills/orca-orchestrator",
    ".agents/skills/orca-dream",
    ".agents/skills/review-branch",
    ".tools/plan/plan-worker.mjs",
    ".claude/plan-prefixes",
    ".claude/wj-merged.json",
];
const OLD_KIT_BACKUP: &str = ".tmp/wj-old-kit";
const OLD_SKILL_LIST: &str = ".agents/skills.json";
const PROJECT_DOCS: [&str; 9] = [
    "PLAN.md",
    "overview.md",
    "architecture.md",
    "specs",
    "design",
    "tasks",
    "later",
    "reviews",
    "tests",
];
const FEATURE_TABLE: &str = ".docs/feature-status.md";
const FEATURE_TABLE_MARK: &str = "<!-- Written by Product Craft";
const USER_OWNED: &str = ".claude/models.md";
const REMOVED_COMMANDS: [&str; 7] = ["init", "doctor", "plan", "verify", "digest", "map", "guard"];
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
    Update {
        rel: &'static str,
        body: &'static str,
    },
    Move {
        from: String,
        to: String,
    },
    Lines {
        file: &'static str,
        lines: String,
    },
    Settings {
        rel: &'static str,
        body: &'static str,
    },
    Pointers(Vec<String>),
    Retire(String),
    FirstCommit(Vec<String>),
}

fn front_matter(skill: &str, key: &str) -> Option<String> {
    let mut lines = skill.trim_start_matches('\u{feff}').lines();
    lines.next().filter(|line| line.trim_end() == "---")?;
    let mut lines = lines
        .take_while(|line| line.trim_end() != "---")
        .skip_while(|line| !line.starts_with(&format!("{key}:")));
    let first = lines.next()?.strip_prefix(key)?.strip_prefix(':')?.trim();
    let rest = lines.take_while(|line| line.trim().is_empty() || line.starts_with([' ', '\t']));
    let value: Vec<&str> = [first].into_iter().chain(rest).collect();
    Some(value.join("\n").trim().to_string()).filter(|value| !value.is_empty())
}

fn pointer_files(dir: &Path, name: &str) -> Result<Vec<(String, String)>, String> {
    let skill = read_or_empty(&dir.join(format!(".claude/skills/{name}/SKILL.md")))?;
    let pointer = format!(".agents/skills/{name}/SKILL.md");
    let current = read_or_empty(&dir.join(&pointer))?;
    let body = format!(
        "Read `.claude/skills/{name}/SKILL.md` and follow it, using the user's message as `$ARGUMENTS`."
    );
    if !current.is_empty() && !current.contains(&body) {
        return Ok(vec![]);
    }
    let description = match front_matter(&skill, "description") {
        Some(text) if text.starts_with(['>', '|', '"', '\'']) => text,
        Some(text) => json!(text.split_whitespace().collect::<Vec<_>>().join(" ")).to_string(),
        None => json!(format!("The {name} skill of this project.")).to_string(),
    };
    let quoted_name = json!(name);
    let mut files = vec![(
        pointer,
        format!("---\nname: {quoted_name}\ndescription: {description}\n---\n\n{body}\n"),
    )];
    let policy = format!(".agents/skills/{name}/agents/openai.yaml");
    let only_when_called =
        front_matter(&skill, "disable-model-invocation").as_deref() == Some("true");
    if only_when_called && !dir.join(&policy).exists() {
        let text = "policy:\n  allow_implicit_invocation: false\n";
        files.push((policy, text.into()));
    }
    Ok(files)
}

fn calls_removed_command(text: &str) -> bool {
    let part_of_word = |c: char| c.is_alphanumeric() || c == '-' || c == '_';
    REMOVED_COMMANDS.iter().any(|name| {
        let call = format!("wj {name}");
        text.match_indices(&call).any(|(at, _)| {
            !text[..at].ends_with(part_of_word)
                && !text[at + call.len()..].starts_with(part_of_word)
        })
    })
}

fn without_old_calls(value: &Value, kit: &str) -> Value {
    let old_guard = |command: &str| {
        command.contains(".tools/guard/guard.mjs") && !kit.contains(&json!(command).to_string())
    };
    let is_old = |v: &Value| match v {
        Value::String(text) => calls_removed_command(text),
        Value::Object(o) => {
            o.get("hooks") == Some(&json!([]))
                || o.get("command")
                    .and_then(Value::as_str)
                    .is_some_and(|c| calls_removed_command(c) || old_guard(c))
        }
        _ => false,
    };
    match value {
        Value::Array(items) => items
            .iter()
            .map(|v| without_old_calls(v, kit))
            .filter(|v| !is_old(v))
            .collect(),
        Value::Object(o) => Value::Object(
            o.iter()
                .map(|(key, v)| (key.clone(), without_old_calls(v, kit)))
                .collect(),
        ),
        other => other.clone(),
    }
}

fn docs_to_move(dir: &Path) -> Vec<Step> {
    let set_up =
        fs::read_to_string(dir.join("AGENTS.md")).is_ok_and(|text| text.contains(&begin("specs")));
    if !set_up {
        return vec![];
    }
    let is_feature_table = |rel: &str| {
        fs::read_to_string(dir.join(rel)).is_ok_and(|text| text.starts_with(FEATURE_TABLE_MARK))
    };
    let moved_before = Some(".docs/PLAN.md".to_string()).filter(|rel| is_feature_table(rel));
    PROJECT_DOCS
        .iter()
        .map(|name| format!("docs/{name}"))
        .filter(|rel| dir.join(rel).exists())
        .chain(moved_before)
        .map(|from| Step::Move {
            to: if is_feature_table(&from) {
                FEATURE_TABLE.into()
            } else {
                format!(".{from}")
            },
            from,
        })
        .collect()
}

fn only_lists_claude_skills(path: &Path) -> bool {
    let text = fs::read_to_string(path).unwrap_or_default();
    let list: Value = serde_json::from_str(&text).unwrap_or_default();
    list["entries"].as_array().is_some_and(|entries| {
        !entries.is_empty() && entries.iter().all(|e| e["path"] == ".claude/skills")
    })
}

fn old_kit_files(dir: &Path) -> Vec<String> {
    let skill_list =
        Some(OLD_SKILL_LIST.to_string()).filter(|rel| only_lists_claude_skills(&dir.join(rel)));
    if !dir.join(OLD_KIT).exists() {
        return skill_list.into_iter().collect();
    }
    let workers = fs::read_dir(dir.join(".claude/agents"))
        .into_iter()
        .flatten()
        .flatten()
        .map(|e| e.file_name().to_string_lossy().into_owned())
        .filter(|name| name.starts_with("orca-worker"))
        .map(|name| format!(".claude/agents/{name}"));
    OLD_KIT_FILES
        .iter()
        .map(|rel| rel.to_string())
        .chain(workers)
        .filter(|rel| dir.join(rel).exists())
        .chain(skill_list)
        .chain([OLD_KIT.to_string()])
        .collect()
}

pub fn has_orca(dir: &Path) -> bool {
    fs::read_to_string(dir.join("AGENTS.md")).is_ok_and(|text| text.contains(&begin("orca")))
}

pub fn old_calls(dir: &Path) -> Vec<String> {
    let pattern = format!("wj ({})", REMOVED_COMMANDS.join("|"));
    let found = git(
        dir,
        &[
            "grep",
            "--untracked",
            "-nIowE",
            &pattern,
            "--",
            "AGENTS.md",
            "CLAUDE.md",
            "GEMINI.md",
            ".claude",
            ".agents",
            ".tools",
            ".githooks",
            ":!.claude/memory",
            ":!.claude/worktrees",
        ],
    );
    found
        .unwrap_or_default()
        .lines()
        .map(String::from)
        .collect()
}

fn with_missing(current: &Value, wanted: &Value) -> Value {
    match (current, wanted) {
        (Value::Object(current), Value::Object(wanted)) => {
            let mut all = current.clone();
            for (key, value) in wanted {
                let value = match current.get(key) {
                    Some(own) => with_missing(own, value),
                    None => value.clone(),
                };
                all.insert(key.clone(), value);
            }
            Value::Object(all)
        }
        (Value::Array(current), Value::Array(wanted)) => {
            let mut all = current.clone();
            all.extend(wanted.iter().filter(|w| !current.contains(w)).cloned());
            Value::Array(all)
        }
        _ => current.clone(),
    }
}

fn settings_now_and_wanted(path: &Path, body: &str) -> Result<(Value, Value), String> {
    let text = read_or_empty(path)?;
    let keep = |e| {
        format!(
            "{}: không phải JSON hợp lệ nên giữ nguyên file ({e})",
            path.display()
        )
    };
    let current = if text.trim().is_empty() {
        json!({})
    } else {
        serde_json::from_str(&text).map_err(keep)?
    };
    let kit = serde_json::from_str(body).map_err(keep)?;
    let wanted = with_missing(&without_old_calls(&current, body), &kit);
    Ok((current, wanted))
}

fn has_commit(dir: &Path) -> bool {
    let Some(git) = dir.ancestors().map(|d| d.join(".git")).find(|g| g.exists()) else {
        return false;
    };
    git.is_file()
        || git.join("packed-refs").exists()
        || git.join("reftable").exists()
        || fs::read_dir(git.join("refs/heads")).is_ok_and(|mut d| d.next().is_some())
}

fn git(dir: &Path, args: &[&str]) -> Result<String, String> {
    let mut c = Command::new("git");
    c.arg("-C").arg(dir).args(args);
    quiet(&mut c);
    apps::run(c)
}

impl Step {
    pub fn label(&self) -> String {
        match self {
            Step::Block { file, id, .. } => format!("{file}: khối rule «{id}»"),
            Step::Create { rel, .. } => format!("tạo {rel} (không ghi đè nếu đã có)"),
            Step::Update { rel, .. } => {
                format!("{rel}: bản của wj (bản đang có, nếu khác, chép vào {OLD_KIT_BACKUP}/)")
            }
            Step::Move { from, to } => format!("chuyển {from} thành {to}"),
            Step::Lines { file, .. } => format!("{file}: thêm các dòng còn thiếu"),
            Step::Settings { rel, .. } => {
                let approve = if *rel == CODEX_HOOKS_FILE {
                    "; Codex chỉ chạy hook sau khi bạn duyệt nó bằng /hooks"
                } else {
                    ""
                };
                format!(
                    "{rel}: thêm guard và luật chặn còn thiếu, bỏ lệnh wj đã gỡ (giữ phần của bạn){approve}"
                )
            }
            Step::Pointers(names) => format!(
                ".agents/skills/: file dẫn để Codex và Antigravity thấy {} skill trong .claude/skills/",
                names.len()
            ),
            Step::Retire(rel) => {
                format!("gỡ {rel} của bộ wj cũ (chuyển vào {OLD_KIT_BACKUP}/)")
            }
            Step::FirstCommit(_) => "git: có repo và commit đầu tiên".into(),
        }
    }

    /// true = nothing left to do.
    pub fn done(&self, dir: &Path) -> bool {
        let read = |f: &str| fs::read_to_string(dir.join(f)).unwrap_or_default();
        match self {
            Step::Block { file, id, body } => has_block(&read(file), id, body),
            Step::Create { rel, .. } => dir.join(rel).exists(),
            Step::Update { rel, body } => {
                dir.join(rel).exists()
                    && read(rel).replace("\r\n", "\n") == body.replace("\r\n", "\n")
            }
            Step::Move { from, .. } => !dir.join(from).exists(),
            Step::Lines { file, lines } => {
                let cur = read(file);
                lines
                    .lines()
                    .all(|l| cur.lines().any(|c| c.trim() == l.trim()))
            }
            Step::Settings { rel, body } => settings_now_and_wanted(&dir.join(rel), body)
                .is_ok_and(|(current, wanted)| current == wanted),
            Step::Pointers(names) => names.iter().all(|name| {
                pointer_files(dir, name).is_ok_and(|files| {
                    files
                        .iter()
                        .all(|(rel, body)| read(rel).replace("\r\n", "\n") == *body)
                })
            }),
            Step::Retire(rel) => {
                !dir.join(rel).exists() || (rel != OLD_SKILL_LIST && !dir.join(OLD_KIT).exists())
            }
            Step::FirstCommit(_) => has_commit(dir),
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
            Step::Update { rel, body } => {
                if self.done(dir) {
                    return Ok(());
                }
                let cur = read_or_empty(&dir.join(rel))?;
                if !cur.is_empty() {
                    w(&format!("{OLD_KIT_BACKUP}/{rel}"), cur)?;
                }
                w(rel, (*body).to_string())
            }
            Step::Move { from, to } => {
                if dir.join(to).exists() {
                    return Err(format!("{to} đã có: gộp {from} vào bằng tay"));
                }
                let failed = |e| format!("{from}: chưa chuyển được ({e})");
                fs::create_dir_all(dir.join(".docs")).map_err(failed)?;
                fs::rename(dir.join(from), dir.join(to)).map_err(failed)?;
                fs::remove_dir(dir.join("docs")).ok();
                Ok(())
            }
            Step::Settings { rel, body } => {
                let (_, wanted) = settings_now_and_wanted(&dir.join(rel), body)?;
                let crlf = read_or_empty(&dir.join(rel))?.contains("\r\n");
                let text = serde_json::to_string_pretty(&wanted).map_err(|e| e.to_string())? + "\n";
                w(
                    rel,
                    if crlf {
                        text.replace('\n', "\r\n")
                    } else {
                        text
                    },
                )
            }
            Step::Pointers(names) => {
                for name in names {
                    for (rel, body) in pointer_files(dir, name)? {
                        w(&rel, body)?;
                    }
                }
                Ok(())
            }
            Step::Retire(rel) => {
                let (from, to) = (dir.join(rel), dir.join(OLD_KIT_BACKUP).join(rel));
                let failed = |e| format!("{rel}: chưa gỡ được ({e})");
                if let Some(parent) = to.parent() {
                    fs::create_dir_all(parent).map_err(failed)?;
                }
                fs::rename(&from, &to).map_err(failed)?;
                if let Some(parent) = from.parent() {
                    fs::remove_dir(parent).ok();
                }
                Ok(())
            }
            Step::FirstCommit(files) => {
                if has_commit(dir) {
                    return Ok(());
                }
                let files: Vec<&str> = files.iter().map(String::as_str).collect();
                git(dir, &["init", "-q"])?;
                git(dir, &[&["add", "--"], files.as_slice()].concat())?;
                let commit = ["commit", "-q", "-m", "chore: set up project rules", "--"];
                git(dir, &[&commit, files.as_slice()].concat()).map(drop)
            }
            Step::Lines { file, lines } => {
                let mut cur = read_or_empty(&dir.join(file))?;
                for l in lines.lines().filter(|l| !l.trim().is_empty()) {
                    if !cur.lines().any(|c| c.trim() == l.trim()) {
                        if !cur.is_empty() && !cur.ends_with('\n') {
                            cur.push('\n');
                        }
                        cur.push_str(l);
                        cur.push('\n');
                    }
                }
                w(file, cur)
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

pub fn steps(dir: &Path, stacks: &[&str], orca: bool) -> Vec<Step> {
    let old = old_kit_files(dir);
    let mut skills = check::skill_names(&dir.join(".claude/skills"));
    skills.retain(|name| !old.contains(&format!(".claude/skills/{name}")));
    let mut v: Vec<Step> = old.into_iter().map(Step::Retire).collect();
    v.extend(docs_to_move(dir));
    v.push(Step::Block {
        file: "AGENTS.md",
        id: "base".into(),
        body: AGENTS
            .replacen("# AGENTS.md\n", "", 1)
            .replacen("# AGENTS.md\r\n", "", 1)
            .trim()
            .to_string(),
    });
    let mut ignore = BASE_IGNORE.to_string();
    for (id, _, rules, ig) in STACKS.iter().filter(|s| stacks.contains(&s.0)) {
        v.push(Step::Block {
            file: "AGENTS.md",
            id: (*id).into(),
            body: rules.trim().to_string(),
        });
        ignore.push_str(ig);
    }
    v.push(Step::Block {
        file: "AGENTS.md",
        id: "specs".into(),
        body: SPEC_RULES.trim().to_string(),
    });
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
    let mut files = vec![
        (".claude/skills/product-spec/SKILL.md", SPEC_SKILL),
        (".tools/guard/guard.mjs", GUARD),
    ];
    if orca {
        v.push(Step::Block {
            file: "AGENTS.md",
            id: "orca".into(),
            body: ORCA_RULES.trim().to_string(),
        });
        v.push(Step::Lines {
            file: ".gitattributes",
            lines: "PLAN-ARCHIVE.md merge=union\n".into(),
        });
        files.extend(ORCA_FILES);
    }
    if stacks.contains(&"unity") {
        files.push(UNITY_CALLER);
    }
    skills.extend(files.iter().filter_map(|(rel, _)| {
        let name = rel.strip_prefix(".claude/skills/")?;
        name.strip_suffix("/SKILL.md").map(String::from)
    }));
    skills.sort();
    skills.dedup();
    v.extend(files.into_iter().map(|(rel, body)| match rel {
        USER_OWNED => Step::Create { rel, body },
        _ => Step::Update { rel, body },
    }));
    v.push(Step::Pointers(skills));
    v.push(Step::Settings {
        rel: ".claude/settings.json",
        body: SETTINGS,
    });
    v.push(Step::Settings {
        rel: ".agents/hooks.json",
        body: ANTIGRAVITY_HOOKS,
    });
    v.push(Step::Settings {
        rel: CODEX_HOOKS_FILE,
        body: CODEX_HOOKS,
    });
    v.push(Step::Lines {
        file: ".gitignore",
        lines: ignore,
    });
    let mut made: Vec<String> = v
        .iter()
        .flat_map(|s| match s {
            Step::Block { file, .. } | Step::Lines { file, .. } => vec![file.to_string()],
            Step::Create { rel, .. } | Step::Update { rel, .. } | Step::Settings { rel, .. } => {
                vec![rel.to_string()]
            }
            Step::Pointers(names) => names
                .iter()
                .map(|name| format!(".agents/skills/{name}"))
                .collect(),
            Step::Retire(_) | Step::Move { .. } | Step::FirstCommit(_) => vec![],
        })
        .collect();
    made.dedup();
    v.push(Step::FirstCommit(made));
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
        git(&d, &["init", "-q"]).unwrap();
        git(&d, &["config", "user.name", "test"]).unwrap();
        git(&d, &["config", "user.email", "test@example.com"]).unwrap();
        let l = steps(&d, &detect(&d), true);
        for s in &l {
            s.apply(&d).unwrap();
        }
        let committed = git(&d, &["ls-files"]).unwrap();
        assert!(committed.contains(".claude/skills/orca-orchestrator/SKILL.md"));
        assert!(committed.contains(".agents/skills/orca-orchestrator/agents/openai.yaml"));
        assert!(committed.contains(CODEX_HOOKS_FILE));
        assert!(!committed.contains("go.mod"));
        assert!(l.iter().all(|s| s.done(&d)));
        assert!(!d.join(".githooks").exists());
        fs::remove_dir_all(&d).ok();
    }

    #[test]
    fn settings_gain_what_is_missing_and_keep_the_users_own() {
        let own = json!({"model": "opus", "permissions": {"deny": ["Read(mine)"], "allow": ["Bash(ls)"]}});
        let kit: Value = serde_json::from_str(SETTINGS).unwrap();
        let all = with_missing(&own, &kit);
        assert_eq!(all["model"], "opus");
        assert_eq!(all["permissions"]["allow"], own["permissions"]["allow"]);
        let deny = all["permissions"]["deny"].as_array().unwrap();
        assert!(deny.contains(&json!("Read(mine)")) && deny.contains(&json!("Read(**/.env)")));
        assert!(all["hooks"]["PreToolUse"].to_string().contains("guard.mjs"));
        assert_eq!(with_missing(&all, &kit), all);
    }

    #[test]
    fn an_old_kit_is_taken_out_and_the_users_own_parts_stay() {
        let d = std::env::temp_dir().join(format!("wjold{}", std::process::id()));
        let put = |rel: &str, text: &str| {
            fs::create_dir_all(d.join(rel).parent().unwrap()).unwrap();
            fs::write(d.join(rel), text).unwrap();
        };
        let read = |rel: &str| fs::read_to_string(d.join(rel)).unwrap();
        put(OLD_KIT, "0.2.20");
        put("AGENTS.md", &upsert_block("", "orca", "old rules"));
        put(".claude/skills/orca-orchestrator/SKILL.md", "old");
        put(".claude/skills/orca-dream/SKILL.md", "old");
        put(".claude/skills/mine/SKILL.md", "mine");
        put(OLD_SKILL_LIST, r#"{"entries":[{"path":".claude/skills"}]}"#);
        put(".claude/agents/orca-worker.md", "old, run wj verify");
        put(".claude/agents/orca-worker-gpt.md", "old");
        put(".claude/agents/mine.md", "mine");
        put(".claude/models.md", "my models\nwj plan worker x");
        put(
            ".claude/settings.json",
            r#"{"hooks":{"PreToolUse":[{"matcher":"Read","hooks":[{"command":"wj guard || true"}]},
            {"matcher":"Bash","hooks":[{"command":"node .tools/guard/guard.mjs || true"},{"command":"mine.sh"}]}]},
            "permissions":{"allow":["Bash(wj plan *)","Bash(wj usage)"]}}"#,
        );
        put(
            ".agents/hooks.json",
            r#"{"wj-guard":{"PreToolUse":[{"matcher":"x","hooks":[{"command":"wj guard || exit 0"}]}]},"mine":{}}"#,
        );
        git(&d, &["init", "-q"]).unwrap();
        git(&d, &["config", "user.name", "test"]).unwrap();
        git(&d, &["config", "user.email", "test@example.com"]).unwrap();
        for s in steps(&d, &[], has_orca(&d)) {
            if !s.done(&d) {
                s.apply(&d).unwrap();
            }
        }
        assert!(read(".claude/skills/orca-orchestrator/SKILL.md").contains("task-table.mjs"));
        assert!(!read(".claude/agents/orca-worker.md").contains("wj verify"));
        assert!(!read("AGENTS.md").contains("old rules"));
        for gone in [
            OLD_KIT,
            OLD_SKILL_LIST,
            ".claude/skills/orca-dream",
            ".claude/agents/orca-worker-gpt.md",
        ] {
            assert!(!d.join(gone).exists() && d.join(OLD_KIT_BACKUP).join(gone).exists());
        }
        assert_eq!(read(".claude/skills/mine/SKILL.md"), "mine");
        assert!(d.join(".agents/skills/mine/SKILL.md").exists());
        assert!(!d.join(".agents/skills/orca-dream").exists());
        assert_eq!(read(".claude/agents/mine.md"), "mine");
        let settings = read(".claude/settings.json");
        assert!(settings.contains("mine.sh") && settings.contains("Bash(wj usage)"));
        assert_eq!(settings.matches("guard.mjs").count(), 1);
        assert!(!calls_removed_command(&settings));
        let hooks = read(".agents/hooks.json");
        assert!(hooks.contains("guard.mjs") && hooks.contains("mine"));
        assert!(!calls_removed_command(&hooks));
        assert_eq!(old_calls(&d), [".claude/models.md:2:wj plan"]);
        assert!(steps(&d, &[], true).iter().all(|s| s.done(&d)));
        fs::remove_dir_all(&d).ok();
    }

    #[test]
    fn a_set_up_project_gets_new_kit_files_and_one_docs_folder() {
        let d = std::env::temp_dir().join(format!("wjdocs{}", std::process::id()));
        let put = |rel: &str, text: &str| {
            fs::create_dir_all(d.join(rel).parent().unwrap()).unwrap();
            fs::write(d.join(rel), text).unwrap();
        };
        let read = |rel: &str| fs::read_to_string(d.join(rel)).unwrap();
        let skill = ".claude/skills/orca-orchestrator/SKILL.md";
        put("docs/specs/a.md", "spec");
        put("docs/PLAN.md", "plan");
        put("docs/mine.md", "mine");
        assert!(docs_to_move(&d).is_empty());
        put("AGENTS.md", &upsert_block("", "specs", "old"));
        put(skill, "older text");
        put(USER_OWNED, "my models");
        git(&d, &["init", "-q"]).unwrap();
        git(&d, &["config", "user.name", "test"]).unwrap();
        git(&d, &["config", "user.email", "test@example.com"]).unwrap();
        for s in steps(&d, &[], true) {
            s.apply(&d).unwrap();
        }
        assert_eq!(read(".docs/specs/a.md"), "spec");
        assert_eq!(read(".docs/PLAN.md"), "plan");
        assert_eq!(read("docs/mine.md"), "mine");
        assert!(read(skill).contains("task-table.mjs"));
        assert_eq!(read(&format!("{OLD_KIT_BACKUP}/{skill}")), "older text");
        assert_eq!(read(USER_OWNED), "my models");

        let table = format!("{FEATURE_TABLE_MARK} from docs/specs -->");
        for old in ["docs/PLAN.md", ".docs/PLAN.md"] {
            put(old, &table);
            for s in docs_to_move(&d) {
                s.apply(&d).unwrap();
            }
            assert!(!d.join(old).exists());
            assert_eq!(read(FEATURE_TABLE), table);
            fs::remove_file(d.join(FEATURE_TABLE)).unwrap();
        }
        fs::remove_dir_all(&d).ok();
    }

    #[test]
    fn codex_gets_a_pointer_to_every_claude_skill() {
        let d = std::env::temp_dir().join(format!("wjpointers{}", std::process::id()));
        let put = |rel: &str, text: &str| {
            fs::create_dir_all(d.join(rel).parent().unwrap()).unwrap();
            fs::write(d.join(rel), text).unwrap();
        };
        let read = |rel: &str| fs::read_to_string(d.join(rel)).unwrap();
        let policy = |name: &str| d.join(format!(".agents/skills/{name}/agents/openai.yaml"));
        let pointers = || {
            steps(&d, &[], false)
                .into_iter()
                .find(|s| matches!(s, Step::Pointers(_)))
                .unwrap()
        };
        put(
            ".claude/skills/colon/SKILL.md",
            "---\nname: colon\ndescription: Check of the \"backend\": build\n---\nx",
        );
        put(
            ".claude/skills/folded/SKILL.md",
            "---\r\ndescription: >-\r\n  first line\r\n  second line\r\ndisable-model-invocation: true\r\n---\r\n",
        );
        put(".claude/skills/bare/SKILL.md", "no front matter");
        put(".claude/skills/mine/SKILL.md", "for Claude");
        put(".agents/skills/mine/SKILL.md", "for Codex");
        assert!(!pointers().done(&d));
        pointers().apply(&d).unwrap();
        assert!(pointers().done(&d));
        let colon = read(".agents/skills/colon/SKILL.md");
        assert!(colon.contains(r#"description: "Check of the \"backend\": build""#));
        assert!(colon.contains(".claude/skills/colon/SKILL.md"));
        let folded = read(".agents/skills/folded/SKILL.md");
        assert!(folded.contains("description: >-\n  first line\n  second line\n---"));
        assert!(policy("folded").exists() && !policy("colon").exists());
        assert!(d.join(".agents/skills/bare/SKILL.md").exists());
        assert_eq!(read(".agents/skills/mine/SKILL.md"), "for Codex");

        put(
            ".claude/skills/colon/SKILL.md",
            "---\ndescription: newer\n---\nx",
        );
        assert!(!pointers().done(&d));
        pointers().apply(&d).unwrap();
        assert!(read(".agents/skills/colon/SKILL.md").contains("newer"));
        fs::remove_dir_all(&d).ok();
    }

    #[test]
    fn only_orca_projects_get_the_orca_skill() {
        let has_orca = |orca| {
            steps(Path::new(""), &[], orca)
                .iter()
                .any(|s| s.label().contains("orca-orchestrator"))
        };
        assert!(has_orca(true) && !has_orca(false));
    }

    #[test]
    fn a_file_that_is_not_utf8_is_never_overwritten() {
        let d = std::env::temp_dir().join(format!("wjutf16{}", std::process::id()));
        fs::create_dir_all(&d).unwrap();
        let utf16 = [0xFF, 0xFE, b'm', 0, b'y', 0];
        for s in steps(&d, &["go"], false) {
            let file = match &s {
                Step::Block { file, .. } => *file,
                Step::Lines { file, .. } => *file,
                Step::Settings { rel, .. } | Step::Update { rel, .. } => {
                    fs::create_dir_all(d.join(rel).parent().unwrap()).unwrap();
                    *rel
                }
                Step::Create { .. }
                | Step::Retire(_)
                | Step::Move { .. }
                | Step::Pointers(_)
                | Step::FirstCommit(_) => {
                    continue;
                }
            };
            fs::write(d.join(file), utf16).unwrap();
            assert!(s.apply(&d).is_err());
            assert_eq!(fs::read(d.join(file)).unwrap(), utf16);
        }
        fs::remove_dir_all(&d).ok();
    }
}
