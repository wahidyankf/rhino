// Tests for the steps of the format-check gate, with stand-ins for the list, go, and pnpm.
import assert from "node:assert/strict";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { runFormatCheck } from "./format-check.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_LIST = 9;
const STATUS_SHFMT = 3;
const STATUS_OXFMT = 4;
const STATUS_NOT_FOUND = 127;

/**
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @param {{ list?: number, go?: number | null, pnpm?: number }} [statuses] - What each stand-in exits with.
 * @returns {{ calls: string, status: number, stderr: string }} The stand-ins' calls, the status, and errors.
 */
function check(t, { list = 0, go = 0, pnpm = 0 } = {}) {
  const root = realpathSync(mkdtempSync(path.join(os.tmpdir(), "format-check-steps-")));
  t.after(() => rmSync(root, { force: true, recursive: true }));
  const log = path.join(root, "log");
  writeFileSync(log, "");
  mkdirSync(path.join(root, "scripts"));
  const programs = [
    ["scripts/shell-files.sh", `printf 'a.sh\\nb c.sh\\n'\nexit ${list}`],
    ...(go === null ? [] : [["go", `printf '%s|' "$PWD" go "$@" >>"${log}"\necho >>"${log}"\nexit ${go}`]]),
    ["pnpm", `printf '%s|' "$PWD" pnpm "$@" >>"${log}"\necho >>"${log}"\nexit ${pnpm}`],
  ];
  for (const [name, body] of programs) {
    writeFileSync(path.join(root, String(name)), `#!/bin/sh\n${body}\n`);
    chmodSync(path.join(root, String(name)), MODE_EXECUTABLE);
  }
  let stderr = "";
  const status = runFormatCheck({
    env: { PATH: root },
    root,
    stderr: { write: (text) => (stderr += text) },
    stdio: "ignore",
  });
  return { calls: readFileSync(log, "utf8").replaceAll(root, "ROOT"), status, stderr };
}

await test("shfmt judges every listed file and then oxfmt the whole tree, both from the root", (t) => {
  assert.deepEqual(check(t), {
    calls: "ROOT|go|tool|shfmt|-d|--|a.sh|b c.sh|\nROOT|pnpm|exec|oxfmt|--check|.|\n",
    status: 0,
    stderr: "",
  });
});

await test("the first failing step ends the gate with its status", (t) => {
  assert.deepEqual(check(t, { list: STATUS_LIST }), { calls: "", status: STATUS_LIST, stderr: "" });
  const shfmt = check(t, { go: STATUS_SHFMT });
  assert.equal(shfmt.status, STATUS_SHFMT);
  assert.doesNotMatch(shfmt.calls, /pnpm/u);
  assert.equal(check(t, { pnpm: STATUS_OXFMT }).status, STATUS_OXFMT);
  assert.deepEqual(check(t, { go: null }), { calls: "", status: STATUS_NOT_FOUND, stderr: "go: command not found\n" });
});
