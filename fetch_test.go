package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func fakeFetchGateway(t *testing.T, modelIDs []string, onMessages func(model string) bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	savedVerify := verifyClaudeModels
	verifyClaudeModels = probeClaudeModels
	t.Cleanup(func() { verifyClaudeModels = savedVerify })
	var msgCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, "unauthorized "+testKey)
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
			type item struct {
				ID string `json:"id"`
			}
			var data []item
			for _, id := range modelIDs {
				data = append(data, item{ID: id})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/messages") {
			msgCalls.Add(1)
			var req struct {
				Model string `json:"model"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			ok := true
			if onMessages != nil {
				ok = onMessages(req.Model)
			}
			if ok {
				fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\n")
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	return server, &msgCalls
}

func TestFetchUpdatesAllToolsAndUpgradesNewestModels(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	server, _ := fakeFetchGateway(t, []string{
		"cc/claude-opus-5-6",
		"cc/claude-sonnet-5-6",
		"cc/claude-haiku-5-5",
		"cx/gpt-5.4",
		"ds/deepseek-v4",
	}, func(model string) bool {
		return model != "ds/deepseek-v4"
	})

	home := t.TempDir()
	claudeInit, _ := json.Marshal(map[string]any{
		"model": "cc/claude-opus-5-5",
		"theme": "dark",
		"env": map[string]any{
			"ANTHROPIC_BASE_URL":           server.URL,
			"ANTHROPIC_AUTH_TOKEN":         testKey,
			"ANTHROPIC_DEFAULT_OPUS_MODEL": "cc/claude-opus-5-5",
		},
	})
	writeTestFile(t, claudeSettingsPath(home), string(claudeInit))
	if _, err := applyCodexModels(home, "gateway", server.URL+"/v1", testKey, "cx/gpt-5.3", "gateway", []string{"cx/gpt-5.3"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := setupOpenCode(home, server.URL+"/v1", testKey, []string{"cx/gpt-5.3", "cc/claude-opus-5-5"}, "gateway", false); err != nil {
		t.Fatal(err)
	}
	if err := saveProfile(home, "adnx", connectionProfile{
		Auth:       "gateway",
		BaseURL:    server.URL + "/v1",
		Credential: testKey,
		Header:     "bearer",
		Models:     []string{"cc/claude-opus-5-5", "cx/gpt-5.3"},
	}, false); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runFetchIn(nil, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Contains(text, testKey) {
		t.Fatalf("key leaked in output:\n%s", text)
	}
	for _, want := range []string{
		"Gateway ",
		"cc/claude-opus-5-5 → cc/claude-opus-5-6",
		"cx/gpt-5.3 → cx/gpt-5.4",
		"profile adnx",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}

	// Verify Claude settings updated: tiers upgraded, missing tiers filled, non-Claude verified picker updated.
	var claudeGot struct {
		Model       string            `json:"model"`
		Theme       string            `json:"theme"`
		Env         map[string]string `json:"env"`
		ModelPicker struct {
			Options []struct {
				Model string `json:"model"`
			} `json:"options"`
		} `json:"modelPicker"`
	}
	if err := json.Unmarshal([]byte(readText(t, claudeSettingsPath(home))), &claudeGot); err != nil {
		t.Fatal(err)
	}
	if claudeGot.Model != "cc/claude-opus-5-6" || claudeGot.Theme != "dark" {
		t.Errorf("claude model/theme = %+v", claudeGot)
	}
	if claudeGot.Env["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "cc/claude-opus-5-6" ||
		claudeGot.Env["ANTHROPIC_DEFAULT_SONNET_MODEL"] != "cc/claude-sonnet-5-6" ||
		claudeGot.Env["ANTHROPIC_DEFAULT_HAIKU_MODEL"] != "cc/claude-haiku-5-5" ||
		claudeGot.Env["CLAUDE_CODE_SUBAGENT_MODEL"] != "cc/claude-haiku-5-5" ||
		claudeGot.Env["CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY"] != "1" {
		t.Errorf("claude env = %+v", claudeGot.Env)
	}
	if len(claudeGot.ModelPicker.Options) != 1 || claudeGot.ModelPicker.Options[0].Model != "cx/gpt-5.4" {
		t.Errorf("claude picker = %+v", claudeGot.ModelPicker.Options)
	}

	// Verify Codex upgraded default model and refreshed catalog.
	codexDoc, err := readConfig(codexConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if codexDoc["model"] != "cx/gpt-5.4" {
		t.Errorf("codex model = %v, want cx/gpt-5.4", codexDoc["model"])
	}
	catalogText := readText(t, codexCatalogPath(home))
	if !strings.Contains(catalogText, "cx/gpt-5.4") || !strings.Contains(catalogText, "cc/claude-opus-5-6") {
		t.Errorf("codex catalog missing new models:\n%s", catalogText)
	}

	// Verify OpenCode upgraded default model and refreshed provider models without stale cx/gpt-5.3.
	ocText := readText(t, filepath.Join(home, ".config", "opencode", "opencode.json"))
	if !strings.Contains(ocText, `"model": "gateway/cx/gpt-5.4"`) || strings.Contains(ocText, "cx/gpt-5.3") {
		t.Errorf("opencode config:\n%s", ocText)
	}

	// Verify saved gateway profile updated.
	prof, err := loadProfile(home, "adnx")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(prof.Models, "cx/gpt-5.4") || !contains(prof.Models, "cc/claude-opus-5-6") {
		t.Errorf("saved profile models = %v", prof.Models)
	}
}

func TestFetchReplacesRemovedGatewayModels(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	server, _ := fakeFetchGateway(t, []string{"cc/claude-opus-6", "cx/gpt-6"}, nil)
	home := t.TempDir()

	if _, err := applyCodexModels(home, "gateway", server.URL+"/v1", testKey, "legacy/removed-model", "gateway", []string{"legacy/removed-model"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := setupOpenCode(home, server.URL+"/v1", testKey, []string{"legacy/removed-model"}, "gateway", false); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runFetchIn(nil, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	codexDoc, err := readConfig(codexConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	if codexDoc["model"] != "cx/gpt-6" {
		t.Errorf("codex model = %v, want cx/gpt-6", codexDoc["model"])
	}
	ocText := readText(t, filepath.Join(home, ".config", "opencode", "opencode.json"))
	if !strings.Contains(ocText, `"model": "gateway/cc/claude-opus-6"`) || strings.Contains(ocText, "legacy/removed-model") {
		t.Errorf("opencode did not replace removed model:\n%s", ocText)
	}
}

func TestFetchOnlyFilterAndDryRun(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	server, msgCalls := fakeFetchGateway(t, []string{"cc/claude-opus-9", "cx/gpt-9"}, nil)
	home := t.TempDir()

	claudeInit, _ := json.Marshal(map[string]any{
		"model": "cc/claude-opus-8",
		"env": map[string]any{
			"ANTHROPIC_BASE_URL":           server.URL,
			"ANTHROPIC_AUTH_TOKEN":         testKey,
			"ANTHROPIC_DEFAULT_OPUS_MODEL": "cc/claude-opus-8",
		},
	})
	writeTestFile(t, claudeSettingsPath(home), string(claudeInit))
	if _, err := applyCodexModels(home, "gateway", server.URL+"/v1", testKey, "cx/gpt-8", "gateway", []string{"cx/gpt-8"}, false); err != nil {
		t.Fatal(err)
	}

	// Dry run must NOT write files and must NOT send /v1/messages probes.
	var dryOut bytes.Buffer
	if err := runFetchIn([]string{"-dry-run"}, strings.NewReader(""), &dryOut, home, ""); err != nil {
		t.Fatal(err)
	}
	if msgCalls.Load() != 0 {
		t.Errorf("dry-run sent %d /v1/messages probes", msgCalls.Load())
	}
	if !strings.Contains(dryOut.String(), "Dry run:") || !strings.Contains(dryOut.String(), "cx/gpt-8 → cx/gpt-9") {
		t.Errorf("dry-run output:\n%s", dryOut.String())
	}
	codexDoc, _ := readConfig(codexConfigPath(home))
	if codexDoc["model"] != "cx/gpt-8" {
		t.Errorf("dry-run modified codex model to %v", codexDoc["model"])
	}

	// -only codex updates only Codex and leaves Claude untouched.
	var onlyOut bytes.Buffer
	if err := runFetchIn([]string{"-only", "codex"}, strings.NewReader(""), &onlyOut, home, ""); err != nil {
		t.Fatal(err)
	}
	codexDoc, _ = readConfig(codexConfigPath(home))
	if codexDoc["model"] != "cx/gpt-9" {
		t.Errorf("codex not updated: %v", codexDoc["model"])
	}
	if strings.Contains(readText(t, claudeSettingsPath(home)), "cc/claude-opus-9") {
		t.Errorf("claude should not have been touched by -only codex")
	}

	// Invalid -only app rejected.
	if err := runFetchIn([]string{"-only", "cursor"}, strings.NewReader(""), &onlyOut, home, ""); err == nil {
		t.Error("expected error for unsupported -only app")
	}
}

func TestFetchUpdatesProjectScopedConfigs(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	server, _ := fakeFetchGateway(t, []string{"cc/claude-opus-9", "cx/gpt-9"}, nil)
	home := t.TempDir()
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}

	claudeLocal, _ := json.Marshal(map[string]any{
		"model": "cc/claude-opus-8",
		"env": map[string]any{
			"ANTHROPIC_BASE_URL":           server.URL,
			"ANTHROPIC_AUTH_TOKEN":         testKey,
			"ANTHROPIC_DEFAULT_OPUS_MODEL": "cc/claude-opus-8",
		},
	})
	writeTestFile(t, projectSettingsPath(proj), string(claudeLocal))
	if _, err := applyOpenCodeIn(proj, server.URL+"/v1", testKey, []string{"cx/gpt-8"}, "gateway", "@ai-sdk/openai-compatible", false); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := runFetchIn(nil, strings.NewReader(""), &out, home, proj); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "claude (project)") || !strings.Contains(out.String(), "opencode (project)") {
		t.Errorf("project targets missing:\n%s", out.String())
	}
	if !strings.Contains(readText(t, projectSettingsPath(proj)), "cc/claude-opus-9") {
		t.Errorf("project claude settings not updated")
	}
	if !strings.Contains(readText(t, filepath.Join(proj, "opencode.json")), `"model": "gateway/cx/gpt-9"`) {
		t.Errorf("project opencode.json not updated")
	}
}

func TestFetchHelpAndMenuWiring(t *testing.T) {
	var out bytes.Buffer
	if err := runApp([]string{"help", "fetch"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "wj fetch add") {
		t.Errorf("help fetch output:\n%s", out.String())
	}

	out.Reset()
	if err := agentConfigMenu(strings.NewReader("0\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "(wj fetch)") || !strings.Contains(out.String(), "(wj fetch add)") {
		t.Errorf("agentConfigMenu missing wj fetch entries:\n%s", out.String())
	}
}

func TestFetchAddManualModelsAndAutoPruneDuplicates(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	savedVerify := verifyClaudeModels
	verifyClaudeModels = probeClaudeModels
	t.Cleanup(func() { verifyClaudeModels = savedVerify })

	gatewayModels := []string{"cc/claude-opus-5-5", "cx/gpt-5.3"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
			type item struct {
				ID string `json:"id"`
			}
			var data []item
			for _, id := range gatewayModels {
				data = append(data, item{ID: id})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/messages") {
			fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\n")
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)

	home := t.TempDir()
	claudeInit, _ := json.Marshal(map[string]any{
		"model": "cc/claude-opus-5-5",
		"env": map[string]any{
			"ANTHROPIC_BASE_URL":           server.URL,
			"ANTHROPIC_AUTH_TOKEN":         testKey,
			"ANTHROPIC_DEFAULT_OPUS_MODEL": "cc/claude-opus-5-5",
		},
	})
	writeTestFile(t, claudeSettingsPath(home), string(claudeInit))
	if _, err := applyCodexModels(home, "gateway", server.URL+"/v1", testKey, "cx/gpt-5.3", "gateway", []string{"cx/gpt-5.3"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := setupOpenCode(home, server.URL+"/v1", testKey, []string{"cx/gpt-5.3"}, "gateway", false); err != nil {
		t.Fatal(err)
	}

	// Add 2 unlisted models + 1 duplicate already returned by gateway (cx/gpt-5.3).
	var out bytes.Buffer
	if err := runFetchIn([]string{"add", "cc/claude-opus-5-6,cx/gpt-5.3,cx/gpt-5.4"}, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"2 model tự thêm",
		"bỏ trùng (đã có trên gateway): cx/gpt-5.3",
		"cc/claude-opus-5-5 → cc/claude-opus-5-6",
		"cx/gpt-5.3 → cx/gpt-5.4",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("add output missing %q:\n%s", want, text)
		}
	}

	// Custom store must keep only the 2 non-duplicate models.
	store, err := loadCustomModels(home)
	if err != nil {
		t.Fatal(err)
	}
	gotManual := store[server.URL+"/v1"]
	if len(gotManual) != 2 || gotManual[0] != "cc/claude-opus-5-6" || gotManual[1] != "cx/gpt-5.4" {
		t.Fatalf("custom store = %v, want [cc/claude-opus-5-6 cx/gpt-5.4]", gotManual)
	}

	// Claude settings must include the manually added Claude-named model in /model picker AND upgrade opus pin.
	var claudeGot struct {
		Model       string            `json:"model"`
		Env         map[string]string `json:"env"`
		ModelPicker struct {
			Options []struct {
				Model string `json:"model"`
			} `json:"options"`
		} `json:"modelPicker"`
	}
	if err := json.Unmarshal([]byte(readText(t, claudeSettingsPath(home))), &claudeGot); err != nil {
		t.Fatal(err)
	}
	if claudeGot.Model != "cc/claude-opus-5-6" || claudeGot.Env["ANTHROPIC_DEFAULT_OPUS_MODEL"] != "cc/claude-opus-5-6" {
		t.Errorf("claude did not upgrade to manual opus: %+v", claudeGot)
	}
	var pickerIDs []string
	for _, opt := range claudeGot.ModelPicker.Options {
		pickerIDs = append(pickerIDs, opt.Model)
	}
	if !contains(pickerIDs, "cc/claude-opus-5-6") || !contains(pickerIDs, "cx/gpt-5.4") {
		t.Errorf("claude picker missing manual models: %v", pickerIDs)
	}

	// Codex and OpenCode both receive the manual models and upgrade defaults.
	codexDoc, _ := readConfig(codexConfigPath(home))
	if codexDoc["model"] != "cx/gpt-5.4" {
		t.Errorf("codex model = %v, want cx/gpt-5.4", codexDoc["model"])
	}
	if slugs := readCodexCatalogIDs(home); !contains(slugs, "cc/claude-opus-5-6") || !contains(slugs, "cx/gpt-5.4") || len(slugs) != 4 {
		t.Errorf("codex catalog slugs = %v", slugs)
	}
	if oc := readText(t, filepath.Join(home, ".config", "opencode", "opencode.json")); !strings.Contains(oc, `"model": "gateway/cx/gpt-5.4"`) || !strings.Contains(oc, "cc/claude-opus-5-6") {
		t.Errorf("opencode missing manual models:\n%s", oc)
	}

	// Now gateway officially adds cc/claude-opus-5-6 -> next `wj fetch` auto-prunes it from custom-models.json!
	gatewayModels = []string{"cc/claude-opus-5-5", "cc/claude-opus-5-6", "cx/gpt-5.3"}
	out.Reset()
	if err := runFetchIn(nil, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "bỏ trùng (đã có trên gateway): cc/claude-opus-5-6") {
		t.Errorf("expected auto-prune message:\n%s", out.String())
	}
	store, err = loadCustomModels(home)
	if err != nil {
		t.Fatal(err)
	}
	if got := store[server.URL+"/v1"]; len(got) != 1 || got[0] != "cx/gpt-5.4" {
		t.Errorf("custom store after gateway caught up = %v, want [cx/gpt-5.4]", got)
	}

	// `wj fetch list` shows remaining manual model without network.
	out.Reset()
	if err := runFetchIn([]string{"list"}, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "cx/gpt-5.4") {
		t.Errorf("list output missing cx/gpt-5.4:\n%s", out.String())
	}

	// `wj fetch remove cx/gpt-5.4` removes it and cleans up custom-models.json.
	out.Reset()
	if err := runFetchIn([]string{"remove", "cx/gpt-5.4"}, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "đã xoá model tự thêm: cx/gpt-5.4") {
		t.Errorf("remove output:\n%s", out.String())
	}
	if _, err := os.Stat(customModelsPath(home)); !os.IsNotExist(err) {
		t.Errorf("custom-models.json should be removed when empty, err=%v", err)
	}
	if slugs := readCodexCatalogIDs(home); contains(slugs, "cx/gpt-5.4") {
		t.Errorf("codex catalog still has removed manual model: %v", slugs)
	}
}

func TestFetchInteractiveAddAndDryRunManual(t *testing.T) {
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")

	server, _ := fakeFetchGateway(t, []string{"cx/gpt-5.3"}, nil)
	home := t.TempDir()
	if _, err := applyCodexModels(home, "gateway", server.URL+"/v1", testKey, "cx/gpt-5.3", "gateway", []string{"cx/gpt-5.3"}, false); err != nil {
		t.Fatal(err)
	}

	// Dry run -add must not persist custom-models.json or modify Codex config.
	var out bytes.Buffer
	if err := runFetchIn([]string{"-dry-run", "-add", "cx/gpt-5.5"}, strings.NewReader(""), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(customModelsPath(home)); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote custom-models.json")
	}

	// Interactive `wj fetch add` reads model ID from input and applies it.
	out.Reset()
	if err := runFetchIn([]string{"add"}, strings.NewReader("cx/gpt-5.5\n"), &out, home, ""); err != nil {
		t.Fatal(err)
	}
	codexDoc, _ := readConfig(codexConfigPath(home))
	if codexDoc["model"] != "cx/gpt-5.5" {
		t.Errorf("interactive add did not apply cx/gpt-5.5 to codex: %v", codexDoc["model"])
	}
}
