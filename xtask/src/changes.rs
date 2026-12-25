//! `changes [--check|--clear]`: one note per user-visible change in `.docs/changes/<branch>.md`.
//! Plain `changes` prints a "Changes you'll notice" section for the release notes;
//! `--check` only validates the notes; `--clear` deletes them after a release.
//! Idea and note format from storytold/craft-anything (MIT OR Apache-2.0, see ATTRIBUTION.md).

use std::fs;
use std::path::{Path, PathBuf};

const DIR: &str = ".docs/changes";
const PARTS: [&str; 3] = ["What changed:", "Why:", "How to change it back:"];

fn notes(root: &Path) -> Vec<PathBuf> {
    let mut v: Vec<PathBuf> = fs::read_dir(root.join(DIR))
        .into_iter()
        .flatten()
        .flatten()
        .map(|e| e.path())
        .filter(|p| {
            p.extension().is_some_and(|e| e == "md")
                && p.file_name().is_some_and(|n| n != "README.md")
        })
        .collect();
    v.sort();
    v
}

/// The title, or what is wrong with the note.
fn parse(text: &str) -> Result<String, String> {
    let title = text
        .lines()
        .next()
        .and_then(|l| l.strip_prefix("# "))
        .map(str::trim)
        .filter(|t| !t.is_empty())
        .ok_or("first line must be `# <title>`")?;
    for p in PARTS {
        if !text.lines().any(|l| l.trim_start().starts_with(p)) {
            return Err(format!("missing `{p}`"));
        }
    }
    Ok(title.to_string())
}

pub fn run(root: &Path, args: &[String]) -> bool {
    let files = notes(root);
    let mut bad = false;
    let mut out = String::new();
    for f in &files {
        let name = f.file_name().unwrap_or_default().to_string_lossy();
        let text = fs::read_to_string(f).unwrap_or_default();
        match parse(&text) {
            Ok(title) => out.push_str(&format!(
                "### {title}\n\n{}\n\n",
                text.lines().skip(1).collect::<Vec<_>>().join("\n").trim()
            )),
            Err(e) => {
                eprintln!("changes: {name}: {e}");
                bad = true;
            }
        }
    }
    if bad {
        return false;
    }
    if args.iter().any(|a| a == "--clear") {
        files.iter().for_each(|f| drop(fs::remove_file(f)));
        println!("changes: cleared {} note(s)", files.len());
    } else if args.iter().any(|a| a == "--check") {
        println!("changes: ok ({} note(s))", files.len());
    } else if out.is_empty() {
        println!("changes: no notes");
    } else {
        print!("## Changes you'll notice\n\n{out}");
    }
    true
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_note_needs_a_title_and_all_three_parts() {
        let ok = "# Title\n\nWhat changed: a\nWhy: b\nHow to change it back: c\n";
        assert_eq!(parse(ok).unwrap(), "Title");
        assert!(parse("What changed: a\nWhy: b\nHow to change it back: c").is_err());
        assert!(
            parse(&ok.replace("Why: b\n", ""))
                .unwrap_err()
                .contains("Why:")
        );
    }
}
