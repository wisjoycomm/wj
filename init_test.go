package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runInitIn(t *testing.T, root string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := runInit(append(args, root), strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEveryStackHasRulesAndGitignore(t *testing.T) {
	for _, stack := range initStacksList {
		for _, file := range []string{"rules.md", "gitignore"} {
			if _, err := kitFS.ReadFile(kitStacks + "/" + stack.id + "/" + file); err != nil {
				t.Errorf("%s: %v", stack.id, err)
			}
		}
	}
}

func TestInitFreshProjectInstallsKitAndChosenRules(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root, "-type", "unity")
	for _, rel := range []string{
		"CLAUDE.md", "GEMINI.md", "PLAN.md", "PLAN-ARCHIVE.md",
		".claude/settings.json",
		".claude/skills/orca-orchestrator/SKILL.md",
		".claude/skills/orca-dream/SKILL.md",
		".claude/agents/orca-worker.md",
		".agents/skills.json",
		".agents/hooks.json",
		".agents/skills/orca-orchestrator/SKILL.md",
		".agents/skills/orca-dream/SKILL.md",
		".agents/skills/review-branch/SKILL.md",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing", rel)
		}
	}
	for _, rel := range []string{"dot-agents", "dot-claude", ".agents/skills/plan-work", ".agents/agents", ".claude/skills/orca-orchestrator/scripts", ".claude/skills/orca-stateless-worker"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			t.Errorf("%s must not be installed", rel)
		}
	}
	skillsJSON := readText(t, filepath.Join(root, ".agents", "skills.json"))
	if !strings.Contains(skillsJSON, `".claude/skills"`) || !strings.Contains(skillsJSON, `"orca-orchestrator"`) || !strings.Contains(skillsJSON, `"orca-dream"`) {
		t.Errorf(".agents/skills.json must point to .claude/skills and exclude orca-orchestrator + orca-dream:\n%s", skillsJSON)
	}
	settings := readText(t, filepath.Join(root, ".claude", "settings.json"))
	for _, want := range []string{"Agent(orca-worker)", "Read(/PLAN-ARCHIVE.md)", "Read(/Library/**)",
		"CLAUDE_CODE_GLOB_NO_IGNORE", `"baseRef": "head"`, "BASH_MAX_OUTPUT_LENGTH", "&& node .tools/guard/guard.mjs || true"} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings.json lacks %q", want)
		}
	}
	agents := readText(t, filepath.Join(root, "AGENTS.md"))
	for _, want := range []string{"## Read less", "## Unity", ".meta"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q", want)
		}
	}
	if strings.Contains(agents, "## Web") {
		t.Error("web rules were not chosen")
	}
	ignore := readText(t, filepath.Join(root, ".gitignore"))
	if !strings.Contains(ignore, ".tmp/") || !strings.Contains(ignore, "/[Ll]ibrary/") || !strings.Contains(ignore, ".claude/worktrees/") {
		t.Errorf("gitignore = %q", ignore)
	}
}

func TestInitUnityInstallsSharedCheckoutWorker(t *testing.T) {
	unity := t.TempDir()
	runInitIn(t, unity, "-type", "unity,web")
	workerPath := filepath.Join(unity, ".claude", "agents", "orca-worker.md")
	worker := readText(t, workerPath)
	if strings.Contains(worker, "isolation:") || strings.Contains(worker, "\ntools:") || !strings.Contains(worker, "Unity MCP") {
		t.Errorf("unity worker should be the shared-checkout one:\n%s", worker)
	}
	if _, err := os.Stat(filepath.Join(unity, ".agents", "agents", "orca-worker.md")); err == nil {
		t.Error("Antigravity must not get an orca-worker")
	}
	if out := runInitIn(t, unity, "-type", "unity", "-dry-run"); strings.Contains(out, "khác bản kit") {
		t.Errorf("rerun should see the worker as up to date:\n%s", out)
	}
	runInitIn(t, unity, "-remove")
	if _, err := os.Stat(workerPath); err == nil {
		t.Error("-remove should take out the unity worker")
	}

	other := t.TempDir()
	runInitIn(t, other, "-type", "go")
	if !strings.Contains(readText(t, filepath.Join(other, ".claude", "agents", "orca-worker.md")), "isolation: worktree") {
		t.Error("non-unity project should keep the worktree worker")
	}
	if _, err := os.Stat(filepath.Join(other, ".agents", "agents", "orca-worker.md")); err == nil {
		t.Error("Antigravity must not get an orca-worker")
	}
}

func TestInitKitIsGeneralWithoutChosenStack(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root)
	agents := readText(t, filepath.Join(root, "AGENTS.md"))
	settings := readText(t, filepath.Join(root, ".claude", "settings.json"))
	plan := readText(t, filepath.Join(root, "PLAN.md"))
	for _, unwanted := range []string{"Unity", "*.prefab", ".next"} {
		if strings.Contains(agents, unwanted) {
			t.Errorf("base AGENTS.md mentions %q", unwanted)
		}
	}
	if strings.Contains(settings, "Bash(npm") || strings.Contains(settings, "go test") {
		t.Errorf("base settings has stack rules:\n%s", settings)
	}
	if strings.Contains(plan, "**T-") {
		t.Errorf("PLAN.md has sample tasks:\n%s", plan)
	}
}

func TestInitDetectsStackWhenNoAnswer(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "ProjectSettings", "ProjectVersion.txt"), "m_EditorVersion: 6000.0")
	writeTestFile(t, filepath.Join(root, "package.json"), "{}")
	runInitIn(t, root)
	agents := readText(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(agents, "## Unity") || !strings.Contains(agents, "## Web") {
		t.Errorf("detected stacks missing:\n%s", agents)
	}
}

func TestInitNeverOverwritesUserFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "CLAUDE.md"), "mine")
	writeTestFile(t, filepath.Join(root, "PLAN.md"), "my plan")
	writeTestFile(t, filepath.Join(root, "AGENTS.md"), "my rules\n")
	writeTestFile(t, filepath.Join(root, ".gitignore"), ".tmp/\nkeep-me\n")
	writeTestFile(t, filepath.Join(root, ".claude", "skills", "orca-orchestrator", "SKILL.md"), "edited")
	writeTestFile(t, filepath.Join(root, ".claude", "settings.json"),
		`{"theme":"dark","permissions":{"deny":["Bash(npm install)"],"allow":["Bash(mine)"]}}`)
	output := runInitIn(t, root, "-type", "web")

	if readText(t, filepath.Join(root, "CLAUDE.md")) != "mine" || readText(t, filepath.Join(root, "PLAN.md")) != "my plan" {
		t.Error("user file overwritten")
	}
	if readText(t, filepath.Join(root, ".claude", "skills", "orca-orchestrator", "SKILL.md")) != "edited" {
		t.Error("edited skill overwritten")
	}
	if !strings.Contains(output, "giữ nguyên (khác bản kit)") {
		t.Errorf("difference not reported:\n%s", output)
	}
	agents := readText(t, filepath.Join(root, "AGENTS.md"))
	if !strings.HasPrefix(agents, "my rules\n") || !strings.Contains(agents, "## Web") {
		t.Errorf("AGENTS.md = %q", agents)
	}
	if strings.Contains(agents, "## Read less") {
		t.Error("base rules forced into a user's AGENTS.md")
	}
	ignore := readText(t, filepath.Join(root, ".gitignore"))
	if !strings.HasPrefix(ignore, ".tmp/\nkeep-me\n") || strings.Count(ignore, ".tmp/") != 1 {
		t.Errorf("gitignore = %q", ignore)
	}

	var doc struct {
		Theme       string
		Permissions struct{ Allow, Deny []string }
	}
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(root, ".claude", "settings.json"))), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Theme != "dark" || !containsName(doc.Permissions.Allow, "Bash(mine)") || !containsName(doc.Permissions.Allow, "Bash(git status)") {
		t.Errorf("settings = %+v", doc)
	}
	if containsName(doc.Permissions.Allow, "Bash(npm install)") {
		t.Error("user's deny rule was loosened")
	}
}

// -lite installs only what works on a machine without wj. A later full run
// adds the rest.
func TestInitLiteNeedsNoWj(t *testing.T) {
	root := t.TempDir()
	output := runInitIn(t, root, "-lite", "-type", "web")
	for _, rel := range []string{"PLAN.md", "PLAN-ARCHIVE.md", ".claude/skills", ".claude/agents", ".agents/skills", ".agents/hooks.json", ".agents/agents"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			t.Errorf("%s must not be in the lite kit", rel)
		}
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", ".claude/settings.json", ".agents/skills.json"} {
		text := readText(t, filepath.Join(root, filepath.FromSlash(rel)))
		for _, unwanted := range []string{"wj", "orca", "PLAN"} {
			if strings.Contains(text, unwanted) &&
				!(rel == "AGENTS.md" && unwanted == "wj") &&
				!(rel == ".agents/skills.json" && unwanted == "orca") {
				t.Errorf("%s mentions %q:\n%s", rel, unwanted, text)
			}
		}
	}
	if skills := readText(t, filepath.Join(root, ".agents", "skills.json")); !strings.Contains(skills, `"orca-orchestrator"`) || !strings.Contains(skills, `"orca-dream"`) {
		t.Errorf("lite .agents/skills.json must exclude orca-orchestrator and orca-dream:\n%s", skills)
	}
	// In AGENTS.md "wj" is only the block markers.
	agents := readText(t, filepath.Join(root, "AGENTS.md"))
	if strings.Contains(strings.ReplaceAll(strings.ReplaceAll(agents, "<!-- wj:begin", ""), "<!-- wj:end", ""), "wj") {
		t.Errorf("lite AGENTS.md calls wj:\n%s", agents)
	}
	settings := readText(t, filepath.Join(root, ".claude", "settings.json"))
	for _, want := range []string{"Read(**/node_modules/**)", "BASH_MAX_OUTPUT_LENGTH", "Bash(git status)", "## Keep output small", "## Web"} {
		if !strings.Contains(settings+agents, want) {
			t.Errorf("lite kit lacks %q", want)
		}
	}
	if strings.Contains(settings, "hooks") || !strings.Contains(output, "Bản lite") {
		t.Errorf("settings:\n%s\noutput:\n%s", settings, output)
	}

	runInitIn(t, root, "-type", "web")
	settings = readText(t, filepath.Join(root, ".claude", "settings.json"))
	agents = readText(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(settings, "node .tools/guard/guard.mjs") || !strings.Contains(settings, "Agent(orca-worker)") || !strings.Contains(agents, "## Orca: plan and parallel workers") {
		t.Error("a full run after a lite one must add the Orca layer")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "agents", "orca-worker.md")); err != nil {
		t.Error("worker subagent missing after the full run")
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "hooks.json")); err != nil {
		t.Error(".agents/hooks.json missing after the full run")
	}
	for _, rel := range []string{".agents/skills/orca-orchestrator/SKILL.md", ".agents/skills/orca-dream/SKILL.md", ".agents/skills/review-branch/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing after the full run", rel)
		}
	}
}

// A project that already has hooks gets the guard added next to them, once.
func TestInitAddsGuardHookNextToUserHooks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".claude", "settings.json")
	writeTestFile(t, path, `{"hooks":{
		"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"my-check"}]}],
		"PreCompact":[{"hooks":[{"type":"command","command":"my-notes"}]}]}}`)
	runInitIn(t, root)
	output := runInitIn(t, root)
	settings := readText(t, path)
	for _, want := range []string{"my-check", "my-notes"} {
		if !strings.Contains(settings, want) {
			t.Errorf("user hook %q lost:\n%s", want, settings)
		}
	}
	if strings.Count(settings, "node .tools/guard/guard.mjs") != 1 {
		t.Errorf("guard hook must be there once:\n%s", settings)
	}
	if !strings.Contains(output, "đã đúng") {
		t.Errorf("second run changed settings:\n%s", output)
	}
}

// The kit's skills must work with nothing but wj: no script files, no pwsh,
// and no search tools the built-in ones replace.
func TestKitSkillsCallOnlyWj(t *testing.T) {
	for _, rel := range orcaSkillFiles {
		data, err := kitFS.ReadFile(kitSource(rel))
		if err != nil {
			t.Fatal(err)
		}
		for _, unwanted := range []string{"pwsh", ".ps1", "scripts/", ".agents/skills/orca-", "rg -n", "bat -p"} {
			if strings.Contains(string(data), unwanted) {
				t.Errorf("%s mentions %q", rel, unwanted)
			}
		}
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "GEMINI.md"} {
		data, err := kitFS.ReadFile(kitBase + "/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "## Shell tools") || strings.Contains(string(data), "shell table") {
			t.Errorf("%s still carries the shell tools table", rel)
		}
	}
}

func TestInitUpdateMergesOldSkillsAndRemovesOldScripts(t *testing.T) {
	calls := 0
	fakeMerger(t, &calls)
	root := t.TempDir()
	skill := filepath.Join(root, ".claude", "skills", "orca-orchestrator", "SKILL.md")
	oldWorker := filepath.Join(root, ".claude", "skills", "orca-stateless-worker")
	script := filepath.Join(oldWorker, "scripts", "fast_verify.ps1")
	writeTestFile(t, skill, "old skill printing launch commands")
	writeTestFile(t, filepath.Join(oldWorker, "SKILL.md"), "old worker skill calling fast_verify.ps1")
	writeTestFile(t, script, "old script")
	writeTestFile(t, filepath.Join(root, "CLAUDE.md"), "mine")
	writeTestFile(t, filepath.Join(root, ".claude", "settings.json"), `{"env":{"MINE":"1","CLAUDE_CODE_GLOB_NO_IGNORE":"true"}}`)

	output := runInitIn(t, root)
	if got := readText(t, skill); !strings.HasPrefix(got, "old skill printing launch commands") || !strings.Contains(got, "orca-worker") {
		t.Fatalf("a rerun must merge the kit's skill into the old one, keeping it:\n%s\n%s", got, output)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatal("a plain rerun must keep what the old skills call")
	}

	runInitIn(t, root, "-update")
	if backups, _ := filepath.Glob(skill + ".bak-*"); len(backups) != 1 {
		t.Errorf("want one backup of the old skill, got %d", len(backups))
	}
	if _, err := os.Stat(oldWorker); err == nil {
		t.Error("the old worker skill, its script and their folders must be removed")
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "agents", "orca-worker.md")); err != nil {
		t.Error("the worker subagent must be installed")
	}
	if got := readText(t, filepath.Join(root, "CLAUDE.md")); !strings.HasPrefix(got, "mine") {
		t.Errorf("CLAUDE.md must keep the user's text:\n%s", got)
	}
	settings := readText(t, filepath.Join(root, ".claude", "settings.json"))
	if !strings.Contains(settings, `"MINE": "1"`) || !strings.Contains(settings, `"CLAUDE_CODE_GLOB_NO_IGNORE": "true"`) {
		t.Errorf("the user's env values must stay:\n%s", settings)
	}
}

func TestInitKeepsClaudeMemoryInsideTheProject(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root)
	local := filepath.Join(root, ".claude", "settings.local.json")
	var doc map[string]any
	if err := json.Unmarshal([]byte(readText(t, local)), &doc); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, ".claude", "memory"); doc["autoMemoryDirectory"] != want {
		t.Errorf("autoMemoryDirectory = %v, want %s", doc["autoMemoryDirectory"], want)
	}
	ignore := readText(t, filepath.Join(root, ".gitignore"))
	for _, want := range []string{".claude/settings.local.json", "CLAUDE.local.md"} {
		if !strings.Contains(ignore, want) {
			t.Errorf("%s must be gitignored: it is local", want)
		}
	}
	if strings.Contains(ignore, ".claude/memory/") {
		t.Error("memory notes are shared through git, so they must not be gitignored")
	}
	if _, ok := doc["skillOverrides"]; !ok {
		t.Error("settings.local.json lacks the kit's skillOverrides")
	}

	// A worktree points at the main checkout's folder, so the repo has one memory.
	worktree := filepath.Join(t.TempDir(), "wt")
	writeTestFile(t, filepath.Join(worktree, ".git"), "gitdir: "+filepath.ToSlash(root)+"/.git/worktrees/wt\n")
	runInitIn(t, worktree)
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(worktree, ".claude", "settings.local.json"))), &doc); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, ".claude", "memory"); doc["autoMemoryDirectory"] != want {
		t.Errorf("worktree autoMemoryDirectory = %v, want the main checkout's %s", doc["autoMemoryDirectory"], want)
	}

	// The user's own choice and other local settings stay.
	writeTestFile(t, local, `{"autoMemoryDirectory":"~/elsewhere","env":{"A":"1"}}`)
	runInitIn(t, root)
	if got := readText(t, local); got != `{"autoMemoryDirectory":"~/elsewhere","env":{"A":"1"}}` {
		t.Errorf("settings.local.json was rewritten: %s", got)
	}
}

func TestInitRerunKeepsUserTextAndChangesNothing(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root, "-type", "go")
	path := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(path, []byte(readText(t, path)+"\n## My team\n- keep this\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := readText(t, path)
	settingsBefore := readText(t, filepath.Join(root, ".claude", "settings.json"))
	runInitIn(t, root, "-type", "go")
	if got := readText(t, path); got != before {
		t.Errorf("rerun changed AGENTS.md:\n%s", got)
	}
	if got := readText(t, filepath.Join(root, ".claude", "settings.json")); got != settingsBefore {
		t.Error("rerun changed settings.json")
	}

	runInitIn(t, root, "-type", "web")
	got := readText(t, path)
	if !strings.Contains(got, "## My team") || !strings.Contains(got, "## Go") || !strings.Contains(got, "## Web") {
		t.Errorf("adding a stack lost text:\n%s", got)
	}
	if strings.Count(got, "## Read less") != 1 {
		t.Error("base block duplicated")
	}
}

func TestInitRefreshesOldBlockInPlace(t *testing.T) {
	text := "top\n" + blockBegin("go") + "\nold\n" + blockEnd("go") + "\nbottom\n"
	got := upsertBlock(text, "go", "new")
	want := "top\n" + blockBegin("go") + "\nnew\n" + blockEnd("go") + "\nbottom\n"
	if got != want {
		t.Errorf("got %q", got)
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	root := t.TempDir()
	output := runInitIn(t, root, "-dry-run", "-type", "unity")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("dry run wrote %d entries", len(entries))
	}
	if !strings.Contains(output, "AGENTS.md") || !strings.Contains(output, "tạo") {
		t.Errorf("output:\n%s", output)
	}
}

func TestInitBrokenSettingsStopsBeforeWriting(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".claude", "settings.json")
	writeTestFile(t, path, "{ broken")
	var out bytes.Buffer
	if err := runInit([]string{"-type", "go", root}, strings.NewReader(""), &out); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); !os.IsNotExist(err) {
		t.Error("files were written before the error")
	}
	if readText(t, path) != "{ broken" {
		t.Error("broken file was changed")
	}
}

func TestInitUsesGitRootFromSubfolder(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "src", "deep")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	runInitIn(t, sub)
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Error("AGENTS.md should be at the git root")
	}
	if _, err := os.Stat(filepath.Join(sub, "AGENTS.md")); err == nil {
		t.Error("AGENTS.md should not be in the subfolder")
	}
}

func TestAddToWjBlock(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "# wj init\na\n"},
		{"x", "x\n\n# wj init\na\n"},
		{"x\n\n# wj init\n.tmp/\n\n# mine\ny\n", "x\n\n# wj init\n.tmp/\na\n\n# mine\ny\n"},
		{"x\r\n\r\n# wj init\r\n.tmp/\r\n", "x\r\n\r\n# wj init\r\n.tmp/\r\na\r\n"},
	}
	for _, c := range cases {
		if got := addToWjBlock(c.in, []string{"a"}); got != c.want {
			t.Errorf("addToWjBlock(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestInitWritesKitVersion(t *testing.T) {
	old := buildVersion
	buildVersion = "0.2.3\n"
	t.Cleanup(func() { buildVersion = old })
	root := t.TempDir()
	runInitIn(t, root, "-type", "go")
	path := filepath.Join(root, ".claude", "wj-kit")
	if got := readText(t, path); got != "0.2.3\n" {
		t.Fatalf("wj-kit = %q", got)
	}
	buildVersion = "0.2.4"
	runInitIn(t, root, "-type", "go")
	if got := readText(t, path); got != "0.2.4\n" {
		t.Errorf("every run merges the current kit, so it records its version: wj-kit = %q", got)
	}
}

// A kit rule the user already has in another list must not leave an empty
// list behind: a nil one is written as null, which Claude Code rejects.
func TestMergeSettingsNeverWritesNullList(t *testing.T) {
	parse := func(text string) map[string]any {
		t.Helper()
		var doc map[string]any
		if err := json.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("parse %s: %v", text, err)
		}
		return doc
	}
	kit := `{"permissions":{"ask":["Bash(git add *)"]}}`

	doc := parse(`{"permissions":{"allow":["Bash(git add *)"]}}`)
	if mergeSettings(doc, parse(kit)) {
		t.Error("nothing to add, but mergeSettings reported a change")
	}
	if out, _ := json.Marshal(doc); strings.Contains(string(out), "null") || strings.Contains(string(out), `"ask"`) {
		t.Errorf("ask list must not be created: %s", out)
	}

	// A file an older wj already broke is repaired.
	doc = parse(`{"permissions":{"allow":["Bash(git add *)"],"ask":null}}`)
	if !mergeSettings(doc, parse(kit)) {
		t.Error("repairing a null list must count as a change")
	}
	if out, _ := json.Marshal(doc); !strings.Contains(string(out), `"ask":[]`) {
		t.Errorf("null ask list must become []: %s", out)
	}
}

func TestInitPreservesAntigravitySkillsAndHooks(t *testing.T) {
	root := t.TempDir()
	skillsPath := filepath.Join(root, ".agents", "skills.json")
	hooksPath := filepath.Join(root, ".agents", "hooks.json")
	writeTestFile(t, skillsPath, `{"inherits":[{"path":"shared.json"}],"entries":[{"path":"custom/skills"}]}`)
	writeTestFile(t, hooksPath, `{"my-lint":{"PostToolUse":[{"matcher":"run_command","hooks":[{"type":"command","command":"echo ok"}]}]}}`)

	runInitIn(t, root, "-type", "go")
	skills := readText(t, skillsPath)
	for _, want := range []string{`"inherits"`, `"custom/skills"`, `".claude/skills"`, `"orca-orchestrator"`, `"orca-dream"`} {
		if !strings.Contains(skills, want) {
			t.Errorf("skills.json lacks %q:\n%s", want, skills)
		}
	}

	// Upgrading an existing skills.json that only excluded orca-orchestrator adds orca-dream.
	migrated := t.TempDir()
	migratedSkills := filepath.Join(migrated, ".agents", "skills.json")
	writeTestFile(t, migratedSkills, `{"entries":[{"path":".claude/skills","exclude":["orca-orchestrator","user-kept"]}]}`)
	runInitIn(t, migrated, "-type", "go")
	gotMigrated := readText(t, migratedSkills)
	for _, want := range []string{`"orca-orchestrator"`, `"orca-dream"`, `"user-kept"`} {
		if !strings.Contains(gotMigrated, want) {
			t.Errorf("migrated skills.json lacks %q:\n%s", want, gotMigrated)
		}
	}
	hooks := readText(t, hooksPath)
	for _, want := range []string{`"my-lint"`, `"wj-guard"`, `"node .tools/guard/guard.mjs`} {
		if !strings.Contains(hooks, want) {
			t.Errorf("hooks.json lacks %q:\n%s", want, hooks)
		}
	}

	// Idempotent rerun.
	out := runInitIn(t, root, "-type", "go")
	if readText(t, skillsPath) != skills || readText(t, hooksPath) != hooks {
		t.Errorf("rerun modified skills.json or hooks.json")
	}
	if !strings.Contains(out, "đã đúng") {
		t.Errorf("rerun output = %s", out)
	}

	// Broken JSON stops before writing anything.
	broken := t.TempDir()
	writeTestFile(t, filepath.Join(broken, ".agents", "hooks.json"), "{broken")
	var buf bytes.Buffer
	if err := runInit([]string{"-type", "go", broken}, strings.NewReader(""), &buf); err == nil {
		t.Fatal("broken .agents/hooks.json must fail")
	}
	if _, err := os.Stat(filepath.Join(broken, "AGENTS.md")); !os.IsNotExist(err) {
		t.Error("files must not be written when .agents/hooks.json is broken")
	}
}

func TestKitFitsMoreProjects(t *testing.T) {
	// Every Bash rule gets a PowerShell twin, in the same list.
	root := t.TempDir()
	runInitIn(t, root, "-type", "dotnet")
	settings := readText(t, filepath.Join(root, ".claude", "settings.json"))
	var doc struct {
		Permissions struct {
			Allow, Ask, Deny []string
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(settings), &doc); err != nil {
		t.Fatal(err)
	}
	lists := map[string][]string{"allow": doc.Permissions.Allow, "ask": doc.Permissions.Ask, "deny": doc.Permissions.Deny}
	for list, rules := range lists {
		for _, rule := range rules {
			twin := "PowerShell(" + strings.TrimPrefix(rule, "Bash(")
			if strings.HasPrefix(rule, "Bash(") && !containsName(rules, twin) {
				t.Errorf("%s: %s has no %s", list, rule, twin)
			}
		}
	}
	for list, want := range map[string]string{"ask": "PowerShell(git push *)", "deny": "PowerShell(git reset --hard *)",
		"allow": "PowerShell(dotnet test *)"} {
		if !containsName(lists[list], want) {
			t.Errorf("%s lacks %s", list, want)
		}
	}
	// A project with no job still gets the common lockfile and dependency rules.
	plain := t.TempDir()
	runInitIn(t, plain)
	for _, want := range []string{"Read(**/node_modules/**)", "Read(**/Cargo.lock)", "Read(**/go.sum)"} {
		if !strings.Contains(readText(t, filepath.Join(plain, ".claude", "settings.json")), want) {
			t.Errorf("plain project lacks %s", want)
		}
	}
	// A second run adds nothing, and -remove takes the Orca twins out again.
	before := readText(t, filepath.Join(root, ".claude", "settings.json"))
	runInitIn(t, root, "-type", "dotnet")
	if after := readText(t, filepath.Join(root, ".claude", "settings.json")); after != before {
		t.Error("second run changed settings.json")
	}
	runInitIn(t, root, "-remove")
	if left := readText(t, filepath.Join(root, ".claude", "settings.json")); strings.Contains(left, "orca status") {
		t.Errorf("-remove left an Orca rule:\n%s", left)
	}
}

func TestDetectStacksLooksIntoSubfolders(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "apps", "web", "package.json"), "{}")
	writeTestFile(t, filepath.Join(root, "Game", "ProjectSettings", "ProjectVersion.txt"), "x")
	writeTestFile(t, filepath.Join(root, "Game", "Game.sln"), "x") // written by the Unity Editor
	writeTestFile(t, filepath.Join(root, "server", "Api.sln"), "x")
	writeTestFile(t, filepath.Join(root, "node_modules", "dep", "go.mod"), "x")
	writeTestFile(t, filepath.Join(root, "a", "b", "c", "pyproject.toml"), "x") // too deep
	if got := strings.Join(detectStacksDeep(root), ","); got != "unity,web,dotnet" {
		t.Errorf("deep: got %q", got)
	}
	if got := detectStacks(root); len(got) != 0 {
		t.Errorf("root only: got %v", got)
	}
	if got := strings.Join(detectStacks(filepath.Join(root, "Game")), ","); got != "unity" {
		t.Errorf("Unity folder with a .sln: got %q", got)
	}
}

func TestInitUpdateAsksNothingAndKeepsJobsAndLevel(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root, "-lite", "-type", "go")
	writeTestFile(t, filepath.Join(root, "package.json"), "{}") // found, but not installed
	output := runInitIn(t, root, "-update")
	if strings.Contains(output, "Project này làm gì") {
		t.Errorf("-update must not ask for the job:\n%s", output)
	}
	agents := readText(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(agents, blockBegin("go")) || strings.Contains(agents, blockBegin("web")) || strings.Contains(agents, blockBegin("orca")) {
		t.Errorf("-update must keep the jobs and the lite level:\n%s", output)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude", "skills", "orca-orchestrator")); err == nil {
		t.Error("-update turned a lite project into a full one")
	}
	// Without -update, Enter keeps the installed jobs too.
	if output = runInitIn(t, root); !strings.Contains(output, "Go  (đã cài)") || !strings.Contains(output, "(rule chung + go)") {
		t.Errorf("a rerun must offer the installed jobs:\n%s", output)
	}
}

func TestInitReplacesUneditedOldKitFilesAndOldHookCommand(t *testing.T) {
	const oldKit = "an older kit's CLAUDE.md\n"
	kitHistory[kitHash(oldKit)] = true
	t.Cleanup(func() { delete(kitHistory, kitHash(oldKit)) })
	root := t.TempDir()
	claudeMD := filepath.Join(root, "CLAUDE.md")
	hooks := filepath.Join(root, ".agents", "hooks.json")
	writeTestFile(t, claudeMD, strings.ReplaceAll(oldKit, "\n", "\r\n"))
	old, err := json.Marshal(oldGuardCommands[0])
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, hooks, `{"wj-guard":{"PreToolUse":[{"matcher":"x","hooks":[{"type":"command","command":`+string(old)+`}]}]}}`)
	runInitIn(t, root, "-type", "go")
	kit, err := kitFS.ReadFile(kitBase + "/CLAUDE.md")
	if err != nil {
		t.Fatal(err)
	}
	if got := readText(t, claudeMD); got != string(kit) {
		t.Errorf("an unedited old kit file must become the new kit file, got:\n%s", got)
	}
	if backups, _ := filepath.Glob(claudeMD + ".bak-*"); len(backups) != 0 {
		t.Error("replacing an unedited kit file needs no backup")
	}
	if got := readText(t, hooks); !strings.Contains(got, `"node .tools/guard/guard.mjs || exit 0"`) || strings.Contains(got, "wj guard") {
		t.Errorf("the 0.2.19 hook command must be replaced:\n%s", got)
	}
	// A command the user wrote stays.
	writeTestFile(t, hooks, `{"wj-guard":{"PreToolUse":[{"matcher":"x","hooks":[{"type":"command","command":"my guard"}]}]}}`)
	runInitIn(t, root, "-type", "go")
	if got := readText(t, hooks); !strings.Contains(got, "my guard") {
		t.Errorf("the user's hook command must stay:\n%s", got)
	}
}

func TestInitInstallsToolsWithoutTests(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root, "-type", "go")
	for _, rel := range []string{".tools/guard/guard.mjs", ".tools/plan/plan-worker.mjs"} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s missing: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".tools", "guard", "guard.test.mjs")); err == nil {
		t.Error("guard.test.mjs must not be installed")
	}
	lite := t.TempDir()
	runInitIn(t, lite, "-type", "go", "-lite")
	if _, err := os.Stat(filepath.Join(lite, ".tools")); err == nil {
		t.Error("a lite run must not install .tools")
	}
}

func TestInitUpdateMigratesOldWjGuardHooks(t *testing.T) {
	root := t.TempDir()
	runInitIn(t, root, "-type", "go")
	settingsPath := filepath.Join(root, ".claude", "settings.json")
	hooksPath := filepath.Join(root, ".agents", "hooks.json")
	writeTestFile(t, settingsPath, `{"hooks":{"PreToolUse":[
		{"matcher":"Read|Bash|PowerShell","hooks":[{"type":"command","command":"command -v wj >/dev/null 2>&1 && wj guard || true"}]},
		{"matcher":"Bash","hooks":[{"type":"command","command":"my-check"}]}]}}`)
	writeTestFile(t, hooksPath, `{"wj-guard":{"PreToolUse":[{"matcher":"x","hooks":[{"type":"command","command":"wj guard || exit 0"}]}]}}`)
	runInitIn(t, root, "-update")
	settings := readText(t, settingsPath)
	if strings.Contains(settings, "wj guard") || strings.Count(settings, "node .tools/guard/guard.mjs") != 1 || !strings.Contains(settings, "my-check") {
		t.Errorf("the old Claude Code guard hook must become the script hook, once:\n%s", settings)
	}
	hooks := readText(t, hooksPath)
	if strings.Contains(hooks, "wj guard") || !strings.Contains(hooks, "node .tools/guard/guard.mjs || exit 0") {
		t.Errorf("the old Antigravity guard hook must become the script hook:\n%s", hooks)
	}
	if output := runInitIn(t, root, "-update"); strings.Contains(output, "cập nhật hook guard") {
		t.Errorf("a second -update must not touch the hooks again:\n%s", output)
	}
}
