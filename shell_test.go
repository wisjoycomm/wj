package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultShellSaveLoadAndNormalize(t *testing.T) {
	home := t.TempDir()
	if got := loadDefaultShell(home); got != shellPowerShell {
		t.Fatalf("default shell = %q, want %q", got, shellPowerShell)
	}
	if err := saveDefaultShell(home, "CMD"); err != nil {
		t.Fatal(err)
	}
	if got := loadDefaultShell(home); got != shellCMD {
		t.Fatalf("saved shell = %q, want %q", got, shellCMD)
	}
	if _, err := normalizeDefaultShell("fish"); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
}

func TestUpdateWTDefaultProfileAndWhkdrcShell(t *testing.T) {
	dir := t.TempDir()
	wtPath := filepath.Join(dir, "settings.json")
	wtContent := `{
  // Windows Terminal settings
  "defaultProfile": "{61c54bbd-c2c6-5271-96e7-009a87ff44bf}",
  "profiles": {
    "list": [
      { "guid": "{61c54bbd-c2c6-5271-96e7-009a87ff44bf}", "name": "Windows PowerShell" },
      { "guid": "{0caa0dad-35be-5f56-a8ff-afceeeaa6101}", "name": "Command Prompt" }
    ]
  }
}
`
	if err := os.WriteFile(wtPath, []byte(wtContent), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err := updateWTDefaultProfile(wtPath, shellCMD)
	if err != nil || !ok {
		t.Fatalf("updateWTDefaultProfile cmd: ok=%v err=%v", ok, err)
	}
	updatedWT, _ := os.ReadFile(wtPath)
	if !strings.Contains(string(updatedWT), wtCMDGUID) || !strings.Contains(string(updatedWT), "// Windows Terminal settings") {
		t.Fatalf("WT settings not updated or comment lost:\n%s", updatedWT)
	}
	if _, err := os.Stat(wtPath + ".bak-wisjoy"); err != nil {
		t.Fatalf("expected backup file: %v", err)
	}

	whkdPath := filepath.Join(dir, "whkdrc")
	whkdOld := ".shell cmd\r\nalt + return            : start wt\r\nalt + q                 : komorebic close\r\n"
	if err := os.WriteFile(whkdPath, []byte(whkdOld), 0o600); err != nil {
		t.Fatal(err)
	}
	ok, err = updateWhkdrcShell(whkdPath, shellCMD)
	if err != nil || !ok {
		t.Fatalf("updateWhkdrcShell cmd: ok=%v err=%v", ok, err)
	}
	updatedWhkd, _ := os.ReadFile(whkdPath)
	text := string(updatedWhkd)
	if !strings.Contains(text, "start \"\" wt -p "+wtCMDGUID) || !strings.Contains(text, "alt + shift + return") || !strings.Contains(text, "Start-Process cmd -Verb RunAs") {
		t.Fatalf("whkdrc not updated for cmd:\n%s", text)
	}

	// Switch back to PowerShell 5.
	ok, err = updateWhkdrcShell(whkdPath, shellPowerShell)
	if err != nil || !ok {
		t.Fatalf("updateWhkdrcShell powershell: ok=%v err=%v", ok, err)
	}
	updatedWhkd, _ = os.ReadFile(whkdPath)
	text = string(updatedWhkd)
	if !strings.Contains(text, "start \"\" wt -p "+wtPowerShellGUID) || strings.Contains(text, wtCMDGUID) {
		t.Fatalf("whkdrc not switched back to powershell:\n%s", text)
	}
}

func TestUnifiedInstallAndUninstallItemsStructure(t *testing.T) {
	home := t.TempDir()
	items := buildUnifiedInstallItems("windows", home, func(appSpec, string) string { return "" })
	seen := map[string]bool{}
	hasShellDefault, hasWM, hasWSL, hasNetOpt := false, false, false, false
	for _, it := range items {
		if seen[it.ID] {
			t.Fatalf("duplicate item ID %q in unified install menu", it.ID)
		}
		seen[it.ID] = true
		switch it.ID {
		case setupShellDefaultID:
			hasShellDefault = true
			if !it.NoBulkSelect {
				t.Fatal("setupShellDefaultID must have NoBulkSelect")
			}
		case setupWMID:
			hasWM = true
		case setupWSLID:
			hasWSL = true
		case setupNetOptimizeID:
			hasNetOpt = true
		case "cli:claude", "cli:codex", "cli:agy", "cli:antigravity-ide":
			t.Fatalf("app %q should not be duplicated under cli tools", it.ID)
		}
	}
	if !hasShellDefault || !hasWM || !hasWSL || !hasNetOpt {
		t.Fatalf("missing Windows setup items: shell=%v wm=%v wsl=%v net=%v", hasShellDefault, hasWM, hasWSL, hasNetOpt)
	}

	unItems := buildUnifiedUninstallItems("windows", home)
	unSeen := map[string]bool{}
	for _, it := range unItems {
		unSeen[it.ID] = true
	}
	for _, want := range []string{unsetupShellConfigID, unsetupWMID, unsetupNetRevertID, "cli:pwsh"} {
		if !unSeen[want] {
			t.Fatalf("uninstall menu missing %q", want)
		}
	}
}

func TestAppsMenuOnlyHasInstallAndUninstall(t *testing.T) {
	var out bytes.Buffer
	if err := appsMenu(strings.NewReader("0\n"), &out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "1. Cài đặt") || !strings.Contains(text, "2. Gỡ cài đặt") || !strings.Contains(text, "Chọn [0-2]") {
		t.Fatalf("appsMenu should have only 2 items (Install & Uninstall):\n%s", text)
	}
}

func TestChecklistNoBulkSelectSkipsSetupOnAKey(t *testing.T) {
	items := []checkItem{
		{ID: "app:claude", Label: "Claude", Installed: false},
		{ID: setupWMID, Label: "Komorebi", NoBulkSelect: true},
	}
	keys := &sliceKeys{events: []keyEvent{
		{kind: keyRune, r: 'a'},
		{kind: keyEnter},
	}}
	got, err := checklistLoop(keys, &bytes.Buffer{}, items, checklistOptions{SelectMissingBy: true}, func() (int, int) { return 80, 20 })
	if err != nil || strings.Join(got, ",") != "app:claude" {
		t.Fatalf("got %v, err=%v; want [app:claude] only", got, err)
	}
}

func TestToolsShellFlagIsNotSavedWhenCancelled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	before := loadDefaultShell(home)
	var out bytes.Buffer
	if err := runToolkit([]string{"install", "cli", "-shell", "cmd", "-items", "rg"}, strings.NewReader("n\n"), &out); err != nil {
		t.Fatal(err)
	}
	if after := loadDefaultShell(home); after != before {
		t.Errorf("default shell changed to %s after a no", after)
	}
}
