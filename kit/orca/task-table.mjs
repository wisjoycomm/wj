import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { parseArgs } from "node:util";

const HELP = `Keeps the task table in PLAN.md, so nobody edits it by hand.

  node .tools/task-table/task-table.mjs <command>

  list                          the rows, and how many are doing, half-done and to do
  check                         wrong rows, broken limits, half-done tasks without a task file (exit 1)
  add "<task>" --sp 1|2|3|5     a new TODO row; prints its ID
      --pri P1  --agent claude:sonnet  --depends SON-01  --scope "\`src/a.ts\`"  --verify "\`npm test\`"  --notes ""
  set <ID> [--status DOING] [--session <dispatch id of its worker>] [the options of add]
  done <ID> --checked "<what was run or tried, and seen>"
                                moves the row to PLAN-ARCHIVE.md and deletes .docs/tasks/<ID>.md
      --commit <hash>           only when its work was committed before
  drop <ID> --notes "<why>"     the same for a task that will not be done
  save "<ID>: <what changed>" <file>...
                                one commit with these files of the task and the changes in PLAN.md,
                                PLAN-ARCHIVE.md and .docs/tasks, nothing else
  save "<message>" --plan-only  the plan without a task, only for changing computers

Status: TODO, DOING, PARTIAL, BLOCKED. A finished task has no row here.
Limits: 20 rows; 3 half-done (PARTIAL or BLOCKED), then no TODO task may start.
IDs start with this computer's letters: git config wj.planPrefix ABC`;

const COLUMNS = ["ID", "Task", "Pri", "SP", "Status", "Agent", "Depends", "Scope", "Verify", "Notes", "Session"];
const ARCHIVE_COLUMNS = [...COLUMNS, "Commit", "Archived"];
const OPTIONS = ["task", "pri", "sp", "status", "agent", "depends", "scope", "verify", "notes", "session", "commit", "checked"];
const PLAN = "PLAN.md";
const ARCHIVE = "PLAN-ARCHIVE.md";
const TASKS = ".docs/tasks";
const OLD_PLAN = ".docs/later/old-plan.md";
const ALLOWED = {
  Pri: ["P0", "P1", "P2"],
  SP: ["1", "2", "3", "5"],
  Status: ["TODO", "DOING", "PARTIAL", "BLOCKED"],
};
const LONGEST = { Task: 120, Notes: 100 };
const MAX_ROWS = 20;
const MAX_HALF_DONE = 3;
const ROW_ID = /^[A-Z]+-\d+$/;
const CELL_EDGE = /(?<!\\)\|/;

const fail = (message) => {
  throw new Error(message);
};
const git = (root, ...args) => execFileSync("git", ["-C", root, ...args], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
const isHalfDone = (row) => row.Status === "PARTIAL" || row.Status === "BLOCKED";
const taskFile = (id) => `${TASKS}/${id}.md`;
const hasTaskFile = (root, id) => fs.existsSync(path.join(root, taskFile(id)));
const cell = (text) => String(text ?? "").replace(/\s+/g, " ").trim().replace(/(?<!\\)\|/g, "\\|") || "-";
const line = (cells) => `| ${cells.join(" | ")} |\n`;
const header = (columns) => `${line(columns)}|${"---|".repeat(columns.length)}\n`;

function read(root, file) {
  try {
    return fs.readFileSync(path.join(root, file), "utf8");
  } catch (error) {
    if (error.code === "ENOENT") return "";
    throw error;
  }
}

function parseTable(text) {
  const rows = [];
  const problems = [];
  text.split(/\r?\n/).forEach((raw, index) => {
    const trimmed = raw.trim();
    if (!trimmed || /^\|[\s|:-]+\|$/.test(trimmed)) return;
    const cells = trimmed.split(CELL_EDGE).map((c) => c.trim());
    if (cells[1] === "ID") return;
    if (cells.length !== COLUMNS.length + 2 || cells[0] || cells.at(-1) || !ROW_ID.test(cells[1])) {
      problems.push(`${PLAN}:${index + 1}: not a row of ${COLUMNS.length} cells with an ID`);
      return;
    }
    rows.push(Object.fromEntries(COLUMNS.map((name, i) => [name, cells[i + 1]])));
  });
  return { rows, problems };
}

function rowProblems(row) {
  const wrong = Object.entries(ALLOWED)
    .filter(([name, values]) => !values.includes(row[name]))
    .map(([name, values]) => `${row.ID}: ${name} is "${row[name]}", use ${values.join(", ")}`);
  const long = Object.entries(LONGEST)
    .filter(([name, most]) => row[name].length > most)
    .map(([name, most]) => `${row.ID}: ${name} is over ${most} characters, put the rest in ${taskFile(row.ID)}`);
  return [...wrong, ...long];
}

function rowsToChange(root) {
  const { rows, problems } = parseTable(read(root, PLAN));
  if (problems.length) fail(`Fix these lines first, nothing was changed:\n${problems.join("\n")}`);
  return rows;
}

function savePlan(root, rows) {
  const eol = read(root, PLAN).includes("\r\n") ? "\r\n" : "\n";
  const text = header(COLUMNS) + rows.map((row) => line(COLUMNS.map((name) => row[name]))).join("");
  fs.writeFileSync(path.join(root, PLAN), text.replaceAll("\n", eol));
}

function find(rows, id) {
  return rows.find((row) => row.ID === id) ?? fail(`${id ?? "(no ID)"} is not in ${PLAN}`);
}

function usedIds(root) {
  return [...[PLAN, ARCHIVE, OLD_PLAN].map((file) => read(root, file)).join("\n").matchAll(/^\|\s*([A-Z]+)-(\d+)\s*\|/gm)];
}

function nextId(root) {
  const used = usedIds(root);
  let prefix = "";
  try {
    prefix = git(root, "config", "--get", "wj.planPrefix").trim();
  } catch {}
  if (!/^[A-Z]+$/.test(prefix)) {
    const taken = [...new Set(used.map((id) => id[1]))].join(", ") || "none";
    fail(`This computer has no letters for its task IDs. Ask the user for 2-4 capitals (taken: ${taken}), then: git config wj.planPrefix ABC`);
  }
  const highest = Math.max(0, ...used.filter((id) => id[1] === prefix).map((id) => Number(id[2])));
  return `${prefix}-${String(highest + 1).padStart(2, "0")}`;
}

function withOptions(row, options) {
  const changed = { ...row };
  for (const name of COLUMNS) {
    const value = options[name.toLowerCase()];
    if (value !== undefined) changed[name] = cell(value);
  }
  const problems = rowProblems(changed);
  if (problems.length) fail(problems.join("\n"));
  return changed;
}

function refuseStart(rows, row) {
  const halfDone = rows.filter(isHalfDone);
  if (row.Status === "TODO" && halfDone.length >= MAX_HALF_DONE) {
    fail(`${halfDone.length} tasks are half-done (${halfDone.map((r) => r.ID).join(", ")}). Finish or drop one before starting ${row.ID}`);
  }
  const waiting = rows.filter((other) => row.Depends.split(/[\s,]+/).includes(other.ID));
  if (waiting.length) fail(`${row.ID} waits for ${waiting.map((r) => r.ID).join(", ")}`);
}

function add(root, task, options) {
  const rows = rowsToChange(root);
  if (!task || !options.sp) fail('add needs "<task>" and --sp');
  if (rows.length >= MAX_ROWS) fail(`${PLAN} already has ${rows.length} rows, the most is ${MAX_ROWS}. Ask the user which one to drop`);
  const empty = Object.fromEntries(COLUMNS.map((name) => [name, "-"]));
  const row = withOptions({ ...empty, ID: nextId(root), Pri: "P1" }, { ...options, task, status: "TODO" });
  savePlan(root, [...rows, row]);
  return line(Object.values(row)).trim();
}

function set(root, id, options) {
  const rows = rowsToChange(root);
  const row = find(rows, id);
  const changed = withOptions(row, options);
  if (changed.Status === "DOING" && row.Status !== "DOING") refuseStart(rows, { ...changed, Status: row.Status });
  if (isHalfDone(changed) && !hasTaskFile(root, id)) {
    fail(`Write ${taskFile(id)} first: what is done, where it stopped, what comes next. Another computer has only that file`);
  }
  savePlan(root, rows.map((other) => (other === row ? changed : other)));
  return line(Object.values(changed)).trim();
}

function archive(root, id, status, notes, commit) {
  const rows = rowsToChange(root);
  const row = find(rows, id);
  const now = new Date();
  const today = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, "0")).join("-");
  const cells = Object.values({ ...row, Status: status, Notes: cell(notes) });
  const before = read(root, ARCHIVE);
  const gap = before && !before.endsWith("\n") ? "\n" : "";
  fs.appendFileSync(path.join(root, ARCHIVE), (before ? gap : header(ARCHIVE_COLUMNS)) + line([...cells, cell(commit), today]));
  savePlan(root, rows.filter((other) => other !== row));
  fs.rmSync(path.join(root, taskFile(id)), { force: true });
  return `${id} ${status}, moved to ${ARCHIVE}`;
}

function done(root, id, options) {
  if (!options.checked?.trim()) {
    fail('done needs --checked "<what was run or tried, and seen>". Not checked means PARTIAL, not done');
  }
  if (options.commit === undefined) return archive(root, id, "DONE", options.checked, "-");
  let commit;
  try {
    commit = git(root, "rev-parse", "--short", "--verify", "--end-of-options", `${options.commit}^{commit}`);
  } catch {
    fail(`${options.commit} is not a commit here`);
  }
  return archive(root, id, "DONE", options.checked, commit);
}

function drop(root, id, options) {
  if (!options.notes?.trim()) fail('drop needs --notes "<why>"');
  return archive(root, id, "DROPPED", options.notes, "-");
}

function changedFiles(root, paths) {
  const status = git(root, "--literal-pathspecs", "status", "--porcelain", "-z", "-uall", "--no-renames", "--", ...paths);
  return status.split("\0").filter(Boolean).map((entry) => entry.slice(3));
}

function save(root, message, options, named) {
  if (!message) fail('save needs "<message>"');
  const planFiles = changedFiles(root, [PLAN, ARCHIVE, OLD_PLAN, TASKS]);
  const taskFiles = named.map((file) => path.posix.normalize(file.replaceAll("\\", "/"))).filter((file) => !planFiles.includes(file));
  if (!taskFiles.length && !options["plan-only"]) {
    fail("Nothing was committed: a plan change goes in the commit of a task, so name the files that task changed. No files: leave it for the next task's commit");
  }
  const changed = taskFiles.length ? changedFiles(root, taskFiles) : [];
  const wrong = taskFiles.filter((file) => !changed.includes(file));
  if (wrong.length) fail(`Nothing was committed: not a changed file: ${wrong.join(", ")}. Name each file by its path from the project root, no folders`);
  const files = [...new Set([...taskFiles, ...planFiles])];
  if (!files.length) return "Nothing to commit";
  const present = files.filter((file) => fs.existsSync(path.join(root, file)));
  if (present.length) git(root, "--literal-pathspecs", "add", "--", ...present);
  git(root, "--literal-pathspecs", "commit", "-q", "-m", message, "--", ...files);
  return `Committed ${files.join(", ")}`;
}

function counts(rows) {
  const count = (status) => rows.filter((row) => row.Status === status).length;
  return `${count("DOING")} doing, ${rows.filter(isHalfDone).length} half-done, ${count("TODO")} to do (${rows.length}/${MAX_ROWS} rows)`;
}

function list(root) {
  const { rows, problems } = parseTable(read(root, PLAN));
  const lines = rows.map((row) => `${row.ID}  ${row.Status}  SP ${row.SP}  ${row.Agent}  ${row.Task}${row.Notes === "-" ? "" : `  (${row.Notes})`}`);
  return [...lines, counts(rows), ...problems].join("\n");
}

function check(root) {
  const { rows, problems } = parseTable(read(root, PLAN));
  const ids = usedIds(root).map((id) => `${id[1]}-${id[2]}`);
  const all = [
    ...problems,
    ...rows.flatMap(rowProblems),
    ...rows.filter((row) => ids.filter((id) => id === row.ID).length > 1).map((row) => `${row.ID}: used more than once in ${PLAN} and ${ARCHIVE}`),
    ...rows.filter((row) => isHalfDone(row) && !hasTaskFile(root, row.ID)).map((row) => `${row.ID}: ${row.Status} without ${taskFile(row.ID)}`),
  ];
  if (rows.length > MAX_ROWS) all.push(`${rows.length} rows, the most is ${MAX_ROWS}`);
  const halfDone = rows.filter(isHalfDone).length;
  if (halfDone > MAX_HALF_DONE) all.push(`${halfDone} half-done tasks, the most is ${MAX_HALF_DONE}`);
  if (all.length) fail(all.join("\n"));
  return `OK: ${counts(rows)}`;
}

export function run(root, argv) {
  const options = Object.fromEntries(OPTIONS.map((name) => [name, { type: "string" }]));
  const { values, positionals } = parseArgs({ args: argv, allowPositionals: true, options: { ...options, "plan-only": { type: "boolean" }, help: { type: "boolean", short: "h" } } });
  const [command, subject, ...files] = positionals;
  if (values.help || !command) return HELP;
  const commands = { list, check, add, set, done, drop, save };
  if (!Object.hasOwn(commands, command)) fail(`Unknown command ${command}. See -h`);
  return commands[command](root, subject, values, files);
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    console.log(run(fileURLToPath(new URL("../..", import.meta.url)), process.argv.slice(2)));
  } catch (error) {
    console.error(error.stderr?.trim() || error.message);
    process.exitCode = 1;
  }
}
