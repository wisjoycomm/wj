//! `layers`: the dependency rules, checked from the Cargo.toml files.
//!   crates/*  never use a UI library (eframe, egui, rfd): only apps/* draw.
//!   apps/*    never depend on another app.
//! Idea from storytold/craft-anything `xtask layers` (MIT OR Apache-2.0, see ATTRIBUTION.md).

use std::fs;
use std::path::Path;

const UI: [&str; 4] = ["eframe", "egui", "rfd", "winit"];

/// Names of the keys under [dependencies] (and dev/build) in a Cargo.toml.
fn deps(toml: &str) -> Vec<String> {
    let mut on = false;
    let mut v = Vec::new();
    for line in toml.lines().map(str::trim) {
        if line.starts_with('[') {
            on = line.contains("dependencies");
        } else if on && let Some((k, _)) = line.split_once('=') {
            v.push(k.trim().to_string());
        }
    }
    v
}

fn package(toml: &str) -> String {
    toml.lines()
        .find_map(|l| l.trim().strip_prefix("name = "))
        .map(|n| n.trim_matches('"').to_string())
        .unwrap_or_default()
}

pub fn check(root: &Path) -> bool {
    let list = |d: &str| -> Vec<(String, String)> {
        fs::read_dir(root.join(d))
            .into_iter()
            .flatten()
            .flatten()
            .filter_map(|e| fs::read_to_string(e.path().join("Cargo.toml")).ok())
            .map(|t| (package(&t), t))
            .collect()
    };
    let (crates, apps) = (list("crates"), list("apps"));
    let app_names: Vec<&str> = apps.iter().map(|a| a.0.as_str()).collect();
    let mut bad = false;
    for (name, toml) in &crates {
        for d in deps(toml).iter().filter(|d| UI.contains(&d.as_str())) {
            eprintln!("layers: crate {name} uses {d}; only apps/* may draw");
            bad = true;
        }
    }
    for (name, toml) in &apps {
        for d in deps(toml)
            .iter()
            .filter(|d| app_names.contains(&d.as_str()))
        {
            eprintln!("layers: app {name} depends on app {d}");
            bad = true;
        }
    }
    if !bad {
        println!("layers: ok ({} crates, {} apps)", crates.len(), apps.len());
    }
    !bad
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn finds_dependency_names() {
        let t = "[package]\nname = \"x\"\n[dependencies]\neframe = \"0.31\"\nwj-core = { path = \"a\" }\n[features]\nui = []";
        assert_eq!(deps(t), ["eframe", "wj-core"]);
        assert_eq!(package(t), "x");
    }
}
