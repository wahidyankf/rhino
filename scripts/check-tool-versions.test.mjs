// The process behaviour of the tool-versions entry: its status and output. The rules are tested beside the logic, in
// lib/check-tool-versions.test.mjs. The tools here are fake python3, jq, and uv executables, alone on PATH.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "check-tool-versions.mjs");
const MODE_EXECUTABLE = 0o755;

/**
 * @param {string} directory - The working directory of the run, which also holds the fake tools.
 * @returns {{ status: number | null, stderr: string, stdout: string }} The status and output of the entry.
 */
function runEntry(directory) {
  const { status, stderr, stdout } = spawnSync(process.execPath, [SCRIPT], {
    cwd: directory,
    encoding: "utf8",
    env: { PATH: directory },
  });
  return { status, stderr, stdout };
}

await test("the entry exits 0 and prints the matched pins, and exits 1 and prints the problem", (t) => {
  const directory = mkdtempSync(path.join(os.tmpdir(), "check-tool-versions-entry-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  for (const [name, line] of [
    ["jq", "jq-1.0.0"],
    ["python3", "Python 3.0.0"],
    ["uv", "uv 0.1.0"],
  ]) {
    const tool = path.join(directory, String(name));
    writeFileSync(tool, `#!/bin/sh\nprintf '%s\\n' '${line}'\n`);
    chmodSync(tool, MODE_EXECUTABLE);
  }
  writeFileSync(path.join(directory, ".mise.toml"), '[tools]\njq = "1.0.0"\npython = "3.0.0"\nuv = "0.1.0"\n');
  assert.deepEqual(runEntry(directory), {
    status: 0,
    stderr: "",
    stdout: "tool versions match .mise.toml: python 3.0.0, jq 1.0.0, uv 0.1.0\n",
  });
  rmSync(path.join(directory, ".mise.toml"));
  assert.deepEqual(runEntry(directory), {
    status: 1,
    stderr: "tool-versions: cannot read .mise.toml\n",
    stdout: "",
  });
});
