package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestGuardAntigravityViewFile checks that view_file over 500 lines is denied
// when the path comes in as AbsolutePath and the range is missing or has only StartLine.
func TestGuardAntigravityViewFile(t *testing.T) {
	root := guardProject(t) // big.go has 900 lines
	big := filepath.Join(root, "big.go")

	// No range: whole 900-line file would load.
	if d, r := antigravityGuardReply(t, root, root, "view_file", map[string]any{"AbsolutePath": big}); d != "deny" || !strings.Contains(r, "900 lines") {
		t.Errorf("AbsolutePath no range: got %q %q", d, r)
	}

	// StartLine only: lines 100..900 (801 lines) would load.
	if d, r := antigravityGuardReply(t, root, root, "view_file", map[string]any{"AbsolutePath": big, "StartLine": 100}); d != "deny" || !strings.Contains(r, "would load 801") {
		t.Errorf("AbsolutePath StartLine only: got %q %q", d, r)
	}
}
