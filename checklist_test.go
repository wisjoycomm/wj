package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

type sliceKeys struct {
	events []keyEvent
	idx    int
}

func (k *sliceKeys) next(time.Duration) (keyEvent, bool) {
	if k.idx >= len(k.events) {
		return keyEvent{kind: keyEOF}, true
	}
	ev := k.events[k.idx]
	k.idx++
	return ev, true
}

func TestChecklistLoopMultiTickAndConfirm(t *testing.T) {
	items := []checkItem{
		{ID: "claude", Label: "Claude Code", Group: "Agents", Installed: true},
		{ID: "codex", Label: "Codex CLI", Group: "Agents", Installed: false},
		{ID: "orca", Label: "Orca", Group: "Apps", Installed: false},
	}
	// Try Enter with nothing ticked (must stay open), then move down, tick codex, move down, tick orca, Enter.
	keys := &sliceKeys{events: []keyEvent{
		{kind: keyEnter},
		{kind: keyDown},
		{kind: keyRune, r: ' '},
		{kind: keyDown},
		{kind: keyRune, r: 'x'},
		{kind: keyEnter},
	}}
	var out bytes.Buffer
	got, err := checklistLoop(keys, &out, items, checklistOptions{Title: "Test", ActionLabel: "cài", SelectMissingBy: true}, func() (int, int) { return 80, 20 })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Join(got, ",") != "codex,orca" {
		t.Fatalf("got %v, want [codex orca]", got)
	}
	if !strings.Contains(out.String(), "Chưa tick mục nào") {
		t.Fatalf("expected empty-enter notice in output")
	}
}

func TestChecklistLoopToggleAllGroupClearAndCancel(t *testing.T) {
	items := []checkItem{
		{ID: "wt", Label: "Windows Terminal", Group: "G1", Installed: true},
		{ID: "starship", Label: "Starship", Group: "G1", Installed: false},
		{ID: "rg", Label: "ripgrep", Group: "G2", Installed: false},
	}
	// Press 'a' -> ticks only uninstalled (starship, rg).
	keys := &sliceKeys{events: []keyEvent{
		{kind: keyRune, r: 'a'},
		{kind: keyEnter},
	}}
	got, err := checklistLoop(keys, io.Discard, items, checklistOptions{SelectMissingBy: true}, func() (int, int) { return 80, 20 })
	if err != nil || strings.Join(got, ",") != "starship,rg" {
		t.Fatalf("toggle missing: got %v, err=%v", got, err)
	}

	// Press 'g' on cursor 0 (G1) -> ticks wt and starship only.
	keys = &sliceKeys{events: []keyEvent{
		{kind: keyRune, r: 'g'},
		{kind: keyEnter},
	}}
	got, err = checklistLoop(keys, io.Discard, items, checklistOptions{SelectMissingBy: true}, func() (int, int) { return 80, 20 })
	if err != nil || strings.Join(got, ",") != "wt,starship" {
		t.Fatalf("toggle group: got %v, err=%v", got, err)
	}

	// Press 'g', then 'c' (clear), then 'q' (cancel).
	keys = &sliceKeys{events: []keyEvent{
		{kind: keyRune, r: 'g'},
		{kind: keyRune, r: 'c'},
		{kind: keyRune, r: 'q'},
	}}
	if _, err := checklistLoop(keys, io.Discard, items, checklistOptions{}, func() (int, int) { return 80, 20 }); !errors.Is(err, errCancelled) {
		t.Fatalf("cancel got err=%v, want errCancelled", err)
	}

	// Small viewport scrolling still confirms last item.
	keys = &sliceKeys{events: []keyEvent{
		{kind: keyEnd},
		{kind: keyRune, r: ' '},
		{kind: keyEnter},
	}}
	got, err = checklistLoop(keys, io.Discard, items, checklistOptions{}, func() (int, int) { return 60, 8 })
	if err != nil || strings.Join(got, ",") != "rg" {
		t.Fatalf("small viewport: got %v, err=%v", got, err)
	}
}

func TestAppsInstallInteractiveSelectionAndDryRun(t *testing.T) {
	var installed []string
	m := appManager{
		home: t.TempDir(),
		find: func(a appSpec, _ string) string {
			if a.ID == "claude" {
				return "/already/claude"
			}
			return ""
		},
		install: func(a appSpec, _ installPlan, _ io.Reader, _ io.Writer) error {
			installed = append(installed, a.ID)
			return nil
		},
	}
	var out bytes.Buffer
	// Select items 2 (codex) and 8 (orca) via non-TTY fallback on "apps install" with no IDs.
	if err := m.run([]string{"install"}, strings.NewReader("2 8\n"), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Join(installed, ",") != "codex,orca" {
		t.Fatalf("installed %v, want codex,orca", installed)
	}

	// Dry run with interactive selection must not install.
	installed = nil
	out.Reset()
	if err := m.run([]string{"install", "-dry-run"}, strings.NewReader("2 3\n"), &out); err != nil {
		t.Fatal(err)
	}
	if len(installed) != 0 || !strings.Contains(out.String(), "Dry run") {
		t.Fatalf("dry run installed %v, out=%s", installed, out.String())
	}

	// Cancel with 0 returns errCancelled.
	if err := m.run([]string{"install"}, strings.NewReader("0\n"), io.Discard); !errors.Is(err, errCancelled) {
		t.Fatalf("expected errCancelled, got %v", err)
	}
}

func TestToolkitPerItemFlagsAndInteractiveCancel(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)

	var out bytes.Buffer
	if err := runToolkit([]string{"install", "cli", "-items", "rg,git", "-dry-run"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Selected CLI items: rg, git, shell-config") || !strings.Contains(out.String(), "Dry run") {
		t.Fatalf("unexpected dry-run output:\n%s", out.String())
	}

	// Config-only selection works.
	out.Reset()
	if err := runToolkit([]string{"install", "cli", "-items", "shell-config", "-dry-run"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Selected CLI items: shell-config") {
		t.Fatalf("unexpected config-only output:\n%s", out.String())
	}

	// Invalid item / conflicting flags / non-cli module rejected.
	for _, args := range [][]string{
		{"install", "cli", "-items", "nonexistent"},
		{"install", "cli", "-items", "rg", "-groups", "1"},
		{"install", "wm", "-items", "rg"},
	} {
		if err := runToolkit(args, strings.NewReader(""), io.Discard); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}

	// Interactive CLI cancel with 0 returns errCancelled without extracting.
	if err := runToolkit([]string{"install", "cli"}, strings.NewReader("0\n"), io.Discard); !errors.Is(err, errCancelled) {
		t.Fatalf("expected errCancelled, got %v", err)
	}
	// Interactive CLI empty Enter skips cleanly without extracting.
	if err := runToolkit([]string{"install", "cli"}, strings.NewReader("\n"), io.Discard); err != nil {
		t.Fatalf("expected nil on empty enter, got %v", err)
	}
	if entries, err := os.ReadDir(tmp); err != nil || len(entries) != 0 {
		t.Fatalf("cancelled/skipped toolkit extracted files: %v %v", entries, err)
	}
}

func TestCLIToolCatalogMatchesEmbeddedScriptsAndPowerShell5Setup(t *testing.T) {
	winInstall, err := bundledToolkit.ReadFile("toolkit/windows/install-cli.ps1")
	if err != nil {
		t.Fatal(err)
	}
	winInstallText := string(winInstall)
	winUninstall, err := bundledToolkit.ReadFile("toolkit/windows/uninstall-cli.ps1")
	if err != nil {
		t.Fatal(err)
	}
	winUninstallText := string(winUninstall)
	unixInstall, err := bundledToolkit.ReadFile("toolkit/unix/install-cli.sh")
	if err != nil {
		t.Fatal(err)
	}
	unixInstallText := string(unixInstall)

	// Windows install must NOT include PowerShell 7.
	for _, item := range cliToolsFor("windows", "install") {
		if item.ID == "pwsh" {
			t.Fatal("Windows install catalog must not include PowerShell 7")
		}
		if !strings.Contains(winInstallText, "Key = '"+item.ID+"'") {
			t.Fatalf("install-cli.ps1 missing Key %q", item.ID)
		}
	}
	if strings.Contains(winInstallText, "'Microsoft.PowerShell'") {
		t.Fatal("install-cli.ps1 must not install PowerShell 7")
	}

	// Windows uninstall keeps pwsh so users can remove old PS 7 if installed.
	hasPwshUninstall := false
	for _, item := range cliToolsFor("windows", "uninstall") {
		if item.ID == "pwsh" {
			hasPwshUninstall = true
		}
		if !strings.Contains(winUninstallText, "Key = '"+item.ID+"'") {
			t.Fatalf("uninstall-cli.ps1 missing Key %q", item.ID)
		}
	}
	if !hasPwshUninstall {
		t.Fatal("Windows uninstall catalog should allow removing legacy PowerShell 7")
	}

	// Unix install keys match install-cli.sh.
	for _, item := range cliToolsFor("linux", "install") {
		if !strings.Contains(unixInstallText, "\n"+item.ID+"|") {
			t.Fatalf("install-cli.sh missing key %q", item.ID)
		}
	}

	// PowerShell 5.1 setup invariants in install-cli.ps1.
	for _, want := range []string{
		"[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12",
		"$utf8Bom = New-Object Text.UTF8Encoding $true",
		"$PSVersionTable.PSVersion.Major -lt 6",
		"[Console]::OutputEncoding",
		"Install-Module -Name PowerShellGet -Scope CurrentUser -Force",
		"$TARGET_MOD = ''PSReadLine''",
		"$TARGET_MOD = ''PSFzf''",
		"SkipPublisherCheck",
		"autosuggest.enable true",
		"keys = 'alt+enter'",
		"Invoke-Expression (& starship init powershell | Out-String)",
		"{61c54bbd-c2c6-5271-96e7-009a87ff44bf}",
		"$env:WJ_ITEMS",
		"$env:WJ_CONFIGURE",
	} {
		if !strings.Contains(winInstallText, want) {
			t.Fatalf("install-cli.ps1 missing PowerShell 5.1 setup requirement: %q", want)
		}
	}
	// Starship must be initialized before zoxide so zoxide wraps starship's prompt.
	ssIdx := strings.Index(winInstallText, "starship init powershell")
	zoIdx := strings.Index(winInstallText, "zoxide init powershell")
	if ssIdx < 0 || zoIdx < 0 || ssIdx > zoIdx {
		t.Fatalf("starship (%d) must be initialized before zoxide (%d)", ssIdx, zoIdx)
	}

	// install.cmd must enable TLS 1.2 for Windows PowerShell 5.1.
	cmdBytes, err := os.ReadFile("install.cmd")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmdBytes), "Tls12") {
		t.Fatal("install.cmd must enable TLS 1.2 for Windows PowerShell 5.1")
	}
}
