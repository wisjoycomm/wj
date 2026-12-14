package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func customModelsPath(home string) string {
	return filepath.Join(stateDir(home), "custom-models.json")
}

func loadCustomModels(home string) (map[string][]string, error) {
	path := customModelsPath(home)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var store map[string][]string
	if err := json.Unmarshal(data, &store); err != nil || store == nil {
		return nil, fmt.Errorf("file %s bị hỏng JSON; sửa hoặc xoá rồi chạy lại", path)
	}
	clean := map[string][]string{}
	for base, ids := range store {
		norm := base
		if u, err := gatewayURL(base); err == nil {
			norm = u
		}
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id != "" && !contains(clean[norm], id) {
				clean[norm] = append(clean[norm], id)
			}
		}
	}
	return clean, nil
}

func saveCustomModels(home string, store map[string][]string, dry bool) error {
	if dry {
		return nil
	}
	path := customModelsPath(home)
	clean := map[string][]string{}
	for base, ids := range store {
		var kept []string
		for _, id := range ids {
			id = strings.TrimSpace(id)
			if id != "" && !contains(kept, id) {
				kept = append(kept, id)
			}
		}
		if len(kept) > 0 {
			clean[base] = kept
		}
	}
	if len(clean) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func parseCustomModelIDs(raw string) []string {
	var out []string
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" && !contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// reconcileCustomModels merges saved manual models with any newly added/removed IDs,
// and drops any ID that the gateway already returns in /v1/models (dedupe).
func reconcileCustomModels(saved, addIDs, removeIDs, gatewayIDs []string) (activeManual, prunedDups, removed []string, changed bool) {
	candidates := append([]string(nil), saved...)
	for _, id := range addIDs {
		if id != "" && !contains(candidates, id) {
			candidates = append(candidates, id)
		}
	}
	for _, id := range candidates {
		if contains(removeIDs, id) {
			removed = append(removed, id)
			continue
		}
		if contains(gatewayIDs, id) {
			prunedDups = append(prunedDups, id)
			continue
		}
		activeManual = append(activeManual, id)
	}
	changed = !equalStringSlices(saved, activeManual)
	return activeManual, prunedDups, removed, changed
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mergeUniqueIDs(gatewayIDs, manualIDs []string) []string {
	out := make([]string, 0, len(gatewayIDs)+len(manualIDs))
	for _, id := range gatewayIDs {
		if id != "" && !contains(out, id) {
			out = append(out, id)
		}
	}
	for _, id := range manualIDs {
		if id != "" && !contains(out, id) {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func printCustomModels(home string, out io.Writer) error {
	store, err := loadCustomModels(home)
	if err != nil {
		return err
	}
	if len(store) == 0 {
		fmt.Fprintln(out, "Chưa có model tự thêm tay nào. Thêm bằng: wj fetch add TEN_MODEL")
		return nil
	}
	bases := make([]string, 0, len(store))
	for base := range store {
		bases = append(bases, base)
	}
	sort.Strings(bases)
	fmt.Fprintln(out, "Model tự thêm tay (sẽ tự bỏ nếu gateway đã trả về trong /v1/models):")
	for _, base := range bases {
		fmt.Fprintf(out, "  %s: %s\n", hostOf(base), strings.Join(store[base], ", "))
	}
	return nil
}

func manageCustomModelsMenu(input io.Reader, out io.Writer, home, projectDir string) error {
	targets := collectGatewayTargets(home, projectDir, nil, true)
	if len(targets) == 0 {
		return errors.New("chưa có app nào nối gateway; chọn mục 1 để kết nối trước")
	}
	store, err := loadCustomModels(home)
	if err != nil {
		return err
	}

	var activeManual []string
	seenBase := map[string]bool{}
	for _, t := range targets {
		if seenBase[t.Conn.BaseURL] {
			continue
		}
		seenBase[t.Conn.BaseURL] = true
		for _, id := range store[t.Conn.BaseURL] {
			if !contains(activeManual, id) {
				activeManual = append(activeManual, id)
			}
		}
	}

	if len(activeManual) > 0 {
		fmt.Fprintf(out, "\nModel tự thêm tay hiện có: %s\n", strings.Join(activeManual, ", "))
	} else {
		fmt.Fprintln(out, "\nChưa có model tự thêm tay nào.")
	}

	ids := []string{"add"}
	labels := []string{"Thêm model tay mới (nếu trùng gateway sẽ tự bỏ, chưa có sẽ lưu và áp dụng ngay)"}
	if len(activeManual) > 0 {
		ids = append(ids, "remove")
		labels = append(labels, "Xoá model đã thêm tay")
	}
	choice, err := pickOne(input, out, "Quản lý model tự thêm tay cho gateway:", ids, labels, 1)
	if err != nil || choice == "" {
		return err
	}
	switch choice {
	case "add":
		return promptAndAddCustomModels(input, out, home, projectDir, nil, false)
	case "remove":
		return promptAndRemoveCustomModels(input, out, home, projectDir, nil, false)
	}
	return nil
}

func promptAndAddCustomModels(input io.Reader, out io.Writer, home, projectDir string, only []string, dry bool) error {
	raw := menuAnswer(input, out, "Nhập tên model cần thêm tay (cách nhau dấu phẩy, vd cc/claude-opus-4-7, cx/gpt-5.5; Enter hoặc 0 = huỷ)")
	if raw == "" || raw == "0" {
		return errCancelled
	}
	addIDs := parseCustomModelIDs(raw)
	if len(addIDs) == 0 {
		return errCancelled
	}
	return refreshGatewayModelsWithOptions(out, home, projectDir, fetchOptions{
		Only:    only,
		Add:     addIDs,
		Dry:     dry,
		Verbose: true,
	})
}

func promptAndRemoveCustomModels(input io.Reader, out io.Writer, home, projectDir string, only []string, dry bool) error {
	targets := collectGatewayTargets(home, projectDir, only, true)
	if len(targets) == 0 {
		return errors.New("chưa có app nào nối gateway; chạy: wj configure claude hoặc wj configure codex")
	}
	store, err := loadCustomModels(home)
	if err != nil {
		return err
	}
	var items []checkItem
	seen := map[string]bool{}
	for _, t := range targets {
		for _, id := range store[t.Conn.BaseURL] {
			if seen[id] {
				continue
			}
			seen[id] = true
			items = append(items, checkItem{
				ID:    id,
				Label: id,
				Note:  hostOf(t.Conn.BaseURL),
				Group: "Model tự thêm tay",
			})
		}
	}
	if len(items) == 0 {
		fmt.Fprintln(out, "Chưa có model tự thêm tay nào để xoá.")
		return nil
	}
	picked, err := pickChecklist(input, out, items, checklistOptions{
		Title:       "Tick các model tự thêm tay cần xoá:",
		ActionLabel: "Xoá",
	})
	if err != nil {
		return err
	}
	if len(picked) == 0 {
		return errCancelled
	}
	return refreshGatewayModelsWithOptions(out, home, projectDir, fetchOptions{
		Only:    only,
		Remove:  picked,
		Dry:     dry,
		Verbose: true,
	})
}
