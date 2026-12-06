package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravityHookCommand(t *testing.T) {
	kitPath := filepath.Join("kit", "orca", "dot-agents", "hooks.json")
	repoPath := filepath.Join(".agents", "hooks.json")

	kitData, err := os.ReadFile(kitPath)
	if err != nil {
		t.Fatalf("read %s: %v", kitPath, err)
	}
	repoData, err := os.ReadFile(repoPath)
	if err != nil {
		t.Fatalf("read %s: %v", repoPath, err)
	}

	if !bytes.Equal(kitData, repoData) {
		t.Fatalf("%s and %s do not match byte for byte", kitPath, repoPath)
	}

	var cfg struct {
		WjGuard struct {
			PreToolUse []struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"wj-guard"`
	}
	if err := json.Unmarshal(kitData, &cfg); err != nil {
		t.Fatalf("parse %s: %v", kitPath, err)
	}

	var found bool
	for _, entry := range cfg.WjGuard.PreToolUse {
		for _, hook := range entry.Hooks {
			if strings.Contains(hook.Command, "node .tools/guard/guard.mjs") {
				found = true
				if !strings.Contains(hook.Command, "|| exit 0") {
					t.Fatalf("wj-guard command %q does not fall back to exit 0", hook.Command)
				}
			}
		}
	}
	if !found {
		t.Fatalf("no wj-guard command found in %s", kitPath)
	}
}
