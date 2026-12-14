package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type fetchOptions struct {
	Only    []string
	Add     []string
	Remove  []string
	Dry     bool
	Verbose bool
}

func runFetch(args []string, input io.Reader, out io.Writer, home string) error {
	projectDir := ""
	if cwd, err := os.Getwd(); err == nil {
		projectDir = detectGatewayProjectRoot(cwd, home)
	}
	return runFetchIn(args, input, out, home, projectDir)
}

func detectGatewayProjectRoot(dir, home string) string {
	abs, err := filepath.Abs(dir)
	if err != nil || !isDir(abs) {
		return ""
	}
	root := projectRoot(abs)
	if home != "" && strings.EqualFold(filepath.Clean(root), filepath.Clean(home)) {
		return ""
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return ""
	}
	return root
}

func runFetchIn(args []string, input io.Reader, out io.Writer, home, projectDir string) error {
	sub := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch strings.ToLower(args[0]) {
		case "add", "remove", "rm", "del", "delete", "list":
			sub = strings.ToLower(args[0])
			args = args[1:]
		default:
			return errors.New("cách dùng: wj fetch [add ID1,ID2 | remove ID1,ID2 | list] [-add ID1,ID2] [-remove ID1,ID2] [-only claude,codex,opencode] [-dry-run]")
		}
	}

	flags := flag.NewFlagSet("fetch", flag.ContinueOnError)
	flags.SetOutput(out)
	only := flags.String("only", "", "chỉ áp dụng cho các app này, cách nhau dấu phẩy: claude,codex,opencode")
	addFlag := flags.String("add", "", "tự thêm model tay (cách nhau dấu phẩy); nếu gateway đã có sẽ tự bỏ trùng")
	removeFlag := flags.String("remove", "", "xoá model đã thêm tay (cách nhau dấu phẩy)")
	listFlag := flags.Bool("list", false, "xem danh sách model tự thêm tay (không gọi mạng)")
	dry := flags.Bool("dry-run", false, "chỉ lấy danh sách model và xem trước thay đổi, không ghi file")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	filter := splitList(*only)
	for _, app := range filter {
		if !contains([]string{"claude", "codex", "opencode"}, app) {
			return fmt.Errorf("app %q không hỗ trợ fetch gateway (chọn trong: claude, codex, opencode)", app)
		}
	}

	addIDs := parseCustomModelIDs(*addFlag)
	removeIDs := parseCustomModelIDs(*removeFlag)
	posIDs := parseCustomModelIDs(strings.Join(flags.Args(), ","))

	if sub == "list" || *listFlag {
		if len(posIDs) > 0 || len(addIDs) > 0 || len(removeIDs) > 0 {
			return errors.New("wj fetch list không đi kèm -add, -remove hoặc tên model")
		}
		return printCustomModels(home, out)
	}

	switch sub {
	case "add":
		if len(posIDs) == 0 && len(addIDs) == 0 {
			return promptAndAddCustomModels(input, out, home, projectDir, filter, *dry)
		}
		addIDs = append(addIDs, posIDs...)
	case "remove", "rm", "del", "delete":
		if len(posIDs) == 0 && len(removeIDs) == 0 {
			return promptAndRemoveCustomModels(input, out, home, projectDir, filter, *dry)
		}
		removeIDs = append(removeIDs, posIDs...)
	default:
		if len(posIDs) > 0 {
			return errors.New("cách dùng: wj fetch [add ID1,ID2 | remove ID1,ID2 | list] [-add ID1,ID2] [-remove ID1,ID2] [-only claude,codex,opencode] [-dry-run]")
		}
	}

	return refreshGatewayModelsWithOptions(out, home, projectDir, fetchOptions{
		Only:    filter,
		Add:     addIDs,
		Remove:  removeIDs,
		Dry:     *dry,
		Verbose: true,
	})
}

func refreshGatewayModels(out io.Writer, home, projectDir string, only []string, dry, verbose bool) error {
	return refreshGatewayModelsWithOptions(out, home, projectDir, fetchOptions{
		Only:    only,
		Dry:     dry,
		Verbose: verbose,
	})
}

func refreshGatewayModelsWithOptions(out io.Writer, home, projectDir string, opts fetchOptions) error {
	targets := collectGatewayTargets(home, projectDir, opts.Only, opts.Dry)
	if len(targets) == 0 {
		if len(opts.Only) > 0 {
			return fmt.Errorf("không thấy app nào trong (%s) đang nối gateway; chạy: wj configure %s", strings.Join(opts.Only, ", "), opts.Only[0])
		}
		return errors.New("chưa có app nào nối gateway; chạy: wj configure claude hoặc wj configure codex")
	}

	customStore, err := loadCustomModels(home)
	if err != nil {
		return err
	}
	customChanged := false

	type fetched struct {
		gatewayIDs []string
		manualIDs  []string
		prunedDups []string
		removed    []string
		err        error
	}
	cache := map[string]fetched{}
	printedGateway := map[string]bool{}
	fetchedByKey := map[string][]string{}
	failed := 0

	for _, target := range targets {
		key := gatewayCacheKey(target.Conn)
		result, ok := cache[key]
		if !ok {
			result.gatewayIDs, result.err = discoverModels(target.Conn)
			if result.err == nil {
				var changed bool
				result.manualIDs, result.prunedDups, result.removed, changed = reconcileCustomModels(
					customStore[target.Conn.BaseURL],
					opts.Add,
					opts.Remove,
					result.gatewayIDs,
				)
				if changed {
					customChanged = true
					if len(result.manualIDs) == 0 {
						delete(customStore, target.Conn.BaseURL)
					} else {
						customStore[target.Conn.BaseURL] = result.manualIDs
					}
				}
			}
			cache[key] = result
		}
		if result.err == nil {
			allIDs := mergeUniqueIDs(result.gatewayIDs, result.manualIDs)
			fetchedByKey[key] = allIDs
			if opts.Verbose && !printedGateway[key] {
				printedGateway[key] = true
				if len(result.manualIDs) > 0 {
					fmt.Fprintf(out, "Gateway %s: %d model từ gateway + %d model tự thêm (%s)\n",
						hostOf(target.Conn.BaseURL), len(result.gatewayIDs), len(result.manualIDs), strings.Join(allIDs, ", "))
				} else {
					fmt.Fprintf(out, "Gateway %s: %d model (%s)\n",
						hostOf(target.Conn.BaseURL), len(result.gatewayIDs), strings.Join(result.gatewayIDs, ", "))
				}
				if len(result.prunedDups) > 0 {
					fmt.Fprintf(out, "  bỏ trùng (đã có trên gateway): %s\n", strings.Join(result.prunedDups, ", "))
				}
				if len(result.removed) > 0 {
					fmt.Fprintf(out, "  đã xoá model tự thêm: %s\n", strings.Join(result.removed, ", "))
				}
			}
		}
		line := ""
		err := result.err
		if err == nil {
			line, err = target.Apply(result.gatewayIDs, result.manualIDs)
		}
		if err != nil {
			failed++
			fmt.Fprintf(out, "%s (%s): lỗi - %v\n", target.App, hostOf(target.Conn.BaseURL), err)
			continue
		}
		fmt.Fprintf(out, "%s (%s): %s\n", target.App, hostOf(target.Conn.BaseURL), line)
	}

	if failed == len(targets) {
		return errors.New("không lấy được danh sách model")
	}

	if customChanged {
		if err := saveCustomModels(home, customStore, opts.Dry); err != nil {
			return err
		}
	}

	if len(opts.Only) == 0 || contains(opts.Only, "claude") {
		if lines := refreshSavedGatewayProfiles(home, fetchedByKey, opts.Dry); len(lines) > 0 {
			for _, line := range lines {
				fmt.Fprintln(out, line)
			}
		}
	}

	if opts.Dry {
		fmt.Fprintln(out, "Dry run: chỉ xem trước, chưa ghi file cấu hình nào.")
		return nil
	}
	fmt.Fprintln(out, "Xong. Mở phiên MỚI của app để thấy danh sách và model mới.")
	return nil
}

func gatewayCacheKey(conn connectionProfile) string {
	return conn.BaseURL + "\x00" + conn.Header + "\x00" + conn.Credential
}

func collectGatewayTargets(home, projectDir string, only []string, dry bool) []modelTarget {
	want := func(app string) bool {
		return len(only) == 0 || contains(only, app)
	}
	var targets []modelTarget
	if want("claude") {
		if t := claudeTargetAt(claudeSettingsPath(home), "claude", dry); t != nil {
			targets = append(targets, *t)
		}
		if projectDir != "" {
			if t := claudeTargetAt(projectSettingsPath(projectDir), "claude (project)", dry); t != nil {
				targets = append(targets, *t)
			}
		}
	}
	if want("codex") {
		if t := codexTargetWithDry(home, dry); t != nil {
			targets = append(targets, *t)
		}
	}
	if want("opencode") {
		if t := opencodeTargetIn(opencodeUserDir(home), "opencode", dry); t != nil {
			targets = append(targets, *t)
		}
		if projectDir != "" && !gitTracked(projectDir, "opencode.json") && !gitTracked(projectDir, "opencode.jsonc") {
			if t := opencodeTargetIn(projectDir, "opencode (project)", dry); t != nil {
				targets = append(targets, *t)
			}
		}
	}
	return targets
}

func opencodeUserDir(home string) string {
	root := os.Getenv("XDG_CONFIG_HOME")
	if root == "" {
		root = filepath.Join(home, ".config")
	}
	return filepath.Join(root, "opencode")
}

func modelFamily(id string) string {
	low := strings.ToLower(id)
	for _, fam := range []string{"gpt", "opus", "sonnet", "haiku", "fable"} {
		if strings.Contains(low, fam) {
			return fam
		}
	}
	return ""
}

// upgradeGatewayModel advances a tool's active model to a newer version in the
// same family, or picks a replacement from preferredFamilies if the old model
// was removed from the gateway. Hand-picked models from other families that
// still exist on the gateway stay untouched.
func upgradeGatewayModel(current string, ids []string, preferredFamilies ...string) (string, bool) {
	if len(ids) == 0 {
		return current, false
	}
	pickFallback := func() string {
		for _, fam := range preferredFamilies {
			if m := newestModel(ids, fam); m != "" {
				return m
			}
		}
		return ids[0]
	}
	if current == "" {
		next := pickFallback()
		return next, next != ""
	}
	if fam := modelFamily(current); fam != "" {
		if newest := newestModel(ids, fam); newest != "" && newest != current && (newerModel(newest, current) || !contains(ids, current)) {
			return newest, true
		}
	}
	if contains(ids, current) {
		return current, false
	}
	next := pickFallback()
	return next, next != current
}

func prependModel(first string, ids []string) []string {
	out := make([]string, 0, len(ids)+1)
	if first != "" {
		out = append(out, first)
	}
	for _, id := range ids {
		if id != "" && !contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func diffModelLists(oldIDs, newIDs []string) (added, removed []string) {
	oldSet := map[string]bool{}
	for _, id := range oldIDs {
		oldSet[id] = true
	}
	newSet := map[string]bool{}
	for _, id := range newIDs {
		newSet[id] = true
		if !oldSet[id] {
			added = append(added, id)
		}
	}
	for _, id := range oldIDs {
		if !newSet[id] {
			removed = append(removed, id)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

func formatModelDiff(added, removed []string) string {
	var parts []string
	if len(added) > 0 {
		parts = append(parts, fmt.Sprintf("+%d mới", len(added)))
	}
	if len(removed) > 0 {
		parts = append(parts, fmt.Sprintf("-%d bỏ", len(removed)))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func readCodexCatalogIDs(home string) []string {
	b, err := os.ReadFile(codexCatalogPath(home))
	if err != nil {
		return nil
	}
	var doc struct {
		Models []struct {
			Slug string `json:"slug"`
		} `json:"models"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil
	}
	var ids []string
	for _, m := range doc.Models {
		if m.Slug != "" {
			ids = append(ids, m.Slug)
		}
	}
	return ids
}

func refreshSavedGatewayProfiles(home string, fetchedByKey map[string][]string, dry bool) []string {
	dir := filepath.Join(stateDir(home), "profiles")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var lines []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		p, err := loadProfile(home, name)
		if err != nil || p.Auth != "gateway" {
			continue
		}
		ids, ok := fetchedByKey[gatewayCacheKey(p)]
		if !ok {
			continue
		}
		added, removed := diffModelLists(p.Models, ids)
		if len(added) == 0 && len(removed) == 0 {
			continue
		}
		p.Models = ids
		if err := saveProfile(home, name, p, dry); err != nil {
			lines = append(lines, fmt.Sprintf("profile %s: lỗi lưu - %v", name, err))
			continue
		}
		lines = append(lines, fmt.Sprintf("profile %s (%s): cập nhật %d model%s", name, hostOf(p.BaseURL), len(ids), formatModelDiff(added, removed)))
	}
	return lines
}
