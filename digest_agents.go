package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func readDigestAll(home, root string, since time.Time) *digestReport {
	report := newDigestReport()
	member := map[string]bool{}
	report.readClaudeDirs(claudeDataDirs(home), root, since, member)
	report.readCodexDirs(codexSessionDirs(home), root, since, member)
	report.readAntigravityRoots(antigravityRoots(home), root, since, member)
	sort.SliceStable(report.errors, func(a, b int) bool { return report.errors[a].when.Before(report.errors[b].when) })
	return report
}

func inProjectCached(cwd, root string, member map[string]bool) bool {
	if cwd == "" {
		return false
	}
	if ours, known := member[cwd]; known {
		return ours
	}
	ours := inProject(cwd, root)
	member[cwd] = ours
	return ours
}

func shortenInput(text, root string) string {
	prefixes := []string{root, filepath.ToSlash(root), strings.ReplaceAll(root, `\`, `\\`)}
	if len(root) >= 2 && root[1] == ':' {
		alt := strings.ToUpper(root[:1]) + root[1:]
		if alt == root {
			alt = strings.ToLower(root[:1]) + root[1:]
		}
		prefixes = append(prefixes, alt, filepath.ToSlash(alt), strings.ReplaceAll(alt, `\`, `\\`))
	}
	for _, prefix := range prefixes {
		if prefix != "" {
			text = strings.ReplaceAll(text, prefix, ".")
		}
	}
	return cutRunes(strings.Join(strings.Fields(text), " "), 120)
}

func (r *digestReport) ensureSession(key string, sub bool, agent agentMeta, when time.Time) *digestSession {
	s := r.sessions[key]
	if s == nil {
		s = &digestSession{id: key, sub: sub, agent: agent, first: when}
		r.sessions[key] = s
	}
	if when.After(s.last) {
		s.last = when
	}
	if s.first.IsZero() || (!when.IsZero() && when.Before(s.first)) {
		s.first = when
	}
	return s
}

func forEachJSONLine(path string, fn func([]byte) bool) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	reader := bufio.NewReaderSize(f, 256<<10)
	for {
		raw, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(raw)) > 0 {
			if !fn(raw) {
				return
			}
		}
		if err != nil {
			if err != io.EOF {
				return
			}
			return
		}
	}
}

// --- Codex sessions ---

var (
	codexExitPattern     = regexp.MustCompile(`(?m)^(?:Process exited with code|Exit code:?)\s+(\d+)\b`)
	codexFailLinePattern = regexp.MustCompile(`(?i)^(?:apply_patch verification failed|command rejected|execution rejected|error:|fatal:)`)
)

func codexSessionDirs(home string) []string {
	base := filepath.Dir(codexConfigPath(home))
	return []string{
		filepath.Join(base, "sessions"),
		filepath.Join(base, "archived_sessions"),
	}
}

func (r *digestReport) readCodexDirs(dirs []string, root string, since time.Time, member map[string]bool) {
	for _, dir := range dirs {
		if !isDir(dir) {
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.EqualFold(filepath.Ext(path), ".jsonl") {
				return nil
			}
			if info, err := entry.Info(); err != nil || info.ModTime().Before(since) {
				return nil
			}
			r.readCodexFile(path, root, since, member)
			return nil
		})
	}
}

type codexPendingCall struct {
	tool  string
	input string
}

func (r *digestReport) readCodexFile(path, root string, since time.Time, member map[string]bool) {
	sessionID, _ := sessionOf(path)
	var cwd string
	var inProj bool
	var checkedCwd bool
	var sawTurnContext bool
	var lastTotal int64
	pending := map[string]codexPendingCall{}

	forEachJSONLine(path, func(raw []byte) bool {
		var line struct {
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Payload   struct {
				Type      string          `json:"type"`
				ID        string          `json:"id"`
				Cwd       string          `json:"cwd"`
				Name      string          `json:"name"`
				CallID    string          `json:"call_id"`
				Arguments string          `json:"arguments"`
				Input     string          `json:"input"`
				Output    json.RawMessage `json:"output"`
				Role      string          `json:"role"`
				Action    struct {
					Command []string `json:"command"`
				} `json:"action"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				Usage codexTokens `json:"usage"`
				Info  struct {
					Last  codexTokens `json:"last_token_usage"`
					Total codexTokens `json:"total_token_usage"`
				} `json:"info"`
			} `json:"payload"`
		}
		if json.Unmarshal(raw, &line) != nil {
			return true
		}
		p := line.Payload
		if line.Type == "session_meta" && p.ID != "" {
			sessionID = p.ID
		}
		if p.Cwd != "" {
			cwd = p.Cwd
			checkedCwd = true
			inProj = inProjectCached(cwd, root, member)
			if !inProj {
				return false
			}
		}
		when, err := time.Parse(time.RFC3339Nano, line.Timestamp)
		if err != nil {
			return true
		}
		if line.Type == "turn_context" {
			if checkedCwd && inProj && !when.Before(since) {
				s := r.ensureSession(sessionID, false, agentMeta{Type: "codex"}, when)
				s.turns++
				sawTurnContext = true
			}
			return true
		}
		if !inProj || when.Before(since) {
			return true
		}
		switch line.Type {
		case "token_usage_record":
			s := r.ensureSession(sessionID, false, agentMeta{Type: "codex"}, when)
			if p.Usage.Input > s.peak {
				s.peak = p.Usage.Input
			}
		case "event_msg":
			if p.Type == "token_count" {
				s := r.ensureSession(sessionID, false, agentMeta{Type: "codex"}, when)
				ctx := p.Info.Last.Input
				if ctx == 0 && p.Info.Total.Input > lastTotal {
					ctx = p.Info.Total.Input - lastTotal
					lastTotal = p.Info.Total.Input
				} else if p.Info.Total.Input > lastTotal {
					lastTotal = p.Info.Total.Input
				}
				if ctx > s.peak {
					s.peak = ctx
				}
			}
		case "response_item":
			switch p.Type {
			case "function_call", "custom_tool_call":
				pending[p.CallID] = codexPendingCall{
					tool:  p.Name,
					input: codexToolInput(p.Arguments, p.Input, root),
				}
			case "local_shell_call":
				pending[p.CallID] = codexPendingCall{
					tool:  "local_shell",
					input: shortenInput(strings.Join(p.Action.Command, " "), root),
				}
			case "function_call_output", "custom_tool_call_output":
				call, ok := pending[p.CallID]
				delete(pending, p.CallID)
				if !ok {
					call = codexPendingCall{tool: "?"}
				}
				seenKey := "codex:" + sessionID + ":" + p.CallID
				if p.CallID != "" && r.seen[seenKey] {
					return true
				}
				if p.CallID != "" {
					r.seen[seenKey] = true
				}
				s := r.ensureSession(sessionID, false, agentMeta{Type: "codex"}, when)
				outText, failed := parseCodexOutput(call.tool, p.Output)
				if tokens := int64(len(outText) / 4); tokens >= bigResultTokens {
					r.big = append(r.big, digestResult{session: sessionID, tool: call.tool, input: call.input, tokens: tokens})
				}
				if failed {
					s.errors++
					r.errors = append(r.errors, digestError{
						session: sessionID,
						when:    when,
						tool:    call.tool,
						input:   call.input,
						text:    problemLine(outText),
						denied:  deniedPattern.MatchString(cutRunes(outText, 400)),
					})
				}
			case "message":
				s := r.ensureSession(sessionID, false, agentMeta{Type: "codex"}, when)
				var joined []string
				for _, item := range p.Content {
					if item.Text != "" {
						joined = append(joined, item.Text)
					}
				}
				text := strings.Join(joined, "\n")
				switch p.Role {
				case "user":
					if s.title == "" && text != "" {
						s.title = cutRunes(strings.Join(strings.Fields(text), " "), 80)
					}
				case "assistant":
					if !sawTurnContext && text != "" {
						s.turns++
					}
					r.recordHandovers(text, sessionID)
				}
			}
		}
		return true
	})
}

func codexToolInput(arguments, rawInput, root string) string {
	var text string
	if arguments != "" {
		var args map[string]any
		if json.Unmarshal([]byte(arguments), &args) == nil {
			for _, field := range []string{"cmd", "command", "file_path", "path", "workdir", "pattern", "query", "url"} {
				if v, ok := args[field].(string); ok && v != "" {
					text = v
					break
				}
			}
		}
		if text == "" {
			text = arguments
		}
	}
	if text == "" && rawInput != "" {
		for _, line := range strings.Split(rawInput, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				text = line
				break
			}
		}
	}
	return shortenInput(text, root)
}

func parseCodexOutput(tool string, raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		// Some Codex tools serialize a JSON object inside the output string.
		if trimmed := strings.TrimSpace(s); strings.HasPrefix(trimmed, "{") {
			var obj struct {
				Output   string `json:"output"`
				Error    string `json:"error"`
				Metadata struct {
					ExitCode *int `json:"exit_code"`
				} `json:"metadata"`
			}
			if json.Unmarshal([]byte(trimmed), &obj) == nil && (obj.Output != "" || obj.Error != "" || obj.Metadata.ExitCode != nil) {
				text := obj.Output
				if obj.Error != "" {
					if text != "" {
						text = obj.Error + "\n" + text
					} else {
						text = obj.Error
					}
				}
				failed := (obj.Metadata.ExitCode != nil && *obj.Metadata.ExitCode != 0) || obj.Error != "" || codexExplicitError(tool, text)
				return text, failed
			}
		}
		return s, codexExplicitError(tool, s)
	}
	var obj struct {
		Output   string `json:"output"`
		Error    string `json:"error"`
		Metadata struct {
			ExitCode *int `json:"exit_code"`
		} `json:"metadata"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		text := obj.Output
		if obj.Error != "" {
			if text != "" {
				text = obj.Error + "\n" + text
			} else {
				text = obj.Error
			}
		}
		failed := (obj.Metadata.ExitCode != nil && *obj.Metadata.ExitCode != 0) || obj.Error != "" || codexExplicitError(tool, text)
		return text, failed
	}
	return "", false
}

func codexExplicitError(tool, text string) bool {
	if m := codexExitPattern.FindStringSubmatch(text); len(m) == 2 && m[1] != "0" {
		return true
	}
	head := cutRunes(strings.TrimSpace(text), 400)
	if codexFailLinePattern.MatchString(head) {
		return true
	}
	return !isShellTool(tool) && deniedPattern.MatchString(head)
}

// --- Antigravity sessions ---

var agExitPattern = regexp.MustCompile(`(?m)^Command exited with code ([1-9]\d*)\.?`)

type agConvMeta struct {
	workspace string
	parent    string
	agentName string
	task      string
}

func readAntigravityMeta(dbPath string) agConvMeta {
	var meta agConvMeta
	info, err := os.Stat(dbPath)
	if err != nil || info.Size() == 0 {
		return meta
	}
	db, err := sql.Open("sqlite", sqliteReadOnlyURI(dbPath))
	if err != nil {
		return meta
	}
	defer db.Close()
	var blob []byte
	if db.QueryRow("select data from trajectory_metadata_blob limit 1").Scan(&blob) != nil {
		return meta
	}
	f := protoFields(blob)
	meta.workspace = fileURLPath(f.text(7))
	if meta.workspace == "" {
		meta.workspace = fileURLPath(protoFields(f.bytes(1)).text(1))
	}
	meta.parent = f.text(5)
	sub := protoFields(f.bytes(8))
	meta.agentName, meta.task = sub.text(1), sub.text(2)
	return meta
}

func (r *digestReport) readAntigravityRoots(convDirs []string, root string, since time.Time, member map[string]bool) {
	metaCache := map[string]agConvMeta{}
	getMeta := func(convDir, id string) agConvMeta {
		key := convDir + "\x00" + id
		if m, ok := metaCache[key]; ok {
			return m
		}
		m := readAntigravityMeta(filepath.Join(convDir, id+".db"))
		metaCache[key] = m
		return m
	}

	for _, convDir := range convDirs {
		brainDir := filepath.Join(filepath.Dir(convDir), "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			id := entry.Name()
			logDir := filepath.Join(brainDir, id, ".system_generated", "logs")
			transcriptPath := filepath.Join(logDir, "transcript_full.jsonl")
			info, err := os.Stat(transcriptPath)
			if err != nil {
				transcriptPath = filepath.Join(logDir, "transcript.jsonl")
				info, err = os.Stat(transcriptPath)
				if err != nil {
					continue
				}
			}
			if info.ModTime().Before(since) {
				continue
			}
			meta := getMeta(convDir, id)
			workspace := meta.workspace
			if workspace == "" && meta.parent != "" && meta.parent != id {
				workspace = getMeta(convDir, meta.parent).workspace
			}
			if !inProjectCached(workspace, root, member) {
				continue
			}
			sessionKey := id
			sub := false
			agent := agentMeta{Type: "antigravity"}
			if meta.parent != "" && meta.parent != id {
				sessionKey = meta.parent + "/" + shortID(id)
				sub = true
				agent.Type = meta.agentName
				if agent.Type == "" {
					agent.Type = "antigravity"
				}
				agent.Description = meta.task
			}
			r.readAntigravityTranscript(transcriptPath, id, sessionKey, sub, agent, root, since)
		}
	}
}

type agPendingCall struct {
	name  string
	input string
}

func (r *digestReport) readAntigravityTranscript(path, convID, sessionKey string, sub bool, agent agentMeta, root string, since time.Time) {
	var pending []agPendingCall
	forEachJSONLine(path, func(raw []byte) bool {
		var step struct {
			StepIndex       int             `json:"step_index"`
			Type            string          `json:"type"`
			Status          string          `json:"status"`
			Error           string          `json:"error"`
			CreatedAt       string          `json:"created_at"`
			InputTokens     int64           `json:"input_tokens"`
			CacheReadTokens int64           `json:"cache_read_tokens"`
			Content         json.RawMessage `json:"content"`
			ToolCalls       []struct {
				Name string                     `json:"name"`
				Args map[string]json.RawMessage `json:"args"`
			} `json:"tool_calls"`
		}
		if json.Unmarshal(raw, &step) != nil {
			return true
		}
		when, err := time.Parse(time.RFC3339Nano, step.CreatedAt)
		if err != nil {
			return true
		}

		switch step.Type {
		case "USER_INPUT":
			if when.Before(since) {
				return true
			}
			s := r.ensureSession(sessionKey, sub, agent, when)
			if s.title == "" {
				s.title = agExtractTitle(rawJSONText(step.Content))
			}
		case "PLANNER_RESPONSE":
			pending = pending[:0]
			for _, tc := range step.ToolCalls {
				pending = append(pending, agPendingCall{
					name:  tc.Name,
					input: agToolInput(tc.Args, root),
				})
				if !when.Before(since) && (tc.Name == "read_file" || tc.Name == "view_file") {
					if !agHasAnyArg(tc.Args, "StartLine", "EndLine", "ByteOffset", "offset", "limit") {
						if file := agToolInput(tc.Args, root); file != "" {
							r.reads[sessionKey+"\x00"+strings.ReplaceAll(file, `\`, `/`)]++
						}
					}
				}
			}
			if when.Before(since) {
				return true
			}
			s := r.ensureSession(sessionKey, sub, agent, when)
			s.turns++
			if ctx := step.InputTokens + step.CacheReadTokens; ctx > s.peak {
				s.peak = ctx
			}
			if text := rawJSONText(step.Content); text != "" {
				r.recordHandovers(text, sessionKey)
			}
		case "GENERIC":
			call := agPendingCall{name: "tool"}
			if len(pending) > 0 {
				call = pending[0]
				pending = pending[1:]
			}
			if when.Before(since) {
				return true
			}
			s := r.ensureSession(sessionKey, sub, agent, when)
			seenKey := "ag:" + convID + ":" + strconv.Itoa(step.StepIndex)
			if r.seen[seenKey] {
				return true
			}
			r.seen[seenKey] = true

			content := agStripStepHeader(rawJSONText(step.Content))
			if tokens := int64(len(content) / 4); tokens >= bigResultTokens {
				r.big = append(r.big, digestResult{session: sessionKey, tool: call.name, input: call.input, tokens: tokens})
			}
			nonZero := isShellTool(call.name) && agExitPattern.MatchString(content)
			if !strings.EqualFold(step.Status, "ERROR") && strings.TrimSpace(step.Error) == "" && !nonZero {
				return true
			}
			errText := content
			if step.Error != "" {
				if errText != "" {
					errText = step.Error + "\n" + errText
				} else {
					errText = step.Error
				}
			}
			s.errors++
			r.errors = append(r.errors, digestError{
				session: sessionKey,
				when:    when,
				tool:    call.name,
				input:   call.input,
				text:    problemLine(errText),
				denied:  deniedPattern.MatchString(cutRunes(errText, 400)),
			})
		}
		return true
	})
}

func rawJSONText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func agArgString(args map[string]json.RawMessage, key string) string {
	raw, ok := args[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		trimmed := strings.TrimSpace(s)
		if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
			var inner string
			if json.Unmarshal([]byte(trimmed), &inner) == nil {
				return inner
			}
		}
		return s
	}
	return strings.TrimSpace(string(raw))
}

func agHasAnyArg(args map[string]json.RawMessage, keys ...string) bool {
	for _, key := range keys {
		if raw, ok := args[key]; ok && len(raw) > 0 && string(raw) != "null" {
			return true
		}
	}
	return false
}

func agToolInput(args map[string]json.RawMessage, root string) string {
	for _, key := range []string{"CommandLine", "Path", "AbsolutePath", "TargetFile", "SearchPath", "SearchDirectory", "Query", "Pattern", "Url", "Prompt", "command", "file_path", "path", "pattern"} {
		if v := agArgString(args, key); v != "" {
			return shortenInput(v, root)
		}
	}
	return ""
}

func agStripStepHeader(text string) string {
	lines := strings.Split(text, "\n")
	i := 0
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "Created At:") || strings.HasPrefix(line, "Completed At:") {
			i++
			continue
		}
		break
	}
	return strings.Join(lines[i:], "\n")
}

func agExtractTitle(text string) string {
	if start := strings.Index(text, "<USER_REQUEST>"); start >= 0 {
		rest := text[start+len("<USER_REQUEST>"):]
		if end := strings.Index(rest, "</USER_REQUEST>"); end >= 0 {
			text = rest[:end]
		} else {
			text = rest
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return cutRunes(trimmed, 80)
		}
	}
	return ""
}
