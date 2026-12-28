//! `cargo xtask <task>`: the project's checks, in one place. CI, the git hook and people call the same tasks.
//! Structure from storytold/craft-anything `xtask` (MIT OR Apache-2.0, see ATTRIBUTION.md).

mod changes;
mod layers;
mod secrets;

use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode};

const HELP: &str = "cargo xtask <task>
  ci                 every check below, stops at the first failure
  layers             crates never draw, apps never depend on apps
  secrets [--history] refuse keys, private keys and home paths in what git would commit
  changes [--check|--clear]  gather .docs/changes/*.md for the release notes
  fmt                gofmt -w and cargo fmt
";

fn root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .map(Path::to_path_buf)
        .unwrap_or_default()
}

/// Run a program in `dir`, show a one-line step name, and say whether it passed.
fn step(name: &str, dir: &Path, program: &str, args: &[&str]) -> bool {
    println!("== {name}");
    match Command::new(program).args(args).current_dir(dir).status() {
        Ok(s) => s.success(),
        Err(e) => {
            eprintln!("can't run {program}: {e}");
            false
        }
    }
}

/// gofmt prints the files it would change and still exits 0.
fn gofmt_clean(dir: &Path) -> bool {
    println!("== gofmt -l");
    match Command::new("gofmt")
        .args(["-l", "."])
        .current_dir(dir)
        .output()
    {
        Ok(o) if o.stdout.is_empty() => true,
        Ok(o) => {
            eprint!("gofmt differs:\n{}", String::from_utf8_lossy(&o.stdout));
            false
        }
        Err(e) => {
            eprintln!("can't run gofmt: {e}");
            false
        }
    }
}

fn ci(r: &Path) -> bool {
    gofmt_clean(r)
        && step("go vet", r, "go", &["vet", "./..."])
        && step("go test", r, "go", &["test", "./..."])
        && step("cargo fmt", r, "cargo", &["fmt", "--all", "--check"])
        && step(
            "cargo clippy",
            r,
            "cargo",
            &[
                "clippy",
                "--workspace",
                "--all-targets",
                "--",
                "-D",
                "warnings",
            ],
        )
        && step(
            "cargo test",
            r,
            "cargo",
            &["test", "--workspace", "--quiet"],
        )
        && step(
            "tests of the scripts projects get",
            r,
            "node",
            &[
                "--test",
                ".tools/guard/guard.test.mjs",
                "kit/orca/task-table.test.mjs",
            ],
        )
        && layers::check(r)
        && secrets::secrets(r, false)
        && changes::run(r, &["--check".into()])
}

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let r = root();
    let ok = match args.first().map(String::as_str) {
        Some("ci") => ci(&r),
        Some("layers") => layers::check(&r),
        Some("secrets") => secrets::secrets(&r, args.iter().any(|a| a == "--history")),
        Some("changes") => changes::run(&r, &args[1..]),
        Some("fmt") => {
            step("gofmt", &r, "gofmt", &["-w", "."])
                && step("cargo fmt", &r, "cargo", &["fmt", "--all"])
        }
        _ => {
            print!("{HELP}");
            return ExitCode::from(2);
        }
    };
    if ok {
        ExitCode::SUCCESS
    } else {
        ExitCode::FAILURE
    }
}
