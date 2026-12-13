package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const cliShellConfigID = "shell-config"

type cliToolSpec struct {
	ID         string
	Group      string
	GroupTitle string
	Name       string
	Commands   []string // commands checked via LookPath
	AppID      string   // optional link to appCatalog for extra path detection
	Note       string   // optional extra note shown beside status
	Uninstall  bool     // included in uninstall picker
	Install    bool     // included in install picker
}

func cliToolsFor(platform, action string) []cliToolSpec {
	var all []cliToolSpec
	if platform == "windows" {
		const (
			g1 = "Terminal & giao diện (PowerShell 5 + CMD)"
			g2 = "Tìm kiếm & xem file"
			g3 = "Lập trình"
			g4 = "Coding agent"
		)
		all = []cliToolSpec{
			{ID: "wt", Group: "1", GroupTitle: g1, Name: "Windows Terminal", Commands: []string{"wt"}, Install: true, Uninstall: true},
			{ID: "starship", Group: "1", GroupTitle: g1, Name: "Starship (prompt đẹp)", Commands: []string{"starship"}, Install: true, Uninstall: true},
			{ID: "nerd-font", Group: "1", GroupTitle: g1, Name: "Font JetBrainsMono Nerd", Install: true, Uninstall: true},
			{ID: "clink", Group: "1", GroupTitle: g1, Name: "Clink (CMD xịn hơn)", Commands: []string{"clink"}, Install: true, Uninstall: true},
			{ID: "fzf", Group: "1", GroupTitle: g1, Name: "fzf (tìm mờ Ctrl+R / Ctrl+T)", Commands: []string{"fzf"}, Install: true, Uninstall: true},
			{ID: "zoxide", Group: "1", GroupTitle: g1, Name: "zoxide (cd thông minh)", Commands: []string{"zoxide"}, Install: true, Uninstall: true},
			{ID: "pwsh", Group: "1", GroupTitle: g1, Name: "PowerShell 7 (bản cũ, không cần nữa)", Commands: []string{"pwsh"}, Install: false, Uninstall: true},

			{ID: "rg", Group: "2", GroupTitle: g2, Name: "ripgrep (rg)", Commands: []string{"rg"}, Install: true, Uninstall: true},
			{ID: "fd", Group: "2", GroupTitle: g2, Name: "fd", Commands: []string{"fd"}, Install: true, Uninstall: true},
			{ID: "bat", Group: "2", GroupTitle: g2, Name: "bat", Commands: []string{"bat"}, Install: true, Uninstall: true},
			{ID: "eza", Group: "2", GroupTitle: g2, Name: "eza (ls đẹp)", Commands: []string{"eza"}, Install: true, Uninstall: true},
			{ID: "jq", Group: "2", GroupTitle: g2, Name: "jq", Commands: []string{"jq"}, Install: true, Uninstall: true},
			{ID: "lazygit", Group: "2", GroupTitle: g2, Name: "lazygit", Commands: []string{"lazygit"}, Install: true, Uninstall: true},
			{ID: "delta", Group: "2", GroupTitle: g2, Name: "delta (git diff đẹp)", Commands: []string{"delta"}, Install: true, Uninstall: true},
			{ID: "btop", Group: "2", GroupTitle: g2, Name: "btop", Commands: []string{"btop"}, Install: true, Uninstall: true},
			{ID: "gh", Group: "2", GroupTitle: g2, Name: "GitHub CLI (gh)", Commands: []string{"gh"}, Install: true, Uninstall: true},

			{ID: "git", Group: "3", GroupTitle: g3, Name: "Git", Commands: []string{"git"}, Install: true, Uninstall: true},
			{ID: "fnm", Group: "3", GroupTitle: g3, Name: "fnm (Node.js LTS)", Commands: []string{"fnm"}, Install: true, Uninstall: true},
			{ID: "uv", Group: "3", GroupTitle: g3, Name: "uv (Python)", Commands: []string{"uv"}, Install: true, Uninstall: true},
			{ID: "nvim", Group: "3", GroupTitle: g3, Name: "Neovim", Commands: []string{"nvim"}, Install: true, Uninstall: true},
			{ID: "antigravity-ide", Group: "3", GroupTitle: g3, Name: "Antigravity IDE", Commands: []string{"antigravity-ide"}, AppID: "antigravity-ide", Install: true, Uninstall: true},
			{ID: "docker", Group: "3", GroupTitle: g3, Name: "Docker Desktop", Commands: []string{"docker"}, Note: "nặng ~1GB, cần WSL2", Install: true, Uninstall: true},

			{ID: "claude", Group: "4", GroupTitle: g4, Name: "Claude Code", Commands: []string{"claude"}, AppID: "claude", Install: true, Uninstall: true},
			{ID: "codex", Group: "4", GroupTitle: g4, Name: "Codex CLI", Commands: []string{"codex"}, AppID: "codex", Install: true, Uninstall: true},
			{ID: "agy", Group: "4", GroupTitle: g4, Name: "Antigravity CLI (agy)", Commands: []string{"agy"}, AppID: "antigravity", Install: true, Uninstall: true},
		}
	} else {
		const (
			g1 = "Terminal & giao diện"
			g2 = "Tìm kiếm & xem file"
			g3 = "Lập trình"
			g4 = "Coding agent"
		)
		all = []cliToolSpec{
			{ID: "starship", Group: "1", GroupTitle: g1, Name: "Starship (prompt đẹp)", Commands: []string{"starship"}, Install: true, Uninstall: true},
			{ID: "nerd-font", Group: "1", GroupTitle: g1, Name: "Font JetBrainsMono Nerd", Install: true, Uninstall: true},
			{ID: "fzf", Group: "1", GroupTitle: g1, Name: "fzf (tìm mờ Ctrl+R / Ctrl+T)", Commands: []string{"fzf"}, Install: true, Uninstall: true},
			{ID: "zoxide", Group: "1", GroupTitle: g1, Name: "zoxide (cd thông minh)", Commands: []string{"zoxide"}, Install: true, Uninstall: true},
			{ID: "zsh-autosuggestions", Group: "1", GroupTitle: g1, Name: "zsh gợi ý lệnh", Install: true, Uninstall: true},
			{ID: "zsh-syntax-highlighting", Group: "1", GroupTitle: g1, Name: "zsh tô màu lệnh", Install: true, Uninstall: true},

			{ID: "rg", Group: "2", GroupTitle: g2, Name: "ripgrep (rg)", Commands: []string{"rg"}, Install: true, Uninstall: true},
			{ID: "fd", Group: "2", GroupTitle: g2, Name: "fd", Commands: []string{"fd", "fdfind"}, Install: true, Uninstall: true},
			{ID: "bat", Group: "2", GroupTitle: g2, Name: "bat", Commands: []string{"bat", "batcat"}, Install: true, Uninstall: true},
			{ID: "eza", Group: "2", GroupTitle: g2, Name: "eza (ls đẹp)", Commands: []string{"eza"}, Install: true, Uninstall: true},
			{ID: "jq", Group: "2", GroupTitle: g2, Name: "jq", Commands: []string{"jq"}, Install: true, Uninstall: true},
			{ID: "lazygit", Group: "2", GroupTitle: g2, Name: "lazygit", Commands: []string{"lazygit"}, Install: true, Uninstall: true},
			{ID: "delta", Group: "2", GroupTitle: g2, Name: "delta (git diff đẹp)", Commands: []string{"delta"}, Install: true, Uninstall: true},
			{ID: "btop", Group: "2", GroupTitle: g2, Name: "btop", Commands: []string{"btop"}, Install: true, Uninstall: true},
			{ID: "gh", Group: "2", GroupTitle: g2, Name: "GitHub CLI (gh)", Commands: []string{"gh"}, Install: true, Uninstall: true},

			{ID: "git", Group: "3", GroupTitle: g3, Name: "Git", Commands: []string{"git"}, Install: true, Uninstall: false},
			{ID: "fnm", Group: "3", GroupTitle: g3, Name: "fnm (Node.js LTS)", Commands: []string{"fnm"}, Install: true, Uninstall: true},
			{ID: "uv", Group: "3", GroupTitle: g3, Name: "uv (Python)", Commands: []string{"uv"}, Install: true, Uninstall: true},
			{ID: "nvim", Group: "3", GroupTitle: g3, Name: "Neovim", Commands: []string{"nvim"}, Install: true, Uninstall: true},
			{ID: "antigravity-ide", Group: "3", GroupTitle: g3, Name: "Antigravity IDE", Commands: []string{"antigravity-ide", "antigravity"}, AppID: "antigravity-ide", Install: true, Uninstall: true},
			{ID: "docker", Group: "3", GroupTitle: g3, Name: "Docker", Commands: []string{"docker"}, Note: "nặng ~1GB", Install: true, Uninstall: false},

			{ID: "claude", Group: "4", GroupTitle: g4, Name: "Claude Code", Commands: []string{"claude"}, AppID: "claude", Install: true, Uninstall: true},
			{ID: "codex", Group: "4", GroupTitle: g4, Name: "Codex CLI", Commands: []string{"codex"}, AppID: "codex", Install: true, Uninstall: true},
			{ID: "agy", Group: "4", GroupTitle: g4, Name: "Antigravity CLI (agy)", Commands: []string{"agy"}, AppID: "antigravity", Install: true, Uninstall: true},
		}
	}
	var out []cliToolSpec
	for _, t := range all {
		if (action == "install" && t.Install) || (action == "uninstall" && t.Uninstall) {
			out = append(out, t)
		}
	}
	return out
}

func isCLIToolInstalled(tool cliToolSpec, home string) bool {
	for _, c := range tool.Commands {
		if _, err := exec.LookPath(c); err == nil {
			return true
		}
	}
	if tool.AppID != "" {
		if app, err := appByID(tool.AppID); err == nil && findApp(app, home) != "" {
			return true
		}
	}
	switch tool.ID {
	case "clink":
		if runtime.GOOS == "windows" {
			for _, envName := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
				if dir := os.Getenv(envName); dir != "" {
					if _, err := os.Stat(filepath.Join(dir, "clink", "clink.bat")); err == nil {
						return true
					}
				}
			}
		}
	case "nerd-font":
		return hasJetBrainsNerdFont(home)
	case "zsh-autosuggestions", "zsh-syntax-highlighting":
		for _, dir := range []string{"/opt/homebrew/share", "/usr/local/share", "/usr/share", "/usr/share/zsh/plugins"} {
			if _, err := os.Stat(filepath.Join(dir, tool.ID, tool.ID+".zsh")); err == nil {
				return true
			}
		}
	case "fnm":
		if _, err := os.Stat(filepath.Join(home, ".local", "share", "fnm", "fnm")); err == nil {
			return true
		}
	}
	return false
}

func hasJetBrainsNerdFont(home string) bool {
	var dirs []string
	switch runtime.GOOS {
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
		if winDir := os.Getenv("WINDIR"); winDir != "" {
			dirs = append(dirs, filepath.Join(winDir, "Fonts"))
		}
	case "darwin":
		dirs = append(dirs, filepath.Join(home, "Library", "Fonts"), "/Library/Fonts")
	default:
		dirs = append(dirs, filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".local", "share", "fonts", "JetBrainsMonoNerd"), "/usr/share/fonts")
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			low := strings.ToLower(e.Name())
			if strings.Contains(low, "jetbrains") && strings.Contains(low, "nerd") {
				return true
			}
		}
	}
	return false
}

func cliShellConfigLabel(platform, action string) string {
	if action == "uninstall" {
		if platform == "windows" {
			return "Xoá cấu hình shell (PowerShell 5 profile, Clink, git delta)"
		}
		return "Xoá cấu hình shell (.bashrc/.zshrc, fzf, git delta)"
	}
	if platform == "windows" {
		return "Cấu hình shell (PowerShell 5, PSReadLine, PSFzf, Clink, Windows Terminal, Git)"
	}
	return "Cấu hình shell (.bashrc/.zshrc, Starship, fzf, Git, Node LTS)"
}

func cliChecklistItems(platform, action, home string) []checkItem {
	tools := cliToolsFor(platform, action)
	items := make([]checkItem, 0, len(tools)+1)
	for _, t := range tools {
		installed := isCLIToolInstalled(t, home)
		note := "chưa cài"
		if installed {
			note = "đã cài"
		}
		if t.Note != "" {
			note += " · " + t.Note
		}
		items = append(items, checkItem{
			ID:        t.ID,
			Label:     t.Name,
			Note:      note,
			Group:     t.GroupTitle,
			Installed: installed,
		})
	}
	items = append(items, checkItem{
		ID:        cliShellConfigID,
		Label:     cliShellConfigLabel(platform, action),
		Note:      "mặc định bật",
		Group:     "Cấu hình shell",
		Checked:   true,
		Installed: action == "uninstall",
	})
	return items
}

func validateCLIItems(platform, action string, ids []string) ([]string, bool, error) {
	tools := cliToolsFor(platform, action)
	valid := map[string]bool{cliShellConfigID: true}
	var allPkgIDs []string
	for _, t := range tools {
		valid[t.ID] = true
		allPkgIDs = append(allPkgIDs, t.ID)
	}
	var pkgIDs []string
	configure := false
	hasExplicitConfig := false
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" {
			continue
		}
		if id == "all" {
			for _, pid := range allPkgIDs {
				if !contains(pkgIDs, pid) {
					pkgIDs = append(pkgIDs, pid)
				}
			}
			configure = true
			hasExplicitConfig = true
			continue
		}
		if id == "antigravity" {
			id = "agy"
		}
		if !valid[id] {
			return nil, false, errUnknownCLIItem(raw)
		}
		if id == cliShellConfigID {
			configure = true
			hasExplicitConfig = true
			continue
		}
		if !contains(pkgIDs, id) {
			pkgIDs = append(pkgIDs, id)
		}
	}
	// If the caller specified packages via -items without mentioning shell-config, keep config enabled by default.
	if !hasExplicitConfig && len(pkgIDs) > 0 {
		configure = true
	}
	return pkgIDs, configure, nil
}

func errUnknownCLIItem(id string) error {
	return &cliItemError{id: id}
}

type cliItemError struct{ id string }

func (e *cliItemError) Error() string {
	return "không có công cụ " + `"` + e.id + `"` + "; xem danh sách: wj tools list"
}
