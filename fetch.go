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

func runFetch(args []string, out io.Writer, home string) error {
	projectDir := ""
	if cwd, err := os.Getwd(); err == nil {
		projectDir = detectGatewayProjectRoot(cwd, home)
	}
	return runFetchIn(args, out, home, projectDir)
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

func runFetchIn(args []string, out io.Writer, home, projectDir string) error {
	flags := flag.NewFlagSet("fetch", flag.ContinueOnError)
	flags.SetOutput(out)
	only := flags.String("only", "", "chỉ áp dụng cho các app này, cách nhau dấu phẩy: claude,codex,opencode")
	dry := flags.Bool("dry-run", false, "chỉ lấy danh sách model và xem trước thay đổi, không ghi file")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("cách dùng: wj fetch [-only claude,codex,opencode] [-dry-run]")
	}
	filter := splitList(*only)
	for _, app := range filter {
		if !contains([]string{"claude", "codex", "opencode"}, app) {
			return fmt.Errorf("app %q không hỗ trợ fetch gateway (chọn trong: claude, codex, opencode)", app)
		}
	}
	return refreshGatewayModels(out, home, projectDir, filter, *dry, true)
}

func refreshGatewayModels(out io.Writer, home, projectDir string, only []string, dry, verbose bool) error {
	targets := collectGatewayTargets(home, projectDir, only, dry)
	if len(targets) == 0 {
		if len(only) > 0 {
			return fmt.Errorf("không thấy app nào trong (%s) đang nối gateway; chạy: wj configure %s", strings.Join(only, ", "), only[0])
		}
		return errors.New("chưa có app nào nối gateway; chạy: wj configure claude hoặc wj configure codex")
	}

	type fetched struct {
		ids []string
		err error
	}
	cache := map[string]fetched{}
	printedGateway := map[string]bool{}
	fetchedByKey := map[string][]string{}
	failed := 0

	for _, target := range targets {
		key := gatewayCacheKey(target.Conn)
		result, ok := cache[key]
		if !ok {
			result.ids, result.err = discoverModels(target.Conn)
			cache[key] = result
		}
		if result.err == nil {
			fetchedByKey[key] = result.ids
			if verbose && !printedGateway[key] {
				printedGateway[key] = true
				fmt.Fprintf(out, "Gateway %s: %d model (%s)\n", hostOf(target.Conn.BaseURL), len(result.ids), strings.Join(result.ids, ", "))
			}
		}
		line := ""
		err := result.err
		if err == nil {
			line, err = target.Apply(result.ids)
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

	if len(only) == 0 || contains(only, "claude") {
		if lines := refreshSavedGatewayProfiles(home, fetchedByKey, dry); len(lines) > 0 {
			for _, line := range lines {
				fmt.Fprintln(out, line)
			}
		}
	}

	if dry {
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
