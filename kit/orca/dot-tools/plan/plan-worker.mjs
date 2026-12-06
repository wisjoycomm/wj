#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";

const WORKER = "orca-worker";
const ALIASES = ["haiku", "sonnet", "opus", "fable"];
const MODEL_ID = /^[A-Za-z0-9][A-Za-z0-9._/[\]-]*$/;

const HELP = `Usage: node .tools/plan/plan-worker.mjs [-dry-run] [<model id> ...]

Creates .claude/agents/orca-worker-<slug>.md for each model of another vendor,
so a PLAN.md task with Agent claude:<model id> has a subagent that runs it.
Also allows Agent(<name>) in .claude/settings.json.
With no model id, lists the workers that exist.
Run from the repo root. -dry-run writes nothing.`;

const normalizeEol = (text) => text.replace(/\r\n/g, "\n");

const workerFor = (model) => {
  if (!model || ALIASES.includes(model.toLowerCase())) return WORKER;
  const slug = model.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
  return `${WORKER}-${slug}`;
};

const workerPath = (root, name) => path.join(root, ".claude", "agents", `${name}.md`);

const workerText = (base, name, model) => {
  let text = normalizeEol(base);
  if (!text.startsWith("---\n") || !/^name:.*$/m.test(text)) {
    throw new Error(".claude/agents/orca-worker.md has no frontmatter with a name line");
  }
  text = text.replace(/^model:.*\n/m, "");
  text = text.replace(/^name:.*$/m, () => `name: ${name}\nmodel: ${model}`);
  const line = text.match(/^description:.*$/m)?.[0];
  if (line && !line.includes(model)) {
    text = text.replace(line, () => `${line.trimEnd()} This one runs on the model ${model}.`);
  }
  return text;
};

const list = (root) => {
  const dir = path.join(root, ".claude", "agents");
  let files = [];
  try {
    files = fs.readdirSync(dir).filter((f) => f.startsWith(`${WORKER}-`) && f.endsWith(".md")).sort();
  } catch {}
  if (files.length === 0) {
    console.log("No worker for a model of another vendor yet. Create one: node .tools/plan/plan-worker.mjs <gateway model id>");
    return;
  }
  console.log("Workers for models of another vendor (Agent column value, subagent):");
  for (const file of files) {
    const text = normalizeEol(fs.readFileSync(path.join(dir, file), "utf8"));
    const model = (text.match(/^model:(.*)$/m)?.[1] ?? "").trim();
    console.log(`  claude:${model.padEnd(28)} ${file.slice(0, -3)}`);
  }
};

const main = () => {
  const args = process.argv.slice(2);
  if (args.includes("-h") || args.includes("--help")) {
    console.log(HELP);
    return;
  }
  const dry = args.some((a) => a === "-dry-run" || a === "--dry-run");
  const models = args.filter((a) => !a.startsWith("-"));
  const root = process.cwd();

  if (models.length === 0) {
    list(root);
    return;
  }

  let base;
  try {
    base = fs.readFileSync(workerPath(root, WORKER), "utf8");
  } catch (err) {
    throw new Error(`cannot read .claude/agents/${WORKER}.md: ${err.message}`);
  }

  const settingsPath = path.join(root, ".claude", "settings.json");
  let settings = {};
  if (fs.existsSync(settingsPath)) {
    try {
      settings = JSON.parse(fs.readFileSync(settingsPath, "utf8"));
    } catch {
      throw new Error(`${settingsPath} has a syntax error; this script does not edit it`);
    }
  }

  const allow = [];
  for (const model of models) {
    if (!MODEL_ID.test(model)) {
      throw new Error(`model id "${model}" is not valid (only letters, digits and . _ / - [ ])`);
    }
    const name = workerFor(model);
    if (name === WORKER) {
      console.log(`${model}: no own worker needed, write claude:${model.toLowerCase()} in the Agent column.`);
      continue;
    }
    const text = workerText(base, name, model);
    const file = workerPath(root, name);
    let status = "created";
    if (fs.existsSync(file)) {
      status = normalizeEol(fs.readFileSync(file, "utf8")) === text ? "unchanged" : "updated";
    }
    if (!dry && status !== "unchanged") {
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, text);
    }
    console.log(`  .claude/agents/${name}.md  ${status}   -> Agent column: claude:${model}`);
    allow.push(`Agent(${name})`);
  }
  if (allow.length === 0) return;

  settings.permissions = settings.permissions ?? {};
  const current = Array.isArray(settings.permissions.allow) ? settings.permissions.allow : [];
  const merged = [...current, ...allow.filter((a) => !current.includes(a))];
  if (merged.length !== current.length && !dry) {
    settings.permissions.allow = merged;
    fs.mkdirSync(path.dirname(settingsPath), { recursive: true });
    fs.writeFileSync(settingsPath, `${JSON.stringify(settings, null, 2)}\n`);
  }
  if (dry) {
    console.log("Dry run: no file written.");
    return;
  }
  console.log("\nNext:");
  console.log("  1. The model must work through Claude Code: wj models test (the Claude Code column must be OK).");
  console.log("  2. Put the Agent column value above in .claude/models.md for the kinds of work that model takes.");
  console.log("  3. Commit, then reopen Claude Code: a new subagent loads only when a session opens.");
};

try {
  main();
} catch (err) {
  console.error(err.message);
  process.exit(1);
}
