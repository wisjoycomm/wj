package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed all:kit
var kitFS embed.FS

const (
	// The kit has two layers. kit/base is plain files that work on any machine
	// (wj init -lite installs only this). kit/orca is what calls wj: the plan,
	// the skills, the worker subagent and the guard hook.
	kitBase   = "kit/base"
	kitOrca   = "kit/orca"
	kitStacks = "kit/stacks"
)

// kitLayers are the layers of one run, in the order their rules appear.
func kitLayers(lite bool) []string {
	if lite {
		return []string{kitBase}
	}
	return []string{kitBase, kitOrca}
}

// kitTarget is where a kit/base file goes in a project. Folders that start
// with a dot are stored as dot-<name>, so tools working on this repo don't
// take the kit's .claude folder for the repo's own.
func kitTarget(rel string) string {
	return strings.TrimPrefix(strings.ReplaceAll("/"+rel, "/dot-", "/."), "/")
}

// kitSource is the kit/orca path of a project file wj owns (a skill, the worker).
func kitSource(rel string) string {
	if strings.HasPrefix(rel, ".") {
		rel = "dot-" + rel[1:]
	}
	return kitOrca + "/" + rel
}

const (
	// workerRel is the project path of the Claude Code worker subagent.
	workerRel            = ".claude/agents/orca-worker.md"
	antigravitySkillsRel = ".agents/skills.json"
	antigravityHooksRel  = ".agents/hooks.json"

	// unityWorkerSource is the worker for a project with a unity job: it works in
	// the shared checkout, with no worktree.
	unityWorkerSource = kitStacks + "/unity/dot-claude/agents/orca-worker.md"
)

// kitOverrides maps project paths to the kit file that replaces the Orca
// layer's copy for these jobs.
func kitOverrides(stacks []string) map[string]string {
	if containsName(stacks, "unity") {
		return map[string]string{workerRel: unityWorkerSource}
	}
	return nil
}

// initStack is one kind of job. Its files live in kit/stacks/<id>/: rules.md
// goes into AGENTS.md, gitignore into .gitignore, settings.json (optional) into
// .claude/settings.json.
type initStack struct {
	id     string
	label  string
	detect []string // any of these files in a folder means this stack; a name may use *
}

var initStacksList = []initStack{
	{"unity", "Unity", []string{"ProjectSettings/ProjectVersion.txt"}},
	{"web", "Web (Node, React, Next...)", []string{"package.json"}},
	{"go", "Go", []string{"go.mod"}},
	{"python", "Python", []string{"pyproject.toml", "requirements.txt", "setup.py"}},
	{"dotnet", ".NET (C#, ASP.NET...)", []string{"*.sln", "*.slnx", "*.csproj"}},
}

// detectSkip are folders the deep search does not enter: dependencies and build
// output, where a marker file says nothing about the project itself.
var detectSkip = map[string]bool{"node_modules": true, "vendor": true, "Library": true, "Packages": true,
	"Temp": true, "obj": true, "bin": true, "dist": true, "build": true, "target": true}

// initChange is one planned file result. Nothing is written until every change
// has been worked out, so a broken file stops the run before it touches anything.
type initChange struct {
	path   string
	text   string
	write  bool
	backup bool // keep the old file next to it as .bak-<time>
	remove bool
	status string
}

func runInit(args []string, input io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(out)
	types := flags.String("type", "", "loại job, vd unity hoặc web,go (bỏ trống thì tool hỏi)")
	dry := flags.Bool("dry-run", false, "chỉ in ra sẽ làm gì, không ghi file")
	update := flags.Bool("update", false, "project đã có kit: không hỏi gì, giữ nguyên job và mức (đủ hay lite), lấy bản kit mới và xoá file kit cũ")
	noMerge := flags.Bool("no-merge", false, "không nhờ Claude Code: file đã có và khác bản kit giữ nguyên, scripts/ và docs/ cũ không chuyển")
	lite := flags.Bool("lite", false, "chỉ cài phần không cần wj: rule, quyền, file cấm đọc (không skill Orca, không hook)")
	remove := flags.Bool("remove", false, "gỡ kit khỏi project: chỉ phần của wj, file bạn đã sửa giữ nguyên (vào thùng rác)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return errors.New("cách dùng: wj init [-type unity,web] [-lite] [-update] [-remove] [-dry-run] [thư mục]")
	}
	if *remove && (*types != "" || *update || *lite) {
		return errors.New("-remove không đi cùng -type, -update hay -lite")
	}
	dir := "."
	if flags.NArg() == 1 {
		dir = flags.Arg(0)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if !isDir(abs) {
		return fmt.Errorf("không có thư mục %s", abs)
	}
	root := projectRoot(abs)
	if *remove {
		return runInitRemove(root, *dry, out)
	}
	// -update on a project that has the kit asks nothing: same jobs, same level.
	agents, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	var stacks []string
	if *update && *types == "" && strings.Contains(string(agents), "<!-- wj:begin ") {
		stacks = installedStacks(string(agents))
		*lite = *lite || kitIsLite(root, string(agents))
	} else if stacks, err = chooseStacks(*types, root, string(agents), input, out); err != nil {
		return err
	}
	if !*noMerge {
		if *dry {
			initMergePreview = true
		} else {
			initMerger = newInitMerger(out)
			initFolderMover = newFolderMover(out)
		}
		defer func() { initMerger, initFolderMover, initMergePreview = nil, nil, false }()
	}
	oldKit, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(kitVersionFile)))
	moved := moveOldKitFolders(root, strings.TrimSpace(string(oldKit)), *dry, out)
	changes, err := planInit(root, stacks, *update, *lite)
	if err != nil {
		return err
	}
	if !moved {
		changes = withoutPath(changes, filepath.Join(root, filepath.FromSlash(kitVersionFile)))
	}
	if err := applyInit(root, stacks, changes, *dry, *lite, out); err != nil {
		return err
	}
	if !*dry {
		printProjectMap(out, root)
		if *update {
			printSkillTierCheck(out, root)
		}
		if news := changesSince(changelogText, strings.TrimSpace(string(oldKit)), strings.TrimSpace(buildVersion)); news != "" {
			fmt.Fprintf(out, "\nKit đổi gì từ wj %s (CHANGELOG.md):\n%s\n", strings.TrimSpace(string(oldKit)), news)
		}
	}
	return nil
}

// initMenu is the numbered-menu entry: it opens from anywhere, so ask where.
func initMenu(input io.Reader, out io.Writer) error {
	dir := strings.Trim(menuAnswer(input, out, "Thư mục project (Enter = thư mục hiện tại, 0 = quay lại)"), `"' `)
	if dir == "0" {
		return errCancelled
	}
	if dir == "" {
		return runInit(nil, input, out)
	}
	return runInit([]string{dir}, input, out)
}

// installedStacks are the jobs whose rules the project's AGENTS.md already has.
func installedStacks(agents string) []string {
	var found []string
	for _, stack := range initStacksList {
		if strings.Contains(agents, blockBegin(stack.id)) {
			found = append(found, stack.id)
		}
	}
	return found
}

// kitIsLite says the project was set up with -lite: no Orca rules, no
// orchestrator skill and no guard hook for Antigravity.
func kitIsLite(root, agents string) bool {
	_, hooksErr := os.Stat(filepath.Join(root, filepath.FromSlash(antigravityHooksRel)))
	return !strings.Contains(agents, blockBegin("orca")) &&
		!isDir(filepath.Join(root, ".claude", "skills", "orca-orchestrator")) && hooksErr != nil
}

func chooseStacks(types, root, agents string, input io.Reader, out io.Writer) ([]string, error) {
	names := make([]string, 0, len(initStacksList))
	for _, stack := range initStacksList {
		names = append(names, stack.id)
	}
	if types != "" {
		return parseChoices(types, names)
	}
	found := detectStacksDeep(root)
	// A project that has jobs keeps them on Enter; what the search finds is only a hint.
	detected := installedStacks(agents)
	if len(detected) == 0 {
		detected = found
	}
	labels := make([]string, 0, len(initStacksList))
	for _, stack := range initStacksList {
		label := stack.label
		if strings.Contains(agents, blockBegin(stack.id)) {
			label += "  (đã cài)"
		} else if containsName(found, stack.id) {
			label += "  (phát hiện trong project)"
		}
		labels = append(labels, label)
	}
	printOptions(out, "Project này làm gì? Rule chung luôn được cài, đây là rule thêm theo job:", names, labels, 0)
	hint := "Gõ số (vd 1 3), Enter = chỉ rule chung"
	if len(detected) > 0 {
		hint = "Gõ số (vd 1 3), Enter = dùng " + strings.Join(detected, ", ")
	}
	answer := menuAnswer(input, out, hint+", 0 = quay lại")
	if answer == "0" {
		return nil, errCancelled
	}
	if answer == "" {
		return detected, nil
	}
	return parseChoices(answer, names)
}

// detectStacks names the stacks whose marker files are in this one folder.
func detectStacks(root string) []string {
	var found []string
	entries, _ := os.ReadDir(root)
	for _, stack := range initStacksList {
		// The Unity Editor writes .sln and .csproj files into its project folder.
		if stack.id == "dotnet" && containsName(found, "unity") {
			continue
		}
		for _, file := range stack.detect {
			if !strings.Contains(file, "*") {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err == nil {
					found = appendUnique(found, stack.id)
				}
				continue
			}
			for _, entry := range entries {
				if ok, _ := filepath.Match(file, entry.Name()); ok && !entry.IsDir() {
					found = appendUnique(found, stack.id)
				}
			}
		}
	}
	return found
}

// detectStacksDeep also looks two folders down, for a monorepo or a project
// kept in a subfolder (apps/web/package.json, Game/ProjectSettings). It only
// feeds the question wj init asks; wj doctor keeps to the root as before, so
// the deeper search never makes it add a job.
func detectStacksDeep(root string) []string {
	seen := detectStacks(root)
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || detectSkip[entry.Name()] {
				continue
			}
			sub := filepath.Join(dir, entry.Name())
			seen = appendUnique(seen, detectStacks(sub)...)
			if depth < 2 {
				walk(sub, depth+1)
			}
		}
	}
	walk(root, 1)
	var found []string
	for _, stack := range initStacksList { // menu order
		if containsName(seen, stack.id) {
			found = append(found, stack.id)
		}
	}
	return found
}

func planInit(root string, stacks []string, update, lite bool) ([]initChange, error) {
	var changes []initChange
	initMergeState = loadMergedKits(root)
	defer func() { initMergeState = nil }()
	for _, layer := range kitLayers(lite) {
		copied, err := planLayer(root, layer, update, kitOverrides(stacks))
		if err != nil {
			return nil, err
		}
		changes = append(changes, copied...)
	}
	// Removals keep their own order (a folder's files before the folder), after
	// everything else.
	var old []initChange
	if change, ok := planStrayLocalSettings(root); ok {
		old = append(old, change)
	}
	if update {
		for _, rel := range orcaOldFiles {
			path := filepath.Join(root, filepath.FromSlash(rel))
			if _, err := os.Stat(path); err == nil {
				old = append(old, initChange{path: path, remove: true, status: "xoá (kit mới không dùng nữa)"})
			}
		}
	}
	agents, err := planAgents(root, stacks, lite)
	if err != nil {
		return nil, err
	}
	settings, err := planSettings(root, stacks, lite)
	if err != nil {
		return nil, err
	}
	agySkills, err := planAntigravitySkills(root)
	if err != nil {
		return nil, err
	}
	changes = append(changes, agents, settings, agySkills)
	if agyHooks, ok, err := planAntigravityHooks(root, lite); err != nil {
		return nil, err
	} else if ok {
		changes = append(changes, agyHooks)
	}
	for _, plan := range []func(string, []string) (initChange, error){planLocalMemory, planGitignore} {
		change, err := plan(root, stacks)
		if err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	if change, ok := initMergeState.change(); ok {
		changes = append(changes, change)
	}
	// The skills read the version file, so a lite kit has no use for it.
	if change, ok := planKitVersion(root, update); ok && !lite {
		changes = append(changes, change)
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].path < changes[j].path })
	return append(changes, old...), nil
}

// kitVersionFile records the wj version of the kit the project is on. wj init
// shows the CHANGELOG.md entries newer than it.
const kitVersionFile = ".claude/wj-kit"

// planKitVersion writes the running wj's version to kitVersionFile. A dev build (no
// version) writes nothing.
func planKitVersion(root string, _ bool) (initChange, bool) {
	version := strings.TrimSpace(buildVersion)
	if version == "" {
		return initChange{}, false
	}
	path := filepath.Join(root, filepath.FromSlash(kitVersionFile))
	old, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return initChange{path: path, text: version + "\n", write: true, status: "tạo (wj " + version + ")"}, true
	case err != nil:
		return initChange{}, false
	case strings.TrimSpace(string(old)) == version:
		return initChange{path: path, status: "đã đúng"}, true
	}
	// Every run merges the current kit in, so the project is on this version now.
	return initChange{path: path, text: version + "\n", write: true, status: "cập nhật (wj " + strings.TrimSpace(string(old)) + " -> " + version + ")"}, true
}

// addToWjBlock appends lines to the file's "# wj init" block, so running init
// again (or after an update) never stacks a new header. A file without one
// gets the block at the end. The file's own line ending is kept.
func addToWjBlock(text string, lines []string) string {
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	rows := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	header := -1
	for i, row := range rows {
		if strings.TrimSpace(row) == "# wj init" {
			header = i
		}
	}
	if header < 0 {
		if len(rows) > 0 {
			rows = append(rows, "")
		}
		rows = append(rows, "# wj init")
		rows = append(rows, lines...)
	} else {
		end := header + 1
		for end < len(rows) && strings.TrimSpace(rows[end]) != "" {
			end++
		}
		rows = append(rows[:end], append(append([]string{}, lines...), rows[end:]...)...)
	}
	return strings.Join(rows, eol) + eol
}

// planLayer copies a layer's files. Its rules and settings are merged into the
// project's own files instead, by planAgents and planSettings.
func planLayer(root, layer string, update bool, overrides map[string]string) ([]initChange, error) {
	var changes []initChange
	err := fs.WalkDir(kitFS, layer, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel := kitTarget(strings.TrimPrefix(path, layer+"/"))
		// settings.local.json is read by planLocalMemory into .claude/, never copied.
		// .agents/skills.json and .agents/hooks.json are merged by dedicated planners.
		if rel == "AGENTS.md" || rel == "rules.md" || rel == ".claude/settings.json" ||
			rel == antigravitySkillsRel || rel == antigravityHooksRel || rel == strayLocalSettings ||
			strings.HasSuffix(rel, ".test.mjs") {
			return nil
		}
		if source, ok := overrides[rel]; ok {
			path = source
		}
		data, err := kitFS.ReadFile(path)
		if err != nil {
			return err
		}
		change, err := planCopy(filepath.Join(root, filepath.FromSlash(rel)), string(data))
		if err != nil {
			return err
		}
		// A file the project has in another form is never overwritten: an agent merges
		// the kit's version into it (see init_merge.go).
		if strings.HasPrefix(change.status, "giữ nguyên") {
			// A file still equal to what an older kit shipped was never edited: it
			// gets the new version as it is. Merging would keep the old text.
			// PLAN.md and models.md are the user's even when untouched.
			if mine, err := os.ReadFile(change.path); err == nil && kitHistory[kitHash(string(mine))] && !contains(initNoMerge, rel) {
				change = initChange{path: change.path, text: string(data), write: true, status: "cập nhật (file của kit cũ, bạn chưa sửa)"}
			} else {
				change = mergeChange(change, rel, string(data), initMergePreview)
			}
		}
		changes = append(changes, change)
		return nil
	})
	return changes, err
}

// planCopy never overwrites: a file already in the project is the user's.
func planCopy(path, text string) (initChange, error) {
	old, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return initChange{path: path, text: text, write: true, status: "tạo"}, nil
	}
	if err != nil {
		return initChange{}, err
	}
	if bytes.Equal(normalizeEOL(old), normalizeEOL([]byte(text))) {
		return initChange{path: path, status: "đã đúng"}, nil
	}
	return initChange{path: path, status: "giữ nguyên (khác bản kit)"}, nil
}

func normalizeEOL(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

// planAgents keeps wj's rules between markers, so a rerun refreshes them and
// never touches what the user wrote around them.
func planAgents(root string, stacks []string, lite bool) (initChange, error) {
	path := filepath.Join(root, "AGENTS.md")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return initChange{}, err
	}
	text := string(normalizeEOL(data))
	hasFile := err == nil
	note := ""
	if !hasFile || strings.Contains(text, blockBegin("base")) {
		base, err := kitFS.ReadFile(kitBase + "/AGENTS.md")
		if err != nil {
			return initChange{}, err
		}
		text = upsertBlock(text, "base", string(normalizeEOL(base)))
	} else {
		note = " - rule chung chưa thêm vì AGENTS.md là file của bạn"
	}
	blocks := map[string]string{}
	ids := append([]string{}, stacks...)
	for _, id := range stacks {
		blocks[id] = kitStacks + "/" + id + "/rules.md"
	}
	if !lite {
		// The workers need these rules, so they go in like a job's rules do.
		ids = append([]string{"orca"}, ids...)
		blocks["orca"] = kitOrca + "/rules.md"
	}
	for _, id := range ids {
		rules, err := kitFS.ReadFile(blocks[id])
		if err != nil {
			return initChange{}, err
		}
		text = upsertBlock(text, id, string(normalizeEOL(rules)))
	}
	if hasFile && text == string(normalizeEOL(data)) {
		return initChange{path: path, status: "đã đúng" + note}, nil
	}
	status := "tạo"
	if hasFile {
		status = "cập nhật" + note
	}
	return initChange{path: path, text: text, write: true, status: status}, nil
}

func blockBegin(id string) string { return "<!-- wj:begin " + id + " -->" }
func blockEnd(id string) string   { return "<!-- wj:end " + id + " -->" }

func upsertBlock(text, id, body string) string {
	block := blockBegin(id) + "\n" + strings.TrimSpace(body) + "\n" + blockEnd(id) + "\n"
	start := strings.Index(text, blockBegin(id))
	if start >= 0 {
		if length := strings.Index(text[start:], blockEnd(id)); length >= 0 {
			end := start + length + len(blockEnd(id))
			if end < len(text) && text[end] == '\n' {
				end++
			}
			return text[:start] + block + text[end:]
		}
	}
	if text == "" {
		return block
	}
	return strings.TrimRight(text, "\n") + "\n\n" + block
}

// planSettings only ever adds permission rules; everything else in the file stays.
func planSettings(root string, stacks []string, lite bool) (initChange, error) {
	path := filepath.Join(root, ".claude", "settings.json")
	doc, err := readConfig(path)
	if err != nil {
		return initChange{}, fmt.Errorf("file %s bị lỗi cú pháp; tool không sửa nó", path)
	}
	_, statErr := os.Stat(path)
	hasFile := statErr == nil
	var sources []string
	for _, layer := range kitLayers(lite) {
		sources = append(sources, layer+"/dot-claude/settings.json")
	}
	for _, id := range stacks {
		sources = append(sources, kitStacks+"/"+id+"/settings.json")
	}
	added := false
	for _, source := range sources {
		data, err := kitFS.ReadFile(source)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return initChange{}, err
		}
		var kit map[string]any
		if err = json.Unmarshal(data, &kit); err != nil {
			return initChange{}, fmt.Errorf("%s: %w", source, err)
		}
		mirrorShellRules(kit)
		if kitHooks, _ := kit["hooks"].(map[string]any); kitHooks != nil {
			if have, _ := doc["hooks"].(map[string]any); have != nil {
				added = replaceOldGuardHooks(have, kitHooks) || added
			}
		}
		// The project turned the guard off: don't put its hook back.
		if env, _ := doc["env"].(map[string]any); env != nil {
			if value, _ := env[guardOffKey].(string); guardIsOff(value) {
				delete(kit, "hooks")
			}
		}
		added = mergeSettings(doc, kit) || added
	}
	if hasFile && !added {
		return initChange{path: path, status: "đã đúng"}, nil
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(doc); err != nil {
		return initChange{}, err
	}
	status := "tạo"
	if hasFile {
		status = "thêm quyền"
	}
	return initChange{path: path, text: buf.String(), write: true, status: status}, nil
}

// mirrorShellRules gives every Bash(...) rule of a kit layer a PowerShell(...)
// twin. On Windows Claude Code runs commands in either shell, and a rule
// written for one does not cover the other: without the twin the kit's allow,
// ask and deny lists hold only for Bash.
func mirrorShellRules(kit map[string]any) {
	permissions, _ := kit["permissions"].(map[string]any)
	for key, value := range permissions {
		rules, _ := value.([]any)
		for _, rule := range rules { // the twins appended below are not visited
			if name, _ := rule.(string); strings.HasPrefix(name, "Bash(") {
				rules = append(rules, "PowerShell("+strings.TrimPrefix(name, "Bash("))
			}
		}
		if rules != nil {
			permissions[key] = rules
		}
	}
}

func encodeConfigJSON(doc map[string]any) (string, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(doc); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// planAntigravitySkills ensures .agents/skills.json points Antigravity at
// .claude/skills while excluding shared skills whose wrappers live in .agents/skills/.
func planAntigravitySkills(root string) (initChange, error) {
	path := filepath.Join(root, filepath.FromSlash(antigravitySkillsRel))
	doc, err := readConfig(path)
	if err != nil {
		return initChange{}, fmt.Errorf("file %s bị lỗi cú pháp; tool không sửa nó", path)
	}
	_, statErr := os.Stat(path)
	hasFile := statErr == nil
	raw, hasEntries := doc["entries"]
	entries, isList := raw.([]any)
	if hasEntries && !isList && raw != nil {
		return initChange{path: path, status: "đã đúng"}, nil
	}
	excludeSkills := []string{"orca-orchestrator", "orca-dream"}
	found := false
	changed := false
	for _, item := range entries {
		entry, _ := item.(map[string]any)
		if entry == nil || entry["path"] != ".claude/skills" {
			continue
		}
		found = true
		rawExclude, hasExclude := entry["exclude"]
		excludes, isExcludeList := rawExclude.([]any)
		if hasExclude && !isExcludeList && rawExclude != nil {
			break
		}
		var updated []any
		seen := map[string]bool{}
		for _, v := range excludes {
			s, ok := v.(string)
			if ok && s == "orca-.*" {
				changed = true
				continue
			}
			if ok {
				seen[s] = true
			}
			updated = append(updated, v)
		}
		for _, name := range excludeSkills {
			if !seen[name] {
				updated = append(updated, name)
				changed = true
			}
		}
		if changed {
			entry["exclude"] = updated
		}
		break
	}
	if found && !changed {
		return initChange{path: path, status: "đã đúng"}, nil
	}
	status := "tạo"
	if !found {
		excluded := make([]any, 0, len(excludeSkills))
		for _, name := range excludeSkills {
			excluded = append(excluded, name)
		}
		entries = append(entries, map[string]any{
			"path":    ".claude/skills",
			"exclude": excluded,
		})
		doc["entries"] = entries
		if hasFile {
			status = "thêm .claude/skills"
		}
	} else if hasFile {
		status = "cập nhật .claude/skills"
	}
	text, err := encodeConfigJSON(doc)
	if err != nil {
		return initChange{}, err
	}
	return initChange{path: path, text: text, write: true, status: status}, nil
}

func projectGuardOff(root string) bool {
	off := false
	for _, path := range []string{
		filepath.Join(root, ".claude", "settings.json"),
		projectSettingsPath(root),
	} {
		doc, err := readConfig(path)
		if err != nil {
			continue
		}
		if env, _ := doc["env"].(map[string]any); env != nil {
			if value, ok := env[guardOffKey].(string); ok {
				off = guardIsOff(value)
			}
		}
	}
	return off
}

var oldGuardCommands = []string{
	`wj guard || eval "printf '%s\n' '{\"decision\":\"allow\"}'" || echo {"decision":"allow"}`,
	"wj guard || exit 0",
	"command -v wj >/dev/null 2>&1 && wj guard || true",
}

func isOldGuardCommand(command string) bool {
	return contains(oldGuardCommands, command)
}

func replaceOldGuardHooks(have, kitHooks map[string]any) bool {
	replaced := false
	for event, value := range kitHooks {
		var command string
		entries, _ := value.([]any)
		for _, entry := range entries {
			if commands := hookCommands(entry); len(commands) > 0 && command == "" {
				command = commands[0]
			}
		}
		current, _ := have[event].([]any)
		if command == "" {
			continue
		}
		present := false
		changed := false
		for _, entry := range current {
			present = present || contains(hookCommands(entry), command)
		}
		for _, entry := range current {
			group, _ := entry.(map[string]any)
			hooks, _ := group["hooks"].([]any)
			var kept []any
			for _, hook := range hooks {
				fields, _ := hook.(map[string]any)
				old, _ := fields["command"].(string)
				if fields == nil || !isOldGuardCommand(old) {
					kept = append(kept, hook)
					continue
				}
				changed = true
				if !present {
					fields["command"] = command
					present = true
					kept = append(kept, hook)
				}
			}
			if group != nil && hooks != nil {
				group["hooks"] = kept
			}
		}
		if changed {
			replaced = true
			var groups []any
			for _, entry := range current {
				group, _ := entry.(map[string]any)
				if hooks, isList := group["hooks"].([]any); group != nil && isList && len(hooks) == 0 {
					continue
				}
				groups = append(groups, entry)
			}
			have[event] = groups
		}
	}
	return replaced
}

// kitHistory holds the hash (kitHash) of every file a released kit shipped.
// .tools/release-new-wj-version/write-kit-history.sh writes kit-history.txt
// from the git tags at each release.
//
//go:embed kit-history.txt
var kitHistoryText string

var kitHistory = func() map[string]bool {
	seen := map[string]bool{}
	for _, hash := range strings.Fields(kitHistoryText) {
		seen[hash] = true
	}
	return seen
}()

// planAntigravityHooks adds the wj-guard PreToolUse hook to .agents/hooks.json
// when not in lite mode and WJ_GUARD is not turned off.
func planAntigravityHooks(root string, lite bool) (initChange, bool, error) {
	if lite {
		return initChange{}, false, nil
	}
	data, err := kitFS.ReadFile(kitOrca + "/dot-agents/hooks.json")
	if err != nil {
		return initChange{}, false, err
	}
	var kit map[string]any
	if err := json.Unmarshal(data, &kit); err != nil {
		return initChange{}, false, fmt.Errorf("%s/dot-agents/hooks.json: %w", kitOrca, err)
	}
	path := filepath.Join(root, filepath.FromSlash(antigravityHooksRel))
	doc, err := readConfig(path)
	if err != nil {
		return initChange{}, false, fmt.Errorf("file %s bị lỗi cú pháp; tool không sửa nó", path)
	}
	_, statErr := os.Stat(path)
	hasFile := statErr == nil
	if projectGuardOff(root) {
		if !hasFile {
			return initChange{}, false, nil
		}
		return initChange{path: path, status: "đã đúng"}, true, nil
	}
	// A hook the user changed stays; one an older kit wrote gets the new command.
	if have, exists := doc["wj-guard"]; exists {
		old := false
		if spec, _ := have.(map[string]any); spec != nil {
			groups, _ := spec["PreToolUse"].([]any)
			for _, group := range groups {
				for _, command := range hookCommands(group) {
					old = old || isOldGuardCommand(command)
				}
			}
		}
		if !old {
			return initChange{path: path, status: "đã đúng"}, true, nil
		}
		doc["wj-guard"] = kit["wj-guard"]
		text, err := encodeConfigJSON(doc)
		if err != nil {
			return initChange{}, false, err
		}
		return initChange{path: path, text: text, write: true, status: "cập nhật hook guard sang .tools/guard/guard.mjs"}, true, nil
	}
	doc["wj-guard"] = kit["wj-guard"]
	text, err := encodeConfigJSON(doc)
	if err != nil {
		return initChange{}, false, err
	}
	status := "tạo"
	if hasFile {
		status = "thêm hook guard"
	}
	return initChange{path: path, text: text, write: true, status: status}, true, nil
}

// planLocalMemory keeps Claude Code's auto memory inside the project instead of
// under ~/.claude. The setting needs an absolute path, so it goes in the
// uncommitted settings.local.json; the folder is the main checkout's, so every
// worktree of the repo shares one memory. A value already there is the user's.
func planLocalMemory(root string, _ []string) (initChange, error) {
	path := projectSettingsPath(root)
	doc, err := readConfig(path)
	if err != nil {
		return initChange{}, fmt.Errorf("file %s bị lỗi cú pháp; tool không sửa nó", path)
	}
	if _, set := doc["autoMemoryDirectory"]; set {
		return initChange{path: path, status: "đã đúng"}, nil
	}
	_, statErr := os.Stat(path)
	// This machine's own defaults (skills to switch off) go in once, with the memory folder.
	if data, err := kitFS.ReadFile(kitBase + "/settings.local.json"); err == nil {
		var local map[string]any
		if json.Unmarshal(data, &local) == nil {
			for key, value := range local {
				if _, exists := doc[key]; !exists {
					doc[key] = value
				}
			}
		}
	}
	doc["autoMemoryDirectory"] = filepath.Join(mainRepoRoot(root), ".claude", "memory")
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(doc); err != nil {
		return initChange{}, err
	}
	status := "tạo (memory của Claude Code nằm trong project)"
	if statErr == nil {
		status = "thêm autoMemoryDirectory (memory nằm trong project)"
	}
	return initChange{path: path, text: buf.String(), write: true, status: status}, nil
}

// mergeSettings reports whether it added anything. A rule already in any list
// stays where it is, so a stricter choice the user made is never loosened.
func mergeSettings(doc, kit map[string]any) bool {
	added := false
	for key, value := range kit {
		if key == "permissions" {
			continue
		}
		if _, exists := doc[key]; !exists {
			doc[key] = value
			added = true
			continue
		}
		// env: add the variables the user hasn't set; theirs keep their values.
		have, _ := doc[key].(map[string]any)
		want, _ := value.(map[string]any)
		if key == "hooks" && have != nil {
			added = mergeHooks(have, want) || added
			continue
		}
		if key != "env" || have == nil {
			continue
		}
		for name, setting := range want {
			if _, exists := have[name]; !exists {
				have[name] = setting
				added = true
			}
		}
	}
	source, _ := kit["permissions"].(map[string]any)
	if source == nil {
		return added
	}
	target, _ := doc["permissions"].(map[string]any)
	if target == nil {
		target = map[string]any{}
		doc["permissions"] = target
	}
	existing := map[string]bool{}
	for _, list := range []string{"allow", "ask", "deny"} {
		values, _ := target[list].([]any)
		for _, value := range values {
			if rule, ok := value.(string); ok {
				existing[rule] = true
			}
		}
	}
	for key, value := range source {
		rules, isList := value.([]any)
		if !isList {
			if _, exists := target[key]; !exists {
				target[key] = value
				added = true
			}
			continue
		}
		current, isList := target[key].([]any)
		if had, exists := target[key]; exists && !isList {
			if had != nil {
				continue // not a list: the user's value, leave it
			}
			// null fails Claude Code's settings check; older wj versions wrote it.
			current = []any{}
			added = true
		}
		for _, rule := range rules {
			name, _ := rule.(string)
			if !existing[name] {
				current = append(current, rule)
				existing[name] = true
				added = true
			}
		}
		// Every kit rule can already sit in another list: don't create the
		// list then, a nil one is written as null.
		if current != nil {
			target[key] = current
		}
	}
	return added
}

// mergeHooks adds the kit's hooks to the events the user already has hooks
// for. A kit hook whose command is already there, under any matcher, is left
// as the user set it up.
func mergeHooks(have, want map[string]any) bool {
	added := false
	for event, value := range want {
		entries, _ := value.([]any)
		current, isList := have[event].([]any)
		if _, exists := have[event]; exists && !isList {
			continue
		}
		present := map[string]bool{}
		for _, entry := range current {
			for _, command := range hookCommands(entry) {
				present[command] = true
			}
		}
		for _, entry := range entries {
			commands := hookCommands(entry)
			missing := len(commands) > 0
			for _, command := range commands {
				missing = missing && !present[command]
			}
			if missing {
				current = append(current, entry)
				added = true
			}
		}
		have[event] = current
	}
	return added
}

// hookCommands lists the commands of one matcher entry of a hook event.
func hookCommands(entry any) []string {
	group, _ := entry.(map[string]any)
	hooks, _ := group["hooks"].([]any)
	var commands []string
	for _, hook := range hooks {
		fields, _ := hook.(map[string]any)
		if command, ok := fields["command"].(string); ok {
			commands = append(commands, command)
		}
	}
	return commands
}

func planGitignore(root string, stacks []string) (initChange, error) {
	path := filepath.Join(root, ".gitignore")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return initChange{}, err
	}
	hasFile := err == nil
	present := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		present[strings.TrimSpace(line)] = true
	}
	// .claude/worktrees/ is where Claude Code puts each worker subagent's worktree.
	// Claude Code's own notes in .claude/memory/ are committed: the team shares them.
	// Lessons about this machine stay in CLAUDE.local.md.
	wanted := []string{".tmp/", ".claude/settings.local.json", ".claude/worktrees/", "CLAUDE.local.md"}
	for _, id := range stacks {
		extra, err := kitFS.ReadFile(kitStacks + "/" + id + "/gitignore")
		if err != nil {
			return initChange{}, err
		}
		wanted = append(wanted, strings.Fields(string(extra))...)
	}
	var missing []string
	for _, line := range wanted {
		if !present[line] {
			present[line] = true
			missing = append(missing, line)
		}
	}
	if len(missing) == 0 {
		return initChange{path: path, status: "đã đúng"}, nil
	}
	text := addToWjBlock(string(data), missing)
	status := "tạo"
	if hasFile {
		status = fmt.Sprintf("thêm %d dòng", len(missing))
	}
	return initChange{path: path, text: text, write: true, status: status}, nil
}

func applyInit(root string, stacks []string, changes []initChange, dry, lite bool, out io.Writer) error {
	jobs := "chỉ rule chung"
	if len(stacks) > 0 {
		jobs = "rule chung + " + strings.Join(stacks, ", ")
	}
	if lite {
		jobs += ", bản lite"
	}
	if dry {
		fmt.Fprintf(out, "Xem trước, chưa ghi gì: %s (%s)\n", root, jobs)
	} else {
		fmt.Fprintf(out, "Setup project: %s (%s)\n", root, jobs)
	}
	for _, change := range changes {
		switch {
		case dry:
		case change.remove:
			if err := removeOldFile(change.path); err != nil {
				return err
			}
		case change.backup:
			if err := writeFile(change.path, change.text, false); err != nil {
				return err
			}
		case change.write:
			if err := os.MkdirAll(filepath.Dir(change.path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(change.path, []byte(change.text), 0o644); err != nil {
				return err
			}
		}
		rel, err := filepath.Rel(root, change.path)
		if err != nil {
			rel = change.path
		}
		fmt.Fprintf(out, "  %-62s %s\n", filepath.ToSlash(rel), change.status)
	}
	if lite {
		fmt.Fprintln(out, "\nBản lite: chạy được trên máy không có wj. Không có skill Orca, worker, .tools và hook guard;")
		fmt.Fprintln(out, "muốn thêm thì chạy lại wj init (không -lite). Mở lại Claude Code / Antigravity để nhận settings và skills mới.")
		return nil
	}
	if !isGitRepo(root) {
		fmt.Fprintln(out, "\nProject chưa có git. Worker cần git: chạy git init rồi commit các file này.")
		return nil
	}
	if !dry {
		fmt.Fprintln(out, "\nCommit các file này trước khi chạy worker: worktree của worker chỉ thấy file đã commit.")
		fmt.Fprintln(out, "Mở lại Claude Code để nhận subagent orca-worker và settings mới; mở lại Antigravity để nhận hooks và skills mới.")
	}
	return nil
}

// removeOldFile deletes a file the kit no longer ships, and its folder once
// that is empty.
func removeOldFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("không xoá được %s: %w", path, err)
	}
	// Fails while other files remain there, which is what we want.
	_ = os.Remove(filepath.Dir(path))
	return nil
}

func isGitRepo(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".git"))
	return err == nil
}
