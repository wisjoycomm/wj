//! `wj-setup check` prints the agent comparison. `wj-setup [DIR] [--stack go,rust] [--orca] [--apply]`: the app's Setup screen without a window.
//! Without --apply it only reports, and exits 1 when something is left to do (usable in CI).
use std::{path::PathBuf, process::ExitCode};
use wj_core::{STACKS, Step, detect, has_orca, old_calls, steps};

/// `apps list` | `apps install|update NAMES [-dry-run]`, the same as `wj apps`.
fn apps(a: &[String]) -> ExitCode {
    let home = std::env::var_os(if cfg!(windows) { "USERPROFILE" } else { "HOME" })
        .map(PathBuf::from)
        .unwrap_or_default();
    match a.first().map(String::as_str) {
        None | Some("list") | Some("status") => print!("{}", wj_core::apps::list_text(&home)),
        Some(v @ ("install" | "update")) if a.len() >= 2 => {
            match wj_core::apps::install_text(v, &a[1], a.iter().any(|x| x == "-dry-run"), &home) {
                Ok(t) => print!("{t}"),
                Err(t) => {
                    eprint!("{t}");
                    return ExitCode::FAILURE;
                }
            }
        }
        _ => {
            eprintln!("usage: wj-setup apps list | apps install|update NAMES [-dry-run]");
            return ExitCode::from(2);
        }
    }
    ExitCode::SUCCESS
}

/// `usage [-since 24h|-all] [-by project-app] [-project P] [-app claude]`, the table of `wj usage`.
fn usage(a: &[String]) -> ExitCode {
    let home = std::env::var_os(if cfg!(windows) { "USERPROFILE" } else { "HOME" })
        .map(PathBuf::from)
        .unwrap_or_default();
    let (mut hours, mut by, mut project, mut app) = (
        Some(24),
        wj_core::usage::By::ProjectApp,
        String::new(),
        String::new(),
    );
    let mut it = a.iter();
    while let Some(x) = it.next() {
        match x.as_str() {
            "-all" | "--all" => hours = None,
            "-since" | "--since" => match it
                .next()
                .and_then(|v| v.strip_suffix('h'))
                .and_then(|v| v.parse().ok())
            {
                Some(h) => hours = Some(h),
                None => {
                    eprintln!("wj-setup usage: -since needs hours, e.g. 24h or 168h");
                    return ExitCode::from(2);
                }
            },
            "-by" | "--by" => match it.next().and_then(|v| wj_core::usage::By::parse(v)) {
                Some(b) => by = b,
                None => {
                    eprintln!("wj-setup usage: -by project|project-app|project-model|app|model");
                    return ExitCode::from(2);
                }
            },
            "-project" | "--project" => project = it.next().cloned().unwrap_or_default(),
            "-app" | "--app" => app = it.next().cloned().unwrap_or_default(),
            other => {
                eprintln!("wj-setup usage: unknown option {other}");
                return ExitCode::from(2);
            }
        }
    }
    print!(
        "{}",
        wj_core::usage::report(&home, hours, by, &project, &app)
    );
    ExitCode::SUCCESS
}

fn main() -> ExitCode {
    let argv: Vec<String> = std::env::args().skip(1).collect();
    if argv.first().map(String::as_str) == Some("usage") {
        return usage(&argv[1..]);
    }
    if argv.first().map(String::as_str) == Some("apps") {
        return apps(&argv[1..]);
    }
    if std::env::args().nth(1).as_deref() == Some("check") {
        print!("{}", wj_core::check::run_here());
        return ExitCode::SUCCESS;
    }
    let mut dir = PathBuf::from(".");
    let (mut apply, mut orca, mut chosen) = (false, false, None::<Vec<String>>);
    let mut args = std::env::args().skip(1);
    while let Some(a) = args.next() {
        match a.as_str() {
            "--apply" => apply = true,
            "--orca" => orca = true,
            "--stack" => {
                chosen = args
                    .next()
                    .map(|s| s.split(',').map(String::from).collect())
            }
            "-h" | "--help" => {
                println!(
                    "wj-setup [DIR] [--stack go,rust] [--orca] [--apply]  (default: report only)\n\
                     --apply  do what is left; creates DIR and its git repo when needed, and takes out\n\
                     \x20        the parts of wj 0.2.26 or older (moved to .tmp/wj-old-kit/)\n\
                     --orca   add orca-orchestrator: a short task table and one Orca tab per task\n\
                     stacks:  {}",
                    STACKS.map(|s| s.0).join(", ")
                );
                return ExitCode::SUCCESS;
            }
            _ if a.starts_with('-') => {
                eprintln!("wj-setup: unknown option {a}");
                return ExitCode::from(2);
            }
            _ => dir = PathBuf::from(a),
        }
    }
    if let Some(bad) = chosen
        .iter()
        .flatten()
        .find(|c| !STACKS.iter().any(|s| s.0 == c.as_str()))
    {
        eprintln!("wj-setup: unknown stack {bad}");
        return ExitCode::from(2);
    }
    if apply && let Err(e) = std::fs::create_dir_all(&dir) {
        eprintln!("wj-setup: {}: {e}", dir.display());
        return ExitCode::FAILURE;
    }
    if !dir.is_dir() {
        eprintln!("wj-setup: {} is not a folder", dir.display());
        return ExitCode::from(2);
    }
    let found = detect(&dir);
    let stacks: Vec<&str> = STACKS
        .iter()
        .map(|s| s.0)
        .filter(|id| match &chosen {
            Some(c) => c.iter().any(|x| x == id),
            None => found.contains(id),
        })
        .collect();
    let list = steps(&dir, &stacks, orca || has_orca(&dir));
    let mut pending = 0;
    for s in &list {
        let ok = s.done(&dir);
        if !ok {
            pending += 1;
            if apply && let Err(e) = Step::apply(s, &dir) {
                eprintln!("wj-setup: {e}");
                return ExitCode::FAILURE;
            }
        }
        let state = match (ok, apply) {
            (true, _) => "ok  ",
            (false, true) => "done",
            (false, false) => "todo",
        };
        println!("{state} {}", s.label());
    }
    match (pending, apply) {
        (0, _) => println!("\nĐã đủ, tool không còn gì để làm."),
        (n, true) => println!("\nXong: tool vừa làm {n} việc."),
        (n, false) => println!("\nCòn {n} việc, chưa đổi gì. Thêm --apply để tool tự làm."),
    }
    let left = if apply { old_calls(&dir) } else { vec![] };
    if !left.is_empty() {
        println!("\nCác dòng này còn gọi lệnh wj đã bỏ, cần sửa tay:");
        left.iter().for_each(|line| println!("  {line}"));
    }
    if pending > 0 && !apply {
        return ExitCode::FAILURE;
    }
    ExitCode::SUCCESS
}
