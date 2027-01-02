// Tests for the steps of the shell-lint gate.
import assert from "node:assert/strict";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { runShellLint } from "./shell-lint.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_LIST = 9;

/**
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @param {string} script - The list program.
 * @returns {Promise<{ analysed: string[][], outcome: object }>} What was analysed, and how the gate ended.
 */
async function lint(t, script) {
  const root = mkdtempSync(path.join(os.tmpdir(), "shell-lint-steps-"));
  t.after(() => rmSync(root, { force: true, recursive: true }));
  mkdirSync(path.join(root, "scripts"));
  writeFileSync(path.join(root, "scripts", "shell-files.sh"), script);
  chmodSync(path.join(root, "scripts", "shell-files.sh"), MODE_EXECUTABLE);
  /** @type {string[][]} */
  const analysed = [];
  const outcome = await runShellLint({
    analyse: async (args) => {
      analysed.push([...args]);
      return { signal: null, status: 1 };
    },
    env: process.env,
    root,
    stderr: { write: () => true },
  });
  return { analysed, outcome };
}

await test("the analyser gets every optional check at style severity over the list, and its outcome is the gate's", async (t) => {
  assert.deepEqual(await lint(t, '#!/bin/sh\nprintf "a.sh\\nb.sh\\n"\n'), {
    analysed: [["--enable=all", "--severity=style", "--format=gcc", "--", "a.sh", "b.sh"]],
    outcome: { signal: null, status: 1 },
  });
});

await test("a list that cannot be produced stops the gate before any analysis", async (t) => {
  assert.deepEqual(await lint(t, "#!/bin/sh\nexit 9\n"), {
    analysed: [],
    outcome: { signal: null, status: STATUS_LIST },
  });
});
