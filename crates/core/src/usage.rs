//! `usage`: tokens used by Claude Code and Codex, read from their own session files.
//! Port of the main path of the Go `wj usage` (project/app/model tables and list-price cost).
//! Not ported: OpenCode and Antigravity (SQLite), blocks, analytics, the overlay, and the
//! on-disk scan cache (this re-reads every file touched since the period starts).

use chrono::{DateTime, Duration, Utc};
use serde_json::Value;
use std::{
    collections::{BTreeMap, HashMap, HashSet},
    fs,
    io::{BufRead, BufReader},
    path::{Path, PathBuf},
    time::SystemTime,
};

#[derive(Clone, Debug, Default)]
pub struct Call {
    pub when: DateTime<Utc>,
    pub project: String,
    pub app: &'static str,
    pub model: String,
    pub input: i64,
    pub output: i64,
    pub cache_read: i64,
    pub cache_write: i64,
    pub cache_write_1h: i64,
}

// ───────────── prices ─────────────

#[derive(Clone, Copy, Default)]
struct Rates {
    input: f64,
    output: f64,
    read: f64,
    write5m: f64,
    write1h: f64,
}

#[derive(Clone, Copy, Default)]
struct Price {
    rates: Rates,
    long_from: i64,
    long: Rates,
}

const EMBEDDED_PRICES: &str = include_str!("../../../prices.json");

fn per_million(i: f64, o: f64, r: f64, w5: f64, w1: f64) -> Rates {
    let m = 1_000_000.0;
    Rates {
        input: i / m,
        output: o / m,
        read: r / m,
        write5m: w5 / m,
        write1h: w1 / m,
    }
}

/// Provider prefix, date snapshot and context tag are ignored; `5.5` and `5-5` are one name.
fn price_key(model: &str) -> String {
    let lower = model.trim().to_lowercase();
    let mut name = lower.rsplit('/').next().unwrap_or("").to_string();
    if let Some(i) = name.find('[') {
        name.truncate(i);
    }
    // -YYYYMMDD or -YYYY-MM-DD at the end
    let b = name.as_bytes();
    let digits = |s: &[u8]| s.iter().all(u8::is_ascii_digit);
    if b.len() > 9 && b[b.len() - 9] == b'-' && digits(&b[b.len() - 8..]) {
        name.truncate(b.len() - 9);
    } else if b.len() > 11
        && b[b.len() - 11] == b'-'
        && b[b.len() - 3] == b'-'
        && b[b.len() - 6] == b'-'
        && digits(&b[b.len() - 10..b.len() - 6])
    {
        name.truncate(b.len() - 11);
    }
    name.replace('.', "-")
}

fn parse_rates(e: &Value, base: Rates) -> Rates {
    let num = |k: &str, fallback: f64| {
        e.get(k)
            .and_then(Value::as_str)
            .and_then(|s| s.parse::<f64>().ok())
            .filter(|v| *v >= 0.0)
            .unwrap_or(fallback)
    };
    let input = num("prompt", base.input);
    let write = num("input_cache_write", input);
    Rates {
        input,
        output: num("completion", base.output),
        read: num("input_cache_read", input),
        write5m: write,
        write1h: num("input_cache_write_1h", write),
    }
}

fn load_prices(json: &str, into: &mut HashMap<String, Price>) -> Option<String> {
    let book: Value = serde_json::from_str(json).ok()?;
    for (id, e) in book.get("models")?.as_object()? {
        let rates = parse_rates(e, Rates::default());
        let mut p = Price {
            rates,
            ..Default::default()
        };
        if let Some(o) = e.get("overrides").and_then(|o| o.get(0)) {
            p.long_from = o
                .get("min_prompt_tokens")
                .and_then(Value::as_i64)
                .unwrap_or(0);
            p.long = parse_rates(o, rates);
        }
        into.insert(price_key(id), p);
    }
    book.get("asOf").and_then(Value::as_str).map(String::from)
}

pub struct Prices {
    map: HashMap<String, Price>,
    pub as_of: String,
}

impl Prices {
    /// The embedded list, then the saved list in `~/.wj/prices.json` on top of it, as the Go tool does.
    pub fn load(home: &Path) -> Prices {
        let mut map = HashMap::new();
        let mut as_of = load_prices(EMBEDDED_PRICES, &mut map).unwrap_or_default();
        // Not in OpenRouter's list: official list prices per million tokens.
        for (name, r) in [
            (
                "claude-mythos-5-1",
                per_million(10.0, 50.0, 0.25, 12.5, 20.0),
            ),
            ("claude-mythos-5", per_million(10.0, 50.0, 1.0, 12.5, 20.0)),
            ("claude-opus-4", per_million(15.0, 75.0, 1.5, 18.75, 30.0)),
            ("claude-sonnet-4", per_million(3.0, 15.0, 0.3, 3.75, 6.0)),
            ("claude-haiku-3-5", per_million(0.8, 4.0, 0.08, 1.0, 1.6)),
        ] {
            map.insert(
                price_key(name),
                Price {
                    rates: r,
                    ..Default::default()
                },
            );
        }
        if let Ok(saved) = fs::read_to_string(home.join(".wj/prices.json"))
            && let Some(d) = load_prices(&saved, &mut map)
            && d > as_of
        {
            as_of = d;
        }
        Prices { map, as_of }
    }

    fn of(&self, model: &str) -> Option<&Price> {
        let key = price_key(model);
        if let Some(p) = self.map.get(&key) {
            return Some(p);
        }
        // gemini-3.1-pro is sold as gemini-3.1-pro-preview; a guess for any other name would be a wrong number.
        key.starts_with("gemini-")
            .then(|| self.map.get(&format!("{key}-preview")))
            .flatten()
    }

    /// (cost in USD, priced?)
    pub fn cost(&self, c: &Call) -> (f64, bool) {
        let Some(p) = self.of(&c.model) else {
            return (0.0, false);
        };
        let r = if p.long_from > 0 && c.input + c.cache_read + c.cache_write > p.long_from {
            p.long
        } else {
            p.rates
        };
        let w1 = c.cache_write_1h.min(c.cache_write);
        let cost = c.input as f64 * r.input
            + c.output as f64 * r.output
            + c.cache_read as f64 * r.read
            + (c.cache_write - w1) as f64 * r.write5m
            + w1 as f64 * r.write1h;
        (cost, true)
    }
}

// ───────────── scanning ─────────────

/// Claude Code folders: every entry of CLAUDE_CONFIG_DIR, else `$XDG_CONFIG_HOME/claude` (if it has projects) and `~/.claude`.
fn claude_dirs(home: &Path) -> Vec<PathBuf> {
    let mut dirs: Vec<PathBuf> = Vec::new();
    let mut add = |d: PathBuf| {
        let d = if d.file_name().is_some_and(|n| n == "projects") {
            d.parent().map(Path::to_path_buf).unwrap_or(d)
        } else {
            d
        };
        if !dirs.iter().any(|x| {
            x.to_string_lossy()
                .eq_ignore_ascii_case(&d.to_string_lossy())
        }) {
            dirs.push(d);
        }
    };
    if let Ok(env) = std::env::var("CLAUDE_CONFIG_DIR")
        && !env.trim().is_empty()
    {
        env.split(',')
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .for_each(|s| add(PathBuf::from(s)));
        return dirs;
    }
    let config =
        std::env::var_os("XDG_CONFIG_HOME").map_or_else(|| home.join(".config"), PathBuf::from);
    if config.join("claude/projects").is_dir() {
        add(config.join("claude"));
    }
    add(home.join(".claude"));
    dirs
}

fn codex_dir(home: &Path) -> PathBuf {
    std::env::var_os("CODEX_HOME").map_or_else(|| home.join(".codex"), PathBuf::from)
}

fn jsonl_files(root: &Path, since: Option<SystemTime>, out: &mut Vec<PathBuf>) {
    for e in fs::read_dir(root).into_iter().flatten().flatten() {
        let p = e.path();
        if p.is_dir() {
            jsonl_files(&p, since, out);
        } else if p
            .extension()
            .is_some_and(|x| x.eq_ignore_ascii_case("jsonl"))
        {
            // A file untouched since the period began cannot hold a call in it.
            let old = since
                .zip(e.metadata().ok().and_then(|m| m.modified().ok()))
                .is_some_and(|(s, m)| m < s);
            if !old {
                out.push(p);
            }
        }
    }
}

/// The main repository's folder name, so every worktree of a repo is one project.
fn project_of(cwd: &str) -> String {
    let cwd = cwd.trim_start_matches(r"\\?\");
    if cwd.is_empty() {
        return "(không rõ)".into();
    }
    let last = |p: &str| {
        p.rsplit(['/', '\\'])
            .find(|s| !s.is_empty())
            .unwrap_or(p)
            .to_string()
    };
    let path = Path::new(cwd);
    if !path.is_absolute() {
        return last(cwd);
    }
    let mut dir = path;
    loop {
        let git = dir.join(".git");
        if let Ok(text) = fs::read_to_string(&git) {
            let line = text
                .trim()
                .trim_start_matches("gitdir:")
                .trim()
                .replace('\\', "/");
            return match line.rfind("/worktrees/") {
                Some(i) => last(line[..i].trim_end_matches("/.git").trim_end_matches(".git")),
                None => last(&dir.to_string_lossy()),
            };
        }
        if git.is_dir() {
            return last(&dir.to_string_lossy());
        }
        match dir.parent() {
            Some(p) => dir = p,
            None => return last(cwd),
        }
    }
}

fn when_of(v: &Value) -> Option<DateTime<Utc>> {
    DateTime::parse_from_rfc3339(v.as_str()?)
        .ok()
        .map(|d| d.with_timezone(&Utc))
}

fn n(v: &Value, k: &str) -> i64 {
    v.get(k).and_then(Value::as_i64).unwrap_or(0)
}

#[derive(Default)]
struct CodexTotals {
    input: i64,
    cached: i64,
    write: i64,
    output: i64,
}

fn codex_totals(v: &Value) -> CodexTotals {
    CodexTotals {
        input: n(v, "input_tokens"),
        cached: n(v, "cached_input_tokens"),
        write: n(v, "cache_write_input_tokens"),
        output: n(v, "output_tokens"),
    }
}

/// Every call in every Claude and Codex file touched since `since`, each reply counted once.
pub fn scan(home: &Path, since: Option<DateTime<Utc>>) -> Vec<Call> {
    let mtime: Option<SystemTime> = None; // TEMP no mtime shortcut
    let mut calls: Vec<Call> = Vec::new();
    let mut index: HashMap<String, usize> = HashMap::new();
    let mut put = |key: String, c: Call| match index.get(&key) {
        Some(&i) => calls[i] = c,
        None => {
            index.insert(key, calls.len());
            calls.push(c);
        }
    };
    let mut projects: HashMap<String, String> = HashMap::new();
    let mut project = |cwd: &str| {
        projects
            .entry(cwd.to_string())
            .or_insert_with(|| project_of(cwd))
            .clone()
    };

    let mut files = Vec::new();
    for d in claude_dirs(home) {
        jsonl_files(&d.join("projects"), mtime, &mut files);
    }
    for f in &files {
        let Ok(file) = fs::File::open(f) else {
            continue;
        };
        for line in BufReader::new(file).split(b'\n').map_while(Result::ok) {
            if !line.windows(7).any(|w| w == b"\"usage\"") {
                continue;
            }
            let Ok(v) = serde_json::from_slice::<Value>(&line) else {
                continue;
            };
            if v.get("type").and_then(Value::as_str) != Some("assistant") {
                continue;
            }
            let (Some(when), Some(msg)) = (v.get("timestamp").and_then(when_of), v.get("message"))
            else {
                continue;
            };
            let u = msg.get("usage").cloned().unwrap_or(Value::Null);
            let (input, output, read, write) = (
                n(&u, "input_tokens"),
                n(&u, "output_tokens"),
                n(&u, "cache_read_input_tokens"),
                n(&u, "cache_creation_input_tokens"),
            );
            if input + output + read + write == 0 {
                continue;
            }
            // A streamed reply repeats across lines; the message id counts each reply once.
            let key = [msg.get("id"), v.get("requestId")]
                .into_iter()
                .flatten()
                .filter_map(Value::as_str)
                .find(|s| !s.is_empty())
                .map(String::from)
                .unwrap_or_else(|| {
                    format!(
                        "{}\0{}",
                        f.display(),
                        v.get("uuid").and_then(Value::as_str).unwrap_or("")
                    )
                });
            put(
                format!("claude\0{key}"),
                Call {
                    when,
                    project: project(v.get("cwd").and_then(Value::as_str).unwrap_or("")),
                    app: "claude",
                    model: msg
                        .get("model")
                        .and_then(Value::as_str)
                        .unwrap_or("")
                        .into(),
                    input,
                    output,
                    cache_read: read,
                    cache_write: write,
                    cache_write_1h: u
                        .get("cache_creation")
                        .map_or(0, |c| n(c, "ephemeral_1h_input_tokens")),
                },
            );
        }
    }

    let mut files = Vec::new();
    for d in ["sessions", "archived_sessions"] {
        jsonl_files(&codex_dir(home).join(d), mtime, &mut files);
    }
    for f in &files {
        let Ok(file) = fs::File::open(f) else {
            continue;
        };
        let (mut cwd, mut model, mut has_records, mut last) =
            (String::new(), String::new(), false, CodexTotals::default());
        for line in BufReader::new(file).split(b'\n').map_while(Result::ok) {
            let has = |s: &str| line.windows(s.len()).any(|w| w == s.as_bytes());
            if !(has("\"session_meta\"")
                || has("\"turn_context\"")
                || has("\"token_usage_record\"")
                || has("\"token_count\""))
            {
                continue;
            }
            let Ok(v) = serde_json::from_slice::<Value>(&line) else {
                continue;
            };
            let p = v.get("payload").cloned().unwrap_or(Value::Null);
            if let Some(c) = p
                .get("cwd")
                .and_then(Value::as_str)
                .filter(|c| !c.is_empty())
            {
                cwd = c.into();
            }
            let kind = v.get("type").and_then(Value::as_str).unwrap_or("");
            if kind == "turn_context"
                && let Some(m) = p
                    .get("model")
                    .and_then(Value::as_str)
                    .filter(|m| !m.is_empty())
            {
                model = m.into();
            }
            let Some(when) = v.get("timestamp").and_then(when_of) else {
                continue;
            };
            // Cached tokens are not part of input, so the columns mean what Claude's mean.
            let call = |t: &CodexTotals, project: String, model: &str| {
                let input = (t.input - t.cached - t.write).max(0);
                Call {
                    when,
                    project,
                    app: "codex",
                    model: model.into(),
                    input,
                    output: t.output,
                    cache_read: t.cached,
                    cache_write: t.write,
                    cache_write_1h: 0,
                }
            };
            if kind == "token_usage_record" {
                has_records = true;
                let t = codex_totals(p.get("usage").unwrap_or(&Value::Null));
                let id = |k: &str| p.get(k).and_then(Value::as_str).unwrap_or("").to_string();
                put(
                    format!("codex\0{}\0{}", id("turn_id"), id("response_id")),
                    call(&t, project(&cwd), &model),
                );
            } else if kind == "event_msg"
                && p.get("type").and_then(Value::as_str) == Some("token_count")
                && !has_records
            {
                // Older Codex builds only write a running total.
                let total = codex_totals(
                    p.get("info")
                        .and_then(|i| i.get("total_token_usage"))
                        .unwrap_or(&Value::Null),
                );
                let diff = CodexTotals {
                    input: total.input - last.input,
                    cached: total.cached - last.cached,
                    write: total.write - last.write,
                    output: total.output - last.output,
                };
                if diff.input > 0 || diff.output > 0 {
                    last = total;
                    let ts = v.get("timestamp").and_then(Value::as_str).unwrap_or("");
                    put(
                        format!("codex\0{}\0{ts}", f.display()),
                        call(&diff, project(&cwd), &model),
                    );
                }
            }
        }
    }
    calls.retain(|c| since.is_none_or(|s| c.when >= s));
    calls
}

// ───────────── summary ─────────────

#[derive(Clone, Debug, Default)]
pub struct Row {
    pub project: String,
    pub app: String,
    pub model: String,
    pub calls: i64,
    pub input: i64,
    pub output: i64,
    pub cache_read: i64,
    pub cache_write: i64,
    pub total: i64,
    pub cost: f64,
    pub unpriced: i64,
}

impl Row {
    fn add(&mut self, c: &Call, prices: &Prices) {
        let (cost, priced) = prices.cost(c);
        self.cost += cost;
        let sum = c.input + c.output + c.cache_read + c.cache_write;
        if !priced {
            self.unpriced += sum;
        }
        self.calls += 1;
        self.input += c.input;
        self.output += c.output;
        self.cache_read += c.cache_read;
        self.cache_write += c.cache_write;
        self.total += sum;
    }
}

#[derive(Clone, Copy, PartialEq, Debug)]
pub enum By {
    Project,
    ProjectApp,
    ProjectModel,
    App,
    Model,
}

impl By {
    pub fn parse(s: &str) -> Option<By> {
        Some(match s {
            "project" => By::Project,
            "project-app" => By::ProjectApp,
            "project-model" => By::ProjectModel,
            "app" => By::App,
            "model" => By::Model,
            _ => return None,
        })
    }
    /// (project, app, model) columns shown.
    fn dims(self) -> (bool, bool, bool) {
        match self {
            By::Project => (true, false, false),
            By::ProjectApp => (true, true, false),
            By::ProjectModel => (true, false, true),
            By::App => (false, true, true),
            By::Model => (false, false, true),
        }
    }
}

pub fn summarize(
    calls: &[Call],
    by: By,
    project: &str,
    app: &str,
    prices: &Prices,
) -> (Vec<Row>, Row) {
    let (dp, da, dm) = by.dims();
    let mut groups: BTreeMap<(String, String, String), Row> = BTreeMap::new();
    let mut all = Row::default();
    for c in calls {
        if (!project.is_empty() && !c.project.eq_ignore_ascii_case(project))
            || (!app.is_empty() && !c.app.eq_ignore_ascii_case(app))
        {
            continue;
        }
        let key = (
            if dp { c.project.clone() } else { String::new() },
            if da { c.app.to_string() } else { String::new() },
            if dm { c.model.clone() } else { String::new() },
        );
        let g = groups.entry(key.clone()).or_insert_with(|| Row {
            project: key.0,
            app: key.1,
            model: key.2,
            ..Default::default()
        });
        g.add(c, prices);
        all.add(c, prices);
    }
    let mut list: Vec<Row> = groups.into_values().collect();
    // Most tokens first; ties by name, as the Go tool does.
    list.sort_by(|a, b| {
        b.total.cmp(&a.total).then_with(|| {
            format!("{}{}{}", a.project, a.app, a.model)
                .cmp(&format!("{}{}{}", b.project, b.app, b.model))
        })
    });
    (list, all)
}

pub fn group_digits(n: i64) -> String {
    let s = n.abs().to_string();
    let mut out = String::new();
    for (i, ch) in s.chars().enumerate() {
        if i > 0 && (s.len() - i).is_multiple_of(3) {
            out.push(',');
        }
        out.push(ch);
    }
    if n < 0 { format!("-{out}") } else { out }
}

/// "$12+" has tokens with no price on top, "?" has none priced at all.
pub fn cost_text(r: &Row) -> String {
    let mut suffix = "";
    if r.unpriced > 0 {
        if r.cost == 0.0 {
            return "?".into();
        }
        suffix = "+";
    }
    if r.cost == 0.0 {
        "$0".into()
    } else if r.cost < 0.01 {
        format!("<$0.01{suffix}")
    } else if r.cost < 100.0 {
        format!("${:.2}{suffix}", r.cost)
    } else {
        format!("${}{suffix}", group_digits((r.cost + 0.5) as i64))
    }
}

/// `since_hours`: the window; None = everything on this machine.
pub fn report(home: &Path, since_hours: Option<i64>, by: By, project: &str, app: &str) -> String {
    let since = since_hours.map(|h| Utc::now() - Duration::hours(h));
    let prices = Prices::load(home);
    let calls = scan(home, since);
    let (list, total) = summarize(&calls, by, project, app, &prices);
    let label = since_hours.map_or("toàn bộ".to_string(), |h| {
        format!("trong {}", short_window(h))
    });
    let mut out = format!("Token đã dùng ({label}; mọi agent đọc được trên máy này)\n\n");
    if total.calls == 0 {
        return out + "Không có lượt gọi nào trong khoảng này.\n";
    }
    let (dp, da, dm) = by.dims();
    let mut head: Vec<&str> = vec![];
    if dp {
        head.push("PROJECT")
    }
    if da {
        head.push("APP")
    }
    if dm {
        head.push("MODEL")
    }
    head.extend([
        "LƯỢT",
        "VÀO",
        "RA",
        "ĐỌC CACHE",
        "GHI CACHE",
        "TỔNG",
        "QUY ĐỔI",
    ]);
    let cells = |r: &Row, first: Option<&str>| -> Vec<String> {
        let mut v = vec![];
        let mut dims = vec![];
        if dp {
            dims.push(r.project.clone())
        }
        if da {
            dims.push(r.app.clone())
        }
        if dm {
            dims.push(r.model.clone())
        }
        for (i, d) in dims.into_iter().enumerate() {
            v.push(match first {
                Some(f) => {
                    if i == 0 {
                        f.to_string()
                    } else {
                        String::new()
                    }
                }
                None => d,
            });
        }
        v.extend([
            r.calls.to_string(),
            group_digits(r.input),
            group_digits(r.output),
            group_digits(r.cache_read),
            group_digits(r.cache_write),
            group_digits(r.total),
            cost_text(r),
        ]);
        v
    };
    let mut rows: Vec<Vec<String>> = list.iter().map(|r| cells(r, None)).collect();
    rows.push(cells(&total, Some("TỔNG")));
    let widths: Vec<usize> = (0..head.len())
        .map(|c| {
            rows.iter()
                .map(|r| r[c].chars().count())
                .chain([head[c].chars().count()])
                .max()
                .unwrap_or(0)
        })
        .collect();
    let line = |r: &[String]| {
        r.iter()
            .enumerate()
            .map(|(i, c)| format!("{c:>w$}", w = widths[i] + c.len() - c.chars().count()))
            .collect::<Vec<_>>()
            .join("  ")
            + "\n"
    };
    out += &line(&head.iter().map(|s| s.to_string()).collect::<Vec<_>>());
    for r in &rows {
        out += &line(r);
    }
    out += "\nVÀO = token prompt mới; ĐỌC CACHE thường rẻ hơn nhiều so với VÀO. App khác (OpenCode...) đo bằng: wj proxy usage\n";
    out += &format!(
        "QUY ĐỔI (USD) = nếu trả theo giá API niêm yết ngày {}. Không phải số tiền thật: gói Pro/Max là phí cố định, gateway có giá riêng.\n",
        prices.as_of
    );
    if total.unpriced > 0 {
        out += &format!(
            "Có {} token của model chưa có trong bảng giá, không được tính vào QUY ĐỔI (dấu + hoặc ?).\n",
            group_digits(total.unpriced)
        );
    }
    out
}

fn short_window(hours: i64) -> String {
    if hours >= 48 && hours.rem_euclid(24) == 0 {
        format!("{} ngày", hours / 24)
    } else {
        format!("{hours} giờ")
    }
}

pub fn used_files(home: &Path) -> HashSet<PathBuf> {
    let mut v = Vec::new();
    for d in claude_dirs(home) {
        jsonl_files(&d.join("projects"), None, &mut v);
    }
    v.into_iter().collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn call(model: &str, input: i64, output: i64, read: i64) -> Call {
        Call {
            when: Utc::now(),
            project: "p".into(),
            app: "claude",
            model: model.into(),
            input,
            output,
            cache_read: read,
            ..Default::default()
        }
    }

    #[test]
    fn model_names_match_ignoring_prefix_date_and_dots() {
        assert_eq!(price_key("cc/Claude-Opus-5.5"), "claude-opus-5-5");
        assert_eq!(price_key("claude-sonnet-4-20250514"), "claude-sonnet-4");
        assert_eq!(price_key("claude-opus-5-5[1m]"), "claude-opus-5-5");
    }

    #[test]
    fn digits_are_grouped_and_costs_say_what_they_leave_out() {
        assert_eq!(group_digits(1234567), "1,234,567");
        assert_eq!(group_digits(12), "12");
        let r = |cost, unpriced| Row {
            cost,
            unpriced,
            ..Default::default()
        };
        assert_eq!(cost_text(&r(0.0, 5)), "?");
        assert_eq!(cost_text(&r(12.345, 5)), "$12.35+");
        assert_eq!(cost_text(&r(0.001, 0)), "<$0.01");
        assert_eq!(cost_text(&r(1234.6, 0)), "$1,235");
    }

    #[test]
    fn an_unknown_model_is_unpriced_never_guessed() {
        let p = Prices::load(Path::new("/no/such/home"));
        assert!(!p.cost(&call("totally-unknown-model", 1, 1, 1)).1);
        let (list, total) = summarize(
            &[call("totally-unknown-model", 10, 5, 1)],
            By::Project,
            "",
            "",
            &p,
        );
        assert_eq!((list.len(), total.unpriced, total.total), (1, 16, 16));
    }

    #[test]
    fn rows_are_grouped_and_sorted_by_total() {
        let p = Prices::load(Path::new("/no/such/home"));
        let mut b = call("m", 1, 1, 1);
        b.project = "big".into();
        b.input = 100;
        let (list, total) = summarize(&[call("m", 1, 1, 1), b], By::Project, "", "", &p);
        assert_eq!(list[0].project, "big");
        assert_eq!(total.calls, 2);
    }
}
