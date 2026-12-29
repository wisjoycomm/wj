import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const help = `CHẶN LƯỢT ĐỌC TỐN TOKEN (hook PreToolUse của Claude Code, Codex và Antigravity)

  node .tools/guard/guard.mjs    đọc JSON của hook từ stdin, in quyết định ra stdout

Luật trong AGENTS.md chỉ là lời nhắc; lệnh này chặn hẳn và nói cho model cách làm đúng:

  Read    file dài hơn 500 dòng mà không có limit / StartLine-EndLine (hoặc quá 500 dòng)
  Edit    đường dẫn đã có rule deny Edit(...) trong .claude/settings.json (*.unity, *.prefab...);
          với Codex là các file trong apply_patch
  Bash    cat / type / Get-Content in cả một file dài hơn 500 dòng
  Bash    cat, grep, head, tail, sed... vào đường dẫn đã có rule deny Read(...)
          trong .claude/settings.json (node_modules, lockfile, .env, Library...)

Đổi ngưỡng: đặt WJ_GUARD_MAX_LINES trong khối env của settings (0 = bỏ kiểm tra số dòng).
Tắt hẳn cho một project: đặt "WJ_GUARD": "off" trong khối env đó.
Lệnh không bao giờ làm hỏng phiên: gặp gì không hiểu thì cho qua.`;

const defaultMaxLines = 500;
const readCap = 16 << 20;
const inputCap = 4 << 20;
const offKey = "WJ_GUARD";

const readers = new Set(["cat", "bat", "nl", "type", "get-content", "gc", "less", "more", "head", "tail", "grep", "egrep", "fgrep", "rg", "sed", "awk"]);
const dumpers = new Set(["cat", "bat", "nl", "type", "get-content", "gc"]);
const patternFirst = new Set(["grep", "egrep", "fgrep", "rg", "sed", "awk"]);
const notText = new Set([".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".pdf", ".ipynb"]);
const gitBashDrive = /^\/([a-zA-Z])\//;
const partFlags = ["-total", "-tail", "-first", "-head", "-last"];

const isWindows = process.platform === "win32";

export function isOff(value) {
  return ["off", "0", "false", "no"].includes(String(value).trim().toLowerCase());
}

function atoi(text) {
  if (typeof text !== "string" || !/^[+-]?\d+$/.test(text)) return null;
  const n = Number.parseInt(text, 10);
  return Number.isSafeInteger(n) ? n : null;
}

function isObject(value) {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function guardString(m, ...keys) {
  if (!isObject(m)) return "";
  for (const key of keys) {
    if (typeof m[key] === "string" && m[key] !== "") return m[key];
  }
  return "";
}

function guardNumber(value) {
  if (typeof value === "number" && Number.isFinite(value)) return Math.trunc(value);
  if (typeof value === "string") return atoi(value) ?? 0;
  return 0;
}

function guardArgNumber(m, ...keys) {
  if (!isObject(m)) return 0;
  for (const key of keys) {
    const n = guardNumber(m[key]);
    if (n !== 0) return n;
  }
  return 0;
}

export function lineRangeToOffsetLimit(start, end) {
  if (start > 0 && end >= start) return [start, end - start + 1];
  if (start > 0) return [start, 0];
  if (end > 0) return [1, end];
  return [0, 0];
}

function isAbs(p) {
  if (isWindows) return /^[a-zA-Z]:[\\/]/.test(p) || /^[\\/]{2}[^\\/]/.test(p);
  return p.startsWith("/");
}

function clean(p) {
  let out = path.normalize(p);
  const root = path.parse(out).root;
  while (out.length > root.length && (out.endsWith("/") || out.endsWith(path.sep))) out = out.slice(0, -1);
  return out;
}

function rel(base, target) {
  const r = path.relative(base, target);
  if (path.isAbsolute(r)) return null;
  return r === "" ? "." : r;
}

function toSlash(p) {
  return path.sep === "/" ? p : p.split(path.sep).join("/");
}

function ext(p) {
  for (let i = p.length - 1; i >= 0; i--) {
    const c = p[i];
    if (c === "/" || (isWindows && c === "\\")) return "";
    if (c === ".") return p.slice(i);
  }
  return "";
}

export function stripJsonc(text) {
  let out = "";
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (c === '"') {
      let j = i + 1;
      while (j < text.length && text[j] !== '"') j += text[j] === "\\" ? 2 : 1;
      out += text.slice(i, j + 1);
      i = j;
    } else if (c === "/" && text[i + 1] === "/") {
      while (i < text.length && text[i] !== "\n") i++;
      out += "\n";
    } else if (c === "/" && text[i + 1] === "*") {
      const end = text.indexOf("*/", i + 2);
      i = end < 0 ? text.length : end + 1;
      out += " ";
    } else if (c === "," && /^\s*[}\]]/.test(text.slice(i + 1).replace(/^(?:\s|\/\/[^\n]*|\/\*[\s\S]*?\*\/)*/, (m) => m.replace(/\S/g, " ")))) {
      out += " ";
    } else {
      out += c;
    }
  }
  return out;
}

function readConfig(file) {
  let text;
  try {
    text = fs.readFileSync(file, "utf8");
  } catch (err) {
    if (err && err.code === "ENOENT") return {};
    return null;
  }
  try {
    const doc = JSON.parse(stripJsonc(text.replace(/^﻿/, "")));
    return isObject(doc) ? doc : null;
  } catch {
    return null;
  }
}

export function projectRoot(dir) {
  for (let d = dir; ; ) {
    if (fs.existsSync(path.join(d, ".git"))) return d;
    const parent = path.dirname(d);
    if (parent === d) return dir;
    d = parent;
  }
}

function quoteMeta(c) {
  return c.replace(/[\\.+*?()|[\]{}^$]/g, "\\$&");
}

export function parseGuardRule(pattern) {
  if (pattern === "" || pattern.startsWith("//") || pattern === "~") return null;
  const orig = pattern;
  let home = false;
  if (pattern.startsWith("~/") || pattern.startsWith("~\\")) {
    home = true;
    pattern = "/" + pattern.slice(2);
  } else if (pattern.startsWith("~")) {
    return null;
  }
  let expr = "^";
  if (pattern.startsWith("/")) {
    pattern = pattern.slice(1);
  } else {
    if (pattern.startsWith("./")) pattern = pattern.slice(2);
    expr += "(?:.*/)?";
  }
  if (pattern.endsWith("/")) pattern = pattern.slice(0, -1);
  for (let i = 0; i < pattern.length; i++) {
    const c = pattern[i];
    if (pattern.startsWith("**/", i)) {
      expr += "(?:.*/)?";
      i += 2;
    } else if (pattern.startsWith("**", i)) {
      expr += ".*";
      i++;
    } else if (c === "*") {
      expr += "[^/]*";
    } else if (c === "?") {
      expr += "[^/]";
    } else if (c === "[") {
      const end = pattern.indexOf("]", i) - i;
      if (end > 1) {
        expr += pattern.slice(i, i + end + 1);
        i += end;
      } else {
        expr += "\\[";
      }
    } else {
      expr += quoteMeta(c);
    }
  }
  expr += "(?:/.*)?$";
  try {
    return { pattern: orig, match: new RegExp(expr, "i"), home };
  } catch {
    return null;
  }
}

export function textLines(file) {
  let fd;
  try {
    if (!fs.statSync(file).isFile()) return null;
    fd = fs.openSync(file, "r");
  } catch {
    return null;
  }
  try {
    const buf = Buffer.alloc(64 << 10);
    let total = 0;
    let lines = 0;
    let last = 0x0a;
    while (total < readCap) {
      const n = fs.readSync(fd, buf, 0, buf.length, null);
      if (n <= 0) break;
      const chunk = buf.subarray(0, n);
      if (total === 0 && chunk.includes(0)) return null;
      for (const b of chunk) if (b === 0x0a) lines++;
      last = chunk[n - 1];
      total += n;
    }
    if (last !== 0x0a) lines++;
    return lines;
  } catch {
    return null;
  } finally {
    fs.closeSync(fd);
  }
}

export class Guard {
  constructor(cwd, env = process.env) {
    this.cwd = cwd;
    this.root = projectRoot(cwd);
    this.home = (isWindows ? env.USERPROFILE : env.HOME) || "";
    this.rules = [];
    this.editRules = [];
    this.maxLines = defaultMaxLines;
    this.off = false;
    for (const name of ["settings.json", "settings.local.json"]) {
      const doc = readConfig(path.join(this.root, ".claude", name));
      if (doc === null) continue;
      const permissions = isObject(doc.permissions) ? doc.permissions : {};
      const deny = Array.isArray(permissions.deny) ? permissions.deny : [];
      for (const rule of deny) {
        if (typeof rule !== "string") continue;
        for (const [prefix, list] of [["Read(", this.rules], ["Edit(", this.editRules]]) {
          if (rule.startsWith(prefix) && rule.endsWith(")") && rule.length > prefix.length) {
            const parsed = parseGuardRule(rule.slice(prefix.length, -1));
            if (parsed) list.push(parsed);
          }
        }
      }
      const block = isObject(doc.env) ? doc.env : {};
      if (typeof block[offKey] === "string") this.off = isOff(block[offKey]);
      if (typeof block.WJ_GUARD_MAX_LINES === "string") {
        const n = atoi(block.WJ_GUARD_MAX_LINES);
        if (n !== null && n >= 0) this.maxLines = n;
      }
    }
    const n = atoi(env.WJ_GUARD_MAX_LINES);
    if (n !== null && n >= 0) this.maxLines = n;
    if (env[offKey]) this.off = isOff(env[offKey]);
  }

  resolve(p) {
    if (isWindows) p = p.replace(gitBashDrive, "$1:/");
    if ((p.startsWith("~/") || p.startsWith("~\\")) && this.home !== "") p = path.join(this.home, p.slice(2));
    if (!isAbs(p)) p = path.join(this.cwd, p);
    return clean(p);
  }

  blockedFrom(abs, rules) {
    for (const rule of rules) {
      let base = this.root;
      if (rule.home) {
        if (this.home === "") continue;
        base = this.home;
      }
      let r = rel(base, abs);
      if (r === null || r === "." || r.startsWith("..")) continue;
      r = toSlash(r);
      if (rule.match.test(r) || rule.match.test(r + "/")) return rule.pattern;
    }
    return "";
  }

  show(abs) {
    const r = rel(this.root, abs);
    if (r !== null && !r.startsWith("..")) return toSlash(r);
    return toSlash(abs);
  }

  checkEdit(p) {
    if (!p) return "";
    const abs = this.resolve(p);
    const rule = this.blockedFrom(abs, this.editRules);
    if (rule) return `${this.show(abs)} is blocked in this project (deny rule Edit(${rule})).`;
    return "";
  }

  checkRead(p, offset, limit, antigravity) {
    if (!p) return "";
    const abs = this.resolve(p);
    const rule = this.blockedFrom(abs, this.rules);
    if (rule) return `${this.show(abs)} is blocked in this project (deny rule Read(${rule})). Don't read it another way either.`;
    if (this.maxLines === 0 || notText.has(ext(abs).toLowerCase())) return "";
    const lines = textLines(abs);
    if (lines === null) return "";
    let asked = lines;
    if (offset > 1) asked = lines - (offset - 1);
    if (limit > 0 && limit < asked) asked = limit;
    if (asked <= this.maxLines) return "";
    const shown = this.show(abs);
    if (antigravity) {
      return `${shown} has ${lines} lines and this read would load ${asked}; the project allows ${this.maxLines} lines per read. ` +
        `Find the part you need with grep_search, then read only that range with StartLine and EndLine (at most ${this.maxLines} lines).`;
    }
    return `${shown} has ${lines} lines and this Read would load ${asked}; the project allows ${this.maxLines} lines per Read. ` +
      `Find the part you need with Grep (output_mode "content"), then Read it with offset and a limit of at most ${this.maxLines}.`;
  }

  checkPatch(patch) {
    for (const [, p] of patch.matchAll(/^\*\*\* (?:(?:Add|Update|Delete) File|Move to): (.+)$/gm)) {
      const reason = this.checkEdit(p.trim());
      if (reason) return reason;
    }
    return "";
  }

  checkCommand(command) {
    for (const pipeline of shellPipelines(command)) {
      for (let i = 0; i < pipeline.length; i++) {
        const reason = this.checkStage(pipeline[i], i === pipeline.length - 1);
        if (reason) return reason;
      }
    }
    return "";
  }

  checkStage(words, shown) {
    while (words.length > 0 && words[0].includes("=") && !/[/\\]/.test(words[0])) words = words.slice(1);
    if (words.length < 2) return "";
    let name = path.posix.basename(words[0].replaceAll("\\", "/")).toLowerCase() || ".";
    if (name.endsWith(".exe")) name = name.slice(0, -4);
    if (!readers.has(name)) return "";
    let skipFirst = patternFirst.has(name);
    const paths = [];
    for (let i = 1; i < words.length; i++) {
      const word = words[i];
      if (word === ">") {
        shown = false;
        i++;
      } else if (word === "2>") {
        i++;
      } else if (word === "<") {
      } else if (word.startsWith("-")) {
        const lower = word.toLowerCase();
        if (partFlags.some((flag) => lower.startsWith(flag))) shown = false;
        if (skipFirst && (word === "-e" || word === "-f")) {
          skipFirst = false;
          i++;
        }
      } else if (skipFirst) {
        skipFirst = false;
      } else {
        paths.push(word);
      }
    }
    for (const p of paths) {
      const abs = this.resolve(p);
      const rule = this.blockedFrom(abs, this.rules);
      if (rule) return `${this.show(abs)} is blocked in this project (deny rule Read(${rule})). Don't read it through the shell either.`;
      if (!shown || !dumpers.has(name) || this.maxLines === 0) continue;
      const lines = textLines(abs);
      if (lines !== null && lines > this.maxLines) {
        return `\`${name}\` would print all ${lines} lines of ${this.show(abs)}; the project allows ${this.maxLines} lines per read. ` +
          "Search it for the part you need, then read only that range.";
      }
    }
    return "";
  }
}

export function shellPipelines(command) {
  const pipelines = [];
  let pipeline = [];
  let words = [];
  let word = "";
  let inWord = false;
  const endWord = () => {
    if (inWord) {
      words.push(word);
      word = "";
      inWord = false;
    }
  };
  const endStage = () => {
    endWord();
    if (words.length > 0) {
      pipeline.push(words);
      words = [];
    }
  };
  const endPipeline = () => {
    endStage();
    if (pipeline.length > 0) {
      pipelines.push(pipeline);
      pipeline = [];
    }
  };
  const runes = Array.from(command);
  for (let i = 0; i < runes.length; i++) {
    const c = runes[i];
    let next = i + 1 < runes.length ? runes[i + 1] : "";
    if (c === "'" || c === '"') {
      inWord = true;
      for (i++; i < runes.length && runes[i] !== c; i++) {
        if (c === '"' && runes[i] === "\\" && i + 1 < runes.length && "\"\\$`".includes(runes[i + 1])) i++;
        word += runes[i];
      }
    } else if (c === "\\" && next !== "" && " \t'\"|&;<>\\".includes(next)) {
      inWord = true;
      word += next;
      i++;
    } else if (c === " " || c === "\t" || c === "\r") {
      endWord();
    } else if (c === "<" && next === "<") {
      endPipeline();
      return pipelines;
    } else if (c === ">" || c === "<") {
      let token = c;
      if (inWord && word === "2") {
        word = "";
        inWord = false;
        token = "2>";
      }
      endWord();
      if (c === ">" && next === ">") {
        i++;
        next = i + 1 < runes.length ? runes[i + 1] : "";
      }
      if (c === ">" && next === "&") {
        i++;
        token = "2>";
      }
      words.push(token);
    } else if (c === "|" && next !== "|") {
      endStage();
    } else if (c === "|" || c === "&" || c === ";" || c === "\n") {
      endPipeline();
      if ((c === "|" || c === "&") && next === c) i++;
    } else {
      inWord = true;
      word += c;
    }
  }
  endPipeline();
  return pipelines;
}

function claudeDeny(reason) {
  if (!reason) return "";
  return JSON.stringify({
    hookSpecificOutput: { hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: reason },
  }) + "\n";
}

function antigravityDecision(reason) {
  return JSON.stringify(reason ? { decision: "deny", reason } : { decision: "allow" }) + "\n";
}

function validCall(call) {
  if (!isObject(call)) return false;
  for (const key of ["tool_name", "cwd"]) {
    if (call[key] != null && typeof call[key] !== "string") return false;
  }
  if (call.tool_input != null && !isObject(call.tool_input)) return false;
  if (call.workspacePaths != null && !(Array.isArray(call.workspacePaths) && call.workspacePaths.every((p) => typeof p === "string"))) return false;
  if (call.toolCall != null) {
    if (!isObject(call.toolCall)) return false;
    if (call.toolCall.name != null && typeof call.toolCall.name !== "string") return false;
    if (call.toolCall.args != null && !isObject(call.toolCall.args)) return false;
  }
  return true;
}

export function decide(data, env = process.env, fallbackCwd = () => process.cwd()) {
  let call;
  try {
    call = JSON.parse(data);
  } catch {
    return "";
  }
  if (!validCall(call)) return "";
  const antigravity = isObject(call.toolCall) && typeof call.toolCall.name === "string" && call.toolCall.name !== "";
  if (!antigravity && !isObject(call.tool_input)) return "";
  const args = antigravity && isObject(call.toolCall.args) ? call.toolCall.args : {};
  let cwd = call.cwd || "";
  if (antigravity) {
    const argCwd = guardString(args, "Cwd");
    if (argCwd) cwd = argCwd;
    else if (!cwd && Array.isArray(call.workspacePaths) && call.workspacePaths.length > 0) cwd = call.workspacePaths[0];
  }
  if (!cwd) {
    try {
      cwd = fallbackCwd();
    } catch {
      return antigravity ? antigravityDecision("") : "";
    }
  }
  const g = new Guard(cwd, env);
  if (g.off) return antigravity ? antigravityDecision("") : "";
  let reason = "";
  if (antigravity) {
    switch (call.toolCall.name) {
      case "read_file":
      case "view_file": {
        const p = guardString(args, "Path", "AbsolutePath", "file_path");
        const [offset, limit] = lineRangeToOffsetLimit(guardArgNumber(args, "StartLine"), guardArgNumber(args, "EndLine"));
        reason = g.checkRead(p, offset, limit, true);
        break;
      }
      case "edit_file":
      case "write_file":
      case "write_to_file":
      case "replace_file_content":
      case "multi_replace_file_content":
        reason = g.checkEdit(guardString(args, "Path", "TargetFile", "file_path"));
        break;
      case "run_command":
        reason = g.checkCommand(guardString(args, "CommandLine", "command"));
        break;
    }
    return antigravityDecision(reason);
  }
  const input = call.tool_input;
  switch (call.tool_name) {
    case "Read":
      reason = g.checkRead(typeof input.file_path === "string" ? input.file_path : "", guardNumber(input.offset), guardNumber(input.limit), false);
      break;
    case "Bash":
    case "PowerShell":
      reason = g.checkCommand(typeof input.command === "string" ? input.command : "");
      break;
    case "apply_patch":
      reason = g.checkPatch(typeof input.command === "string" ? input.command : "");
      break;
  }
  return claudeDeny(reason);
}

async function readStdin() {
  const chunks = [];
  let size = 0;
  for await (const chunk of process.stdin) {
    chunks.push(chunk);
    size += chunk.length;
    if (size >= inputCap) break;
  }
  return Buffer.concat(chunks).subarray(0, inputCap).toString("utf8");
}

async function main() {
  if (process.argv.length > 2) {
    process.stdout.write(help + "\n");
    return;
  }
  try {
    const out = decide(await readStdin());
    if (out) process.stdout.write(out);
  } catch {
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main().finally(() => {
    process.exitCode = 0;
  });
}
