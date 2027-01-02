// The process behaviour of the integration entry: its status, output, and root. The steps are tested beside the logic,
// in lib/test-integration.test.mjs. The unshare and go here are stand-ins, alone on PATH, so no suite runs.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "test-integration.mjs");
const MODE_EXECUTABLE = 0o755;
const STATUS_OWN = 2;

await test("the entry runs the suites at the repository root, and ends as they end", (t) => {
  const directory = mkdtempSync(path.join(os.tmpdir(), "rhino-test-integration-entry-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  /**
   * @param {string} go - The shell body of the stand-in go.
   * @returns {import("node:child_process").SpawnSyncReturns<string>} The run of the entry.
   */
  const runEntry = (go) => {
    for (const [name, body] of [
      ["go", go],
      ["unshare", "exit 1"],
    ]) {
      const file = path.join(directory, String(name));
      writeFileSync(file, `#!/bin/sh\n${body}\n`);
      chmodSync(file, MODE_EXECUTABLE);
    }
    return spawnSync(process.execPath, [SCRIPT], { cwd: directory, encoding: "utf8", env: { PATH: directory } });
  };
  const failed = runEntry('printf "%s\\n" "$PWD"\nexit 2');
  assert.equal(failed.status, STATUS_OWN, failed.stderr);
  assert.match(failed.stdout, new RegExp(`^\\+ go test .*\\n${path.dirname(import.meta.dirname)}\\n$`, "u"));
  assert.equal(
    failed.stderr,
    "network denial: unavailable here, unshare -rn refused: \nnetwork denial: integration suites run without it\n"
  );
  assert.equal(runEntry("kill -s TERM $$").signal, "SIGTERM");
});
