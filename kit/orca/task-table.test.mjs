import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { run } from "./task-table.mjs";

function project(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "task-table-"));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const git = (...args) => execFileSync("git", ["-C", root, ...args], { encoding: "utf8" }).trim();
  git("init", "-q");
  git("config", "user.name", "test");
  git("config", "user.email", "test@example.com");
  git("config", "wj.planPrefix", "SON");
  fs.writeFileSync(path.join(root, "game.txt"), "1\n");
  git("add", "game.txt");
  git("commit", "-q", "-m", "first");
  const file = (name) => path.join(root, name);
  return {
    git,
    go: (...args) => run(root, args),
    read: (name) => fs.readFileSync(file(name), "utf8"),
    exists: (name) => fs.existsSync(file(name)),
    remove: (name) => fs.rmSync(file(name)),
    write: (name, text) => {
      fs.mkdirSync(path.dirname(file(name)), { recursive: true });
      fs.writeFileSync(file(name), text);
    },
  };
}

function halfDone(p, id) {
  p.write(`.docs/tasks/${id}.md`, "stopped here\n");
  p.go("set", id, "--status", "PARTIAL");
}

test("a finished task moves to the archive and its ID is never used again", (t) => {
  const p = project(t);
  p.go("add", "Sell a locked item", "--sp", "3");
  p.go("set", "SON-01", "--status", "DOING");
  halfDone(p, "SON-01");
  p.go("done", "SON-01", "--commit", "HEAD", "--checked", "played the shop");
  assert.ok(!p.read("PLAN.md").includes("SON-01"));
  assert.match(p.read("PLAN-ARCHIVE.md"), /SON-01 .* DONE .* played the shop /);
  assert.ok(p.read("PLAN-ARCHIVE.md").includes(`| ${p.git("rev-parse", "--short", "HEAD")} |`));
  assert.ok(!p.exists(".docs/tasks/SON-01.md"));
  assert.match(p.go("add", "Next", "--sp", "1"), /^\| SON-02 /);
});

test("IDs of an older table that was put aside are not used again", (t) => {
  const p = project(t);
  p.write(".docs/later/old-plan.md", "| SON-41 | old |\n");
  assert.match(p.go("add", "Next", "--sp", "1"), /^\| SON-42 /);
});

test("done is refused without a check or with a commit that does not exist", (t) => {
  const p = project(t);
  p.go("add", "Fix", "--sp", "1");
  assert.throws(() => p.go("done", "SON-01", "--commit", "HEAD"), /PARTIAL/);
  assert.throws(() => p.go("done", "SON-01", "--commit", "deadbeef", "--checked", "ran it"), /not a commit/);
  assert.match(p.read("PLAN.md"), /SON-01/);
});

test("no new task starts while three are half-done, but a half-done one may go on", (t) => {
  const p = project(t);
  for (const id of ["SON-01", "SON-02", "SON-03"]) {
    p.go("add", id, "--sp", "1");
    halfDone(p, id);
  }
  p.go("add", "One more", "--sp", "1");
  assert.throws(() => p.go("set", "SON-04", "--status", "DOING"), /half-done/);
  p.go("set", "SON-01", "--status", "DOING");
  p.go("set", "SON-04", "--status", "DOING");
});

test("a half-done task needs its task file", (t) => {
  const p = project(t);
  p.go("add", "Fix", "--sp", "1");
  assert.throws(() => p.go("set", "SON-01", "--status", "BLOCKED"), /docs\/tasks\/SON-01\.md/);
});

test("a task waits for the ones it depends on", (t) => {
  const p = project(t);
  p.go("add", "Server", "--sp", "2");
  p.go("add", "Client", "--sp", "2", "--depends", "SON-01");
  assert.throws(() => p.go("set", "SON-02", "--status", "DOING"), /waits for SON-01/);
  p.go("drop", "SON-01", "--notes", "not needed");
  p.go("set", "SON-02", "--status", "DOING");
});

test("a pipe or a line break in a cell does not break the table", (t) => {
  const p = project(t);
  p.go("add", "Two\nlines", "--sp", "1", "--verify", "`npm test | tail`");
  p.go("set", "SON-01", "--notes", "a|b");
  p.go("set", "SON-01", "--pri", "P0");
  assert.match(p.go("check"), /^OK/);
  assert.match(p.read("PLAN.md"), /Two lines .*npm test \\\| tail.*a\\\|b/);
});

test("a table with a line that is not a row is reported and never rewritten", (t) => {
  const p = project(t);
  p.go("add", "Fix", "--sp", "1");
  const broken = `${p.read("PLAN.md")}<<<<<<< HEAD\n| T-9 | short |\n`;
  p.write("PLAN.md", broken);
  assert.throws(() => p.go("check"), /PLAN\.md:4[^]*PLAN\.md:5/);
  assert.throws(() => p.go("add", "Other", "--sp", "1"), /nothing was changed/);
  assert.equal(p.read("PLAN.md"), broken);
});

test("save puts a task's files and its plan change in one commit and leaves other work alone", (t) => {
  const p = project(t);
  p.write("old.txt", "1\n");
  p.write("staged-delete.txt", "1\n");
  p.git("add", "old.txt", "staged-delete.txt");
  p.git("commit", "-q", "-m", "second");
  p.go("add", "Fix", "--sp", "1");
  p.write("game.txt", "2\n");
  p.git("add", "game.txt");
  p.write("src/new.txt", "1\n");
  p.write("src/other.txt", "1\n");
  p.remove("old.txt");
  p.git("rm", "-q", "staged-delete.txt");
  p.go("done", "SON-01", "--checked", "played it");
  p.go("save", "SON-01: fix", "./src/new.txt", "old.txt", "staged-delete.txt");
  assert.equal(p.git("show", "--name-only", "--no-renames", "--format=", "HEAD"), "PLAN-ARCHIVE.md\nPLAN.md\nold.txt\nsrc/new.txt\nstaged-delete.txt");
  assert.equal(p.git("status", "--porcelain", "-uall"), "M  game.txt\n?? src/other.txt");
});

test("save refuses a commit with only the plan, except for changing computers", (t) => {
  const p = project(t);
  p.go("add", "Fix", "--sp", "1");
  halfDone(p, "SON-01");
  const before = p.git("rev-parse", "HEAD");
  assert.throws(() => p.go("save", "plan: SON-01 partial"), /commit of a task/);
  assert.throws(() => p.go("save", "plan: SON-01 partial", "PLAN.md", ".docs/tasks/SON-01.md"), /commit of a task/);
  assert.equal(p.git("rev-parse", "HEAD"), before);
  p.go("save", "plan: move to another computer", "--plan-only");
  assert.equal(p.git("show", "--name-only", "--format=", "HEAD"), ".docs/tasks/SON-01.md\nPLAN.md");
});

test("save refuses a folder, a wildcard or a file without changes", (t) => {
  const p = project(t);
  p.go("add", "Fix", "--sp", "1");
  p.write("src/new.txt", "1\n");
  const before = p.git("rev-parse", "HEAD");
  for (const name of ["src", ".", "*", "game.txt", "src/typo.txt"]) {
    assert.throws(() => p.go("save", "SON-01: fix", "src/new.txt", name), /not a changed file/);
  }
  assert.equal(p.git("rev-parse", "HEAD"), before);
});

test("a computer without its own letters is told what is taken", (t) => {
  const p = project(t);
  p.go("add", "Fix", "--sp", "1");
  p.git("config", "wj.planPrefix", "");
  assert.throws(() => p.go("add", "Other", "--sp", "1"), /taken: SON/);
});
