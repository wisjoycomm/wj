package main

import (
	"bytes"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseNetOptionsAndValidation(t *testing.T) {
	home := t.TempDir()

	opts, showHelp, err := parseNetOptions([]string{"status"}, home, io.Discard)
	if err != nil || showHelp || opts.Action != "diagnose" || opts.PingCount != 5 {
		t.Fatalf("status parse failed: opts=%+v help=%v err=%v", opts, showHelp, err)
	}
	if opts.BackupPath != filepath.Join(stateDir(home), "network-backup.json") {
		t.Fatalf("unexpected default backup path: %q", opts.BackupPath)
	}

	opts, showHelp, err = parseNetOptions([]string{
		"optimize",
		"-adapter", "Wi-Fi",
		"-dns", "1.1.1.1,9.9.9.9",
		"-doh",
		"-disable-rsc",
		"-disable-fast-startup",
		"-clean-temp",
		"-disable-startup", "OneDrive,Steam",
		"-dry-run",
		"-ping-count", "8",
		"-backup", filepath.Join(home, "custom.json"),
		"-json",
	}, home, io.Discard)
	if err != nil || showHelp {
		t.Fatalf("optimize parse failed: help=%v err=%v", showHelp, err)
	}
	if opts.Action != "optimize" || opts.AdapterName != "Wi-Fi" || strings.Join(opts.DNSServers, ",") != "1.1.1.1,9.9.9.9" ||
		!opts.EnableDoH || !opts.DisableRSC || !opts.DisableFastStartup || !opts.CleanTemp ||
		strings.Join(opts.DisableStartupApps, ",") != "OneDrive,Steam" || !opts.DryRun || opts.PingCount != 8 || !opts.JSON {
		t.Fatalf("unexpected opts: %+v", opts)
	}

	psArgs := buildNetScriptArgs(`C:\tmp\network-optimizer.ps1`, opts)
	joined := strings.Join(psArgs, " ")
	for _, want := range []string{
		"-File C:\\tmp\\network-optimizer.ps1",
		"-Action optimize",
		"-PingCount 8",
		"-NoPause",
		"-AdapterName Wi-Fi",
		"-DnsServers 1.1.1.1,9.9.9.9",
		"-EnableDoH",
		"-DisableRsc",
		"-DisableFastStartup",
		"-CleanTemp",
		"-DisableStartupApps OneDrive,Steam",
		"-DryRun",
		"-Json",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("psArgs %q missing %q", joined, want)
		}
	}

	if _, showHelp, err := parseNetOptions([]string{"help"}, home, io.Discard); err != nil || !showHelp {
		t.Fatalf("help failed: showHelp=%v err=%v", showHelp, err)
	}

	invalidCases := [][]string{
		{"unknown"},
		{"diagnose", "-ping-count", "1"},
		{"diagnose", "-ping-count", "21"},
		{"diagnose", "-dns", "not-an-ip"},
		{"diagnose", "-dns", "2606:4700:4700::1111"},
		{"diagnose", "-doh"},
		{"diagnose", "-clean-temp"},
		{"diagnose", "-dry-run"},
		{"verify", "-disable-rsc"},
		{"verify", "-dry-run"},
		{"revert", "-disable-fast-startup"},
		{"revert", "-disable-startup", "Steam"},
		{"optimize", "extra-arg"},
	}
	for _, args := range invalidCases {
		if _, _, err := parseNetOptions(args, home, io.Discard); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestNetHelpAndPlatformGuard(t *testing.T) {
	var out bytes.Buffer
	if err := runApp([]string{"help", "net"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "wj net diagnose") || !strings.Contains(out.String(), "wj net revert") {
		t.Fatalf("unexpected help net output:\n%s", out.String())
	}

	out.Reset()
	if err := runApp([]string{"net", "help"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "network-backup.json") {
		t.Fatalf("unexpected wj net help output:\n%s", out.String())
	}

	if runtime.GOOS != "windows" {
		if err := runApp([]string{"net", "diagnose"}, strings.NewReader(""), io.Discard); err == nil || !strings.Contains(err.Error(), "Windows") {
			t.Fatalf("expected Windows-only error on %s, got %v", runtime.GOOS, err)
		}
	}
}

func TestEmbeddedNetworkOptimizerScriptInvariants(t *testing.T) {
	data, err := bundledToolkit.ReadFile(netScriptPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"#Requires -Version 5.1",
		`Join-Path $env:USERPROFILE ".wj\network-backup.json"`,
		`Start-Process -FilePath "powershell.exe"`,
		"-Verb RunAs -Wait -PassThru",
		"AllowFallbackToUdp",
		"NetworkThrottlingIndex",
		"DODownloadMode",
		"ValidDisplayValues",
		"elevation_required",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("network-optimizer.ps1 missing %q", want)
		}
	}
	if strings.Contains(text, `"pwsh"`) {
		t.Fatal("network-optimizer.ps1 should use built-in powershell.exe (5.1), not pwsh")
	}
}

func TestNetOptimizeNeedsTheBasePackage(t *testing.T) {
	if args, ok := netOptimizeArgs([]string{"doh"}); ok {
		t.Errorf("runs %v without the base package", args)
	}
	args, ok := netOptimizeArgs([]string{"base", "doh"})
	if !ok || !contains(args, "-doh") {
		t.Errorf("args = %v, %v", args, ok)
	}
}
