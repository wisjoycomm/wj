import { test } from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { decide, shellPipelines, stripJsonc } from "./guard.mjs";

const script = fileURLToPath(new URL("./guard.mjs", import.meta.url));

function write(file, text) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, text);
}

function project(t, deny = ["Read(**/node_modules/**)", "Read(/Library/**)", "Read(**/.env)", "Read(**/package-lock.json)", "Bash(git clean *)"]) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "guard-"));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  write(path.join(root, ".git", "HEAD"), "ref: refs/heads/main\n");
  write(path.join(root, ".claude", "settings.json"), JSON.stringify({ permissions: { deny } }));
  write(path.join(root, "small.go"), "line\n".repeat(40));
  write(path.join(root, "big.go"), "line\n".repeat(900));
  write(path.join(root, "apps", "web", "node_modules", "x", "index.js"), "x\n");
  write(path.join(root, "apps", "web", ".env"), "KEY=1\n");
  write(path.join(root, "apps", "web", ".env.example"), "KEY=\n");
  write(path.join(root, "Library", "cache.txt"), "x\n");
  write(path.join(root, "src", "Library", "ok.txt"), "x\n");
  write(path.join(root, "logo.png"), "\x89PNG\x00" + "\n".repeat(900));
  return root;
}

function envFor(root, extra = {}) {
  return { HOME: path.join(root, "home"), USERPROFILE: path.join(root, "home"), ...extra };
}

function claudeReply(root, tool, input, env = envFor(root)) {
  const out = decide(JSON.stringify({ tool_name: tool, cwd: root, tool_input: input }), env);
  if (out === "") return "";
  assert.ok(out.endsWith("\n"));
  const reply = JSON.parse(out).hookSpecificOutput;
  assert.equal(reply.hookEventName, "PreToolUse");
  assert.equal(reply.permissionDecision, "deny");
  assert.ok(reply.permissionDecisionReason);
  return reply.permissionDecisionReason;
}

function agyReply(root, cwd, tool, args, env = envFor(root)) {
  const payload = { toolCall: { name: tool, args } };
  if (cwd) payload.cwd = cwd;
  if (root) payload.workspacePaths = [root];
  const out = decide(JSON.stringify(payload), env);
  assert.notEqual(out, "", `Antigravity hook must never return empty stdout for ${tool}`);
  const reply = JSON.parse(out);
  assert.ok(reply.decision === "allow" || reply.decision === "deny", out);
  return [reply.decision, reply.reason || ""];
}

function expect(reason, deny, label) {
  assert.equal(reason === "", deny === "", `${label}: reason = ${JSON.stringify(reason)}, want ${JSON.stringify(deny)}`);
  assert.ok(reason.includes(deny), `${label}: reason = ${JSON.stringify(reason)}, want ${JSON.stringify(deny)}`);
}

test("Read", (t) => {
  const root = project(t);
  const cases = [
    ["small file", { file_path: path.join(root, "small.go") }, ""],
    ["big file, whole", { file_path: path.join(root, "big.go") }, "900 lines"],
    ["big file, a range", { file_path: path.join(root, "big.go"), offset: 300, limit: 200 }, ""],
    ["big file, limit too large", { file_path: path.join(root, "big.go"), limit: 800 }, "would load 800"],
    ["big file, the short end", { file_path: path.join(root, "big.go"), offset: 700 }, ""],
    ["numbers as strings", { file_path: path.join(root, "big.go"), offset: "300", limit: "200" }, ""],
    ["relative path", { file_path: "big.go" }, "big.go has 900 lines"],
    ["image", { file_path: path.join(root, "logo.png") }, ""],
    ["missing file", { file_path: path.join(root, "nope.go") }, ""],
    ["folder", { file_path: path.join(root, "apps") }, ""],
    ["denied folder at depth", { file_path: path.join(root, "apps", "web", "node_modules", "x", "index.js") }, "Read(**/node_modules/**)"],
    ["denied at root only", { file_path: path.join(root, "Library", "cache.txt") }, "Read(/Library/**)"],
    ["same name deeper is fine", { file_path: path.join(root, "src", "Library", "ok.txt") }, ""],
    ["env file", { file_path: path.join(root, "apps", "web", ".env") }, "Read(**/.env)"],
    ["env example", { file_path: path.join(root, "apps", "web", ".env.example") }, ""],
  ];
  for (const [name, input, deny] of cases) expect(claudeReply(root, "Read", input), deny, name);
});

test("Edit and Write are not checked for Claude Code", (t) => {
  const root = project(t, ["Edit(**/*.unity)"]);
  expect(claudeReply(root, "Edit", { file_path: path.join(root, "Main.unity") }), "", "Edit");
});

test("shell commands", (t) => {
  const root = project(t);
  const cases = [
    ["go test ./...", ""],
    ["cat small.go", ""],
    ["cat big.go", "all 900 lines"],
    ["cat big.go 2>&1", "all 900 lines"],
    ["cat big.go 2>/dev/null", "all 900 lines"],
    ["cd src && cat ../big.go", ""],
    ["git status && cat big.go", "all 900 lines"],
    ["cat big.go | grep -n func", ""],
    ["cat big.go > .tmp/copy.go", ""],
    ["cat big.go | head -n 20", ""],
    ["head -n 20 big.go", ""],
    ["Get-Content big.go", "all 900 lines"],
    ["Get-Content big.go -TotalCount 40", ""],
    ["Get-Content big.go | Select-Object -First 40", ""],
    ["/usr/bin/cat.exe big.go", "all 900 lines"],
    ["LC_ALL=C cat big.go", "all 900 lines"],
    ["cat apps/web/.env", "Read(**/.env)"],
    ["cat 'apps/web/.env'", "Read(**/.env)"],
    ["cat \"apps/web/.env\"", "Read(**/.env)"],
    ["grep -rn TODO apps/web/node_modules", "Read(**/node_modules/**)"],
    ["rg -l foo apps/web/node_modules/x", "Read(**/node_modules/**)"],
    ["grep node_modules small.go", ""],
    ["grep -e node_modules small.go", ""],
    ["head -n 5 Library/cache.txt", "Read(/Library/**)"],
    ["echo cat big.go", ""],
    ["git grep -n foo -- big.go", ""],
    ["python - <<'EOF'\ncat big.go\nEOF", ""],
    ["ls apps/web/node_modules", ""],
    ["true; cat big.go", "all 900 lines"],
    ["false || cat apps/web/.env", "Read(**/.env)"],
  ];
  for (const tool of ["Bash", "PowerShell"]) {
    for (const [command, deny] of cases) expect(claudeReply(root, tool, { command }), deny, `${tool} ${JSON.stringify(command)}`);
  }
});

test("Codex apply_patch", (t) => {
  const root = project(t, ["Edit(**/*.unity)"]);
  const patch = (...lines) => ({ command: ["*** Begin Patch", ...lines, "*** End Patch"].join("\n") });
  const cases = [
    ["allowed file", patch("*** Update File: src/a.cs", "@@", "-a", "+*** Update File: Main.unity"), ""],
    ["blocked second file", patch("*** Update File: src/a.cs", "*** Update File: Assets/Main.unity"), "Edit(**/*.unity)"],
    ["CRLF", patch("*** Delete File: Assets/Main.unity\r"), "Edit(**/*.unity)"],
    ["move target", patch("*** Update File: a.txt", "*** Move to: Main.unity"), "Edit(**/*.unity)"],
  ];
  for (const [name, input, deny] of cases) expect(claudeReply(root, "apply_patch", input), deny, name);
});

test("max lines setting", (t) => {
  const root = project(t);
  const big = { file_path: path.join(root, "big.go") };
  expect(claudeReply(root, "Read", big, envFor(root, { WJ_GUARD_MAX_LINES: "1000" })), "", "limit 1000");
  expect(claudeReply(root, "Read", big, envFor(root, { WJ_GUARD_MAX_LINES: "0" })), "", "limit 0");
  expect(claudeReply(root, "Bash", { command: "cat apps/web/.env" }, envFor(root, { WJ_GUARD_MAX_LINES: "0" })), "Read(**/.env)", "deny rules with size check off");
  expect(claudeReply(root, "Read", big, envFor(root, { WJ_GUARD_MAX_LINES: "nope" })), "900 lines", "bad value ignored");
  write(path.join(root, ".claude", "settings.local.json"), '{"env":{"WJ_GUARD_MAX_LINES":"2000"}}');
  expect(claudeReply(root, "Read", big), "", "settings env");
  expect(claudeReply(root, "Read", big, envFor(root, { WJ_GUARD_MAX_LINES: "100" })), "900 lines", "process env wins");
});

test("can be turned off for a project", (t) => {
  const root = project(t);
  expect(claudeReply(root, "Bash", { command: "cat apps/web/.env" }, envFor(root, { WJ_GUARD: "off" })), "", "process env off");
  write(path.join(root, ".claude", "settings.local.json"), '{"env":{"WJ_GUARD":"off"}}');
  expect(claudeReply(root, "Bash", { command: "cat apps/web/.env" }), "", "settings off");
  assert.deepEqual(agyReply(root, root, "view_file", { Path: path.join(root, "apps", "web", ".env") }), ["allow", ""]);
  expect(claudeReply(root, "Bash", { command: "cat apps/web/.env" }, envFor(root, { WJ_GUARD: "on" })), "Read(**/.env)", "process env on");
});

test("settings with comments and trailing commas", (t) => {
  const root = project(t);
  write(path.join(root, ".claude", "settings.json"), '{\n  // rules\n  "permissions": {"deny": ["Read(**/.env)", /* x */ "Read(a,]b)",],},\n}\n');
  expect(claudeReply(root, "Read", { file_path: path.join(root, "apps", "web", ".env") }), "Read(**/.env)", "jsonc");
  assert.equal(JSON.parse(stripJsonc('{"a":"x,}", "b":"// no",}')).a, "x,}");
  write(path.join(root, ".claude", "settings.json"), "{broken");
  expect(claudeReply(root, "Read", { file_path: path.join(root, "apps", "web", ".env") }), "", "broken settings");
});

test("allows what it cannot read", () => {
  for (const input of ["", "not json", "[]", '{"tool_name":"Read"}', '{"tool_name":"Edit","tool_input":{"file_path":"x"}}',
    '{"tool_name":"Bash","tool_input":{"command":"cat \'unclosed"}}', '{"tool_name":5,"tool_input":{}}']) {
    assert.equal(decide(input, {}), "", input);
  }
});

test("shell pipelines", () => {
  assert.deepEqual(shellPipelines('A=1 cat "my file.txt" 2>&1 | grep -n \'a b\' >> out.txt && ls C:\\dir; echo done'), [
    [["A=1", "cat", "my file.txt", "2>", "1"], ["grep", "-n", "a b", ">", "out.txt"]],
    [["ls", "C:\\dir"]],
    [["echo", "done"]],
  ]);
  assert.deepEqual(shellPipelines("cat a\\ b \"x\\\"y\""), [[["cat", "a b", 'x"y']]]);
});

test("Antigravity PreToolUse", (t) => {
  const root = project(t, ["Read(**/node_modules/**)", "Read(/Library/**)", "Read(**/.env)", "Read(~/.ssh/**)", "Edit(**/*.unity)"]);
  const sshKey = path.join(root, "home", ".ssh", "id_rsa");
  write(sshKey, "secret\n");
  for (const tool of ["read_file", "view_file"]) {
    assert.deepEqual(agyReply(root, root, tool, { Path: path.join(root, "small.go") }), ["allow", ""]);
    let [d, r] = agyReply(root, root, tool, { Path: path.join(root, "big.go") });
    assert.equal(d, "deny");
    assert.ok(r.includes("StartLine and EndLine"), r);
    assert.deepEqual(agyReply(root, root, tool, { AbsolutePath: path.join(root, "big.go"), StartLine: 100, EndLine: 300 }), ["allow", ""]);
    assert.deepEqual(agyReply(root, root, tool, { Path: path.join(root, "big.go"), StartLine: 700 }), ["allow", ""]);
    [d, r] = agyReply(root, root, tool, { Path: path.join(root, "big.go"), EndLine: 600 });
    assert.ok(d === "deny" && r.includes("would load 600"), r);
    [d, r] = agyReply(root, root, tool, { Path: path.join(root, "apps", "web", ".env") });
    assert.ok(d === "deny" && r.includes("Read(**/.env)"), r);
    [d, r] = agyReply(root, root, tool, { Path: sshKey });
    assert.ok(d === "deny" && r.includes("Read(~/.ssh/**)"), r);
  }
  for (const tool of ["edit_file", "write_file", "write_to_file", "replace_file_content", "multi_replace_file_content"]) {
    const [d, r] = agyReply(root, root, tool, { TargetFile: path.join(root, "Assets", "Main.unity") });
    assert.ok(d === "deny" && r.includes("Edit(**/*.unity)"), `${tool}: ${r}`);
    assert.deepEqual(agyReply(root, root, tool, { Path: path.join(root, "Assets", "Main.cs") }), ["allow", ""]);
  }
  let [d, r] = agyReply(root, "", "run_command", { CommandLine: "cat big.go", Cwd: root });
  assert.ok(d === "deny" && r.includes("all 900 lines"), r);
  [d, r] = agyReply(root, root, "run_command", { CommandLine: "cat ~/.ssh/id_rsa" });
  assert.ok(d === "deny" && r.includes("Read(~/.ssh/**)"), r);
  [d] = agyReply(root, "", "run_command", { CommandLine: "cat big.go" });
  assert.equal(d, "deny");
  assert.deepEqual(agyReply(root, root, "run_command", { CommandLine: "go test ./..." }), ["allow", ""]);
  assert.deepEqual(agyReply(root, root, "list_dir", { Path: root }), ["allow", ""]);
});

test("runs as a hook over stdin", (t) => {
  const root = project(t);
  const env = { ...process.env, ...envFor(root), WJ_GUARD: "", WJ_GUARD_MAX_LINES: "" };
  const run = (input, args = []) => spawnSync(process.execPath, [script, ...args], { input, env, encoding: "utf8" });
  let result = run(JSON.stringify({ tool_name: "Bash", cwd: root, tool_input: { command: "cat big.go" } }));
  assert.equal(result.status, 0);
  assert.ok(JSON.parse(result.stdout).hookSpecificOutput.permissionDecisionReason.includes("all 900 lines"));
  result = run(JSON.stringify({ tool_name: "Bash", cwd: root, tool_input: { command: "cat small.go" } }));
  assert.equal(result.status, 0);
  assert.equal(result.stdout, "");
  result = run("not json");
  assert.equal(result.status, 0);
  assert.equal(result.stdout, "");
  result = run("", ["-h"]);
  assert.equal(result.status, 0);
  assert.ok(result.stdout.includes("WJ_GUARD_MAX_LINES"));
});
