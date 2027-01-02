// The process behaviour of the format-staged entry: staged paths that oxfmt ignores do not fail the commit, and a file it
// cannot format does. The choice of paths is tested beside the logic, in lib/format-staged.test.mjs.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "format-staged.mjs");
const TOOLS = path.join(path.dirname(import.meta.dirname), "node_modules", ".bin");

/**
 * @param {string} directory - The tree that holds the staged paths.
 * @param {readonly string[]} paths - The paths the gate selected.
 * @returns {{ status: number | null, stderr: string, stdout: string }} The status and output of the entry.
 */
function run(directory, paths) {
  return spawnSync(process.execPath, [SCRIPT, ...paths], {
    cwd: directory,
    encoding: "utf8",
    env: { ...process.env, PATH: `${TOOLS}${path.delimiter}${String(process.env.PATH)}` },
  });
}

/**
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @returns {string} A tree with an ignored file and a broken file.
 */
function tree(t) {
  const directory = mkdtempSync(path.join(os.tmpdir(), "format-staged-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  writeFileSync(path.join(directory, ".oxfmtrc.json"), '{"ignorePatterns":["ignored.md"]}\n');
  writeFileSync(path.join(directory, "ignored.md"), "# ignored\n");
  writeFileSync(path.join(directory, "broken.js"), "const broken = ;\n");
  return directory;
}

await test("ignored staged paths do not fail formatting", (t) => {
  const directory = tree(t);
  const { status, stderr } = run(directory, ["ignored.md"]);
  assert.equal(status, 0, stderr);
  assert.equal(readFileSync(path.join(directory, "ignored.md"), "utf8"), "# ignored\n");
});

await test("syntax errors fail staged formatting", (t) => {
  const { status, stderr, stdout } = run(tree(t), ["broken.js"]);
  assert.notEqual(status, 0);
  assert.match(`${stdout}${stderr}`, /Unexpected token/u);
});
