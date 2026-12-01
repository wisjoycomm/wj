package main

import (
	"bytes"
	"os"
	"testing"
)

func TestOrchestratorSkill(t *testing.T) {
	const repoPath = ".claude/skills/orca-orchestrator/SKILL.md"
	const kitPath = "kit/orca/dot-claude/skills/orca-orchestrator/SKILL.md"
	const agyRepoPath = ".agents/skills/orca-orchestrator/SKILL.md"
	const agyKitPath = "kit/orca/dot-agents/skills/orca-orchestrator/SKILL.md"

	repo, err := os.ReadFile(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	kit, err := os.ReadFile(kitPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(repo, kit) {
		t.Fatalf("%s and %s must match byte for byte", repoPath, kitPath)
	}
	agyRepo, err := os.ReadFile(agyRepoPath)
	if err != nil {
		t.Fatal(err)
	}
	agyKit, err := os.ReadFile(agyKitPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(agyRepo, agyKit) {
		t.Fatalf("%s and %s must match byte for byte", agyRepoPath, agyKitPath)
	}
	if !bytes.Contains(agyRepo, []byte(repoPath)) {
		t.Errorf("%s must point to %s", agyRepoPath, repoPath)
	}
	for _, want := range []string{
		"codex exec", "claude -p", "agy -p", "invoke_subagent", "--agent antigravity",
		"NotificationTimeoutSeconds", "`agy:<model id>` runs as the `agy -p` worker",
	} {
		if !bytes.Contains(repo, []byte(want)) {
			t.Errorf("%s and %s must mention %q", repoPath, kitPath, want)
		}
	}
}

func TestDreamSkill(t *testing.T) {
	const repoPath = ".claude/skills/orca-dream/SKILL.md"
	const kitPath = "kit/orca/dot-claude/skills/orca-dream/SKILL.md"
	const agyRepoPath = ".agents/skills/orca-dream/SKILL.md"
	const agyKitPath = "kit/orca/dot-agents/skills/orca-dream/SKILL.md"

	repo, err := os.ReadFile(repoPath)
	if err != nil {
		t.Fatal(err)
	}
	kit, err := os.ReadFile(kitPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(repo, kit) {
		t.Fatalf("%s and %s must match byte for byte", repoPath, kitPath)
	}
	agyRepo, err := os.ReadFile(agyRepoPath)
	if err != nil {
		t.Fatal(err)
	}
	agyKit, err := os.ReadFile(agyKitPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(agyRepo, agyKit) {
		t.Fatalf("%s and %s must match byte for byte", agyRepoPath, agyKitPath)
	}
	if !bytes.Contains(agyRepo, []byte(repoPath)) {
		t.Errorf("%s must point to %s", agyRepoPath, repoPath)
	}
	for _, want := range []string{"Claude Code, Codex and Antigravity", "research"} {
		if !bytes.Contains(repo, []byte(want)) {
			t.Errorf("%s and %s must mention %q", repoPath, kitPath, want)
		}
	}
}
