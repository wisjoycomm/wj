package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tailscale/hujson"
)

const (
	shellPowerShell = "powershell"
	shellCMD        = "cmd"

	wtPowerShellGUID = "{61c54bbd-c2c6-5271-96e7-009a87ff44bf}"
	wtCMDGUID        = "{0caa0dad-35be-5f56-a8ff-afceeeaa6101}"
)

func normalizeDefaultShell(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "powershell", "ps", "ps5", "powershell5", "pwsh":
		return shellPowerShell, nil
	case "cmd", "command", "command-prompt":
		return shellCMD, nil
	default:
		return "", fmt.Errorf("shell %q không hợp lệ; chọn powershell hoặc cmd", value)
	}
}

func defaultShellLabel(shell string) string {
	if shell == shellCMD {
		return "CMD (Command Prompt)"
	}
	return "PowerShell 5"
}

func defaultShellPath(home string) string {
	return filepath.Join(stateDir(home), "default-shell")
}

func loadDefaultShell(home string) string {
	data, err := os.ReadFile(defaultShellPath(home))
	if err != nil {
		return shellPowerShell
	}
	if s, err := normalizeDefaultShell(string(data)); err == nil {
		return s
	}
	return shellPowerShell
}

func saveDefaultShell(home, shell string) error {
	s, err := normalizeDefaultShell(shell)
	if err != nil {
		return err
	}
	path := defaultShellPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(s+"\n"), 0o600)
}

func wtGUIDForShell(shell string) string {
	if shell == shellCMD {
		return wtCMDGUID
	}
	return wtPowerShellGUID
}

func komorebiTerminalLines(shell string) (normalLine, adminLine string) {
	guid := wtGUIDForShell(shell)
	fallback := "powershell"
	if shell == shellCMD {
		fallback = "cmd"
	}
	normalLine = fmt.Sprintf("alt + return            : start \"\" wt -p %s", guid)
	adminLine = fmt.Sprintf(`alt + shift + return    : start /b "" powershell -NoProfile -WindowStyle Hidden -Command "if (Get-Command wt -ErrorAction SilentlyContinue) { Start-Process wt -ArgumentList '-p','%s' -Verb RunAs -ErrorAction SilentlyContinue } else { Start-Process %s -Verb RunAs -ErrorAction SilentlyContinue }"`, guid, fallback)
	return normalLine, adminLine
}

// updateWTDefaultProfile updates defaultProfile in a Windows Terminal settings.json file
// when that profile GUID exists in profiles.list. Returns true if the file was updated.
func updateWTDefaultProfile(path, shell string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	std, err := hujson.Standardize(append([]byte(nil), raw...))
	if err != nil {
		return false, err
	}
	var doc struct {
		Profiles struct {
			List []struct {
				GUID string `json:"guid"`
			} `json:"list"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(std, &doc); err != nil {
		return false, err
	}
	guid := wtGUIDForShell(shell)
	hasProfile := false
	for _, p := range doc.Profiles.List {
		if strings.EqualFold(p.GUID, guid) {
			hasProfile = true
			break
		}
	}
	if !hasProfile {
		return false, nil
	}
	val, err := hujson.Parse(raw)
	if err != nil {
		return false, err
	}
	patch := fmt.Sprintf(`[{"op":"replace","path":"/defaultProfile","value":%q}]`, guid)
	if err := val.Patch([]byte(patch)); err != nil {
		patchAdd := fmt.Sprintf(`[{"op":"add","path":"/defaultProfile","value":%q}]`, guid)
		if err2 := val.Patch([]byte(patchAdd)); err2 != nil {
			return false, err2
		}
	}
	_ = os.WriteFile(path+".bak-wisjoy", raw, 0o600)
	if err := os.WriteFile(path, val.Pack(), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

// updateWhkdrcShell updates the Alt+Enter and Alt+Shift+Enter bindings in ~/.config/whkdrc
// to match the chosen default shell. Returns true if the file existed and was updated.
func updateWhkdrcShell(path, shell string) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	text := string(raw)
	sep := "\n"
	if strings.Contains(text, "\r\n") {
		sep = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	normalLine, adminLine := komorebiTerminalLines(shell)

	foundNormal, foundAdmin := false, false
	outLines := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		trim := strings.TrimSpace(strings.ToLower(line))
		switch {
		case strings.HasPrefix(trim, "alt + return") && strings.Contains(trim, ":"):
			outLines = append(outLines, normalLine)
			foundNormal = true
		case strings.HasPrefix(trim, "alt + shift + return") && strings.Contains(trim, ":"):
			outLines = append(outLines, adminLine)
			foundAdmin = true
		default:
			outLines = append(outLines, line)
		}
	}
	if !foundNormal {
		return false, nil
	}
	if !foundAdmin {
		inserted := make([]string, 0, len(outLines)+1)
		for _, line := range outLines {
			inserted = append(inserted, line)
			if line == normalLine {
				inserted = append(inserted, adminLine)
			}
		}
		outLines = inserted
	}
	_ = os.WriteFile(path+".bak-wisjoy", raw, 0o600)
	if err := os.WriteFile(path, []byte(strings.Join(outLines, sep)), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func windowsTerminalSettingsPaths(home string) []string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(home, "AppData", "Local")
	}
	return []string{
		filepath.Join(local, "Packages", "Microsoft.WindowsTerminal_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(local, "Packages", "Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe", "LocalState", "settings.json"),
		filepath.Join(local, "Microsoft", "Windows Terminal", "settings.json"),
	}
}

func applyDefaultShell(home, shell string, out io.Writer) error {
	s, err := normalizeDefaultShell(shell)
	if err != nil {
		return err
	}
	if err := saveDefaultShell(home, s); err != nil {
		return err
	}
	fmt.Fprintf(out, "Đã đặt shell mặc định: %s\n", defaultShellLabel(s))

	if runtime.GOOS != "windows" {
		return nil
	}

	wtUpdated := false
	for _, p := range windowsTerminalSettingsPaths(home) {
		ok, err := updateWTDefaultProfile(p, s)
		if err != nil {
			fmt.Fprintf(out, "  Windows Terminal (%s): không cập nhật được (%v)\n", p, err)
			continue
		}
		if ok {
			wtUpdated = true
		}
	}
	if wtUpdated {
		fmt.Fprintf(out, "  Windows Terminal: đã đổi profile mặc định sang %s\n", defaultShellLabel(s))
	}

	whkdrc := filepath.Join(home, ".config", "whkdrc")
	if ok, err := updateWhkdrcShell(whkdrc, s); err != nil {
		fmt.Fprintf(out, "  Komorebi (whkdrc): không cập nhật được (%v)\n", err)
	} else if ok {
		fmt.Fprintf(out, "  Komorebi (whkdrc): đã đổi Alt+Enter / Alt+Shift+Enter sang %s\n", defaultShellLabel(s))
		reloadWhkdIfRunning(out)
	}
	return nil
}

func reloadWhkdIfRunning(out io.Writer) {
	if runtime.GOOS != "windows" {
		return
	}
	if _, err := exec.LookPath("whkd"); err != nil {
		return
	}
	// Only restart whkd if it is already running.
	check := exec.Command("tasklist", "/FI", "IMAGENAME eq whkd.exe", "/NH")
	b, err := check.Output()
	if err != nil || !strings.Contains(strings.ToLower(string(b)), "whkd.exe") {
		return
	}
	_ = exec.Command("taskkill", "/f", "/im", "whkd.exe").Run()
	if err := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", "Start-Process whkd -WindowStyle Hidden").Run(); err == nil {
		fmt.Fprintln(out, "  Komorebi (whkd): đã nạp lại phím tắt mới.")
	} else {
		fmt.Fprintln(out, "  Komorebi: bấm Alt+Shift+C để nạp lại phím tắt mới.")
	}
}

func pickDefaultShell(input io.Reader, out io.Writer) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cur := loadDefaultShell(home)
	def := 1
	if cur == shellCMD {
		def = 2
	}
	picked, err := pickOne(
		input,
		out,
		fmt.Sprintf("Chọn shell mặc định (hiện tại: %s; áp dụng cho Windows Terminal và Komorebi):", defaultShellLabel(cur)),
		[]string{shellPowerShell, shellCMD},
		[]string{
			"Windows PowerShell 5.1 (có sẵn trong Windows, PSReadLine, PSFzf, Starship)",
			"Command Prompt — CMD (nhanh, dùng kèm Clink + Starship)",
		},
		def,
	)
	if err != nil || picked == "" {
		return "", err
	}
	if err := applyDefaultShell(home, picked, out); err != nil {
		return "", err
	}
	return picked, nil
}

func runToolsShell(args []string, input io.Reader, out io.Writer) error {
	if runtime.GOOS != "windows" && len(args) == 0 {
		home, _ := os.UserHomeDir()
		fmt.Fprintf(out, "Shell mặc định đã lưu (dùng cho Windows): %s\n", defaultShellLabel(loadDefaultShell(home)))
		return nil
	}
	if len(args) == 0 {
		_, err := pickDefaultShell(input, out)
		return err
	}
	if len(args) > 1 {
		return errors.New("cách dùng: wj tools shell [powershell|cmd]")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return applyDefaultShell(home, args[0], out)
}
