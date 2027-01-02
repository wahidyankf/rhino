// Tests for reading the one list of shell files that the formatter and the analyser share.
import assert from "node:assert/strict";
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { listShellFiles } from "./shell-file-list.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_OWN = 9;

/**
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @param {string | null} script - The list program, or null for none.
 * @returns {{ files: string[], status: number, stderr: string }} The files, the status, and standard error.
 */
function read(t, script) {
  const root = mkdtempSync(path.join(os.tmpdir(), "shell-file-list-"));
  t.after(() => rmSync(root, { force: true, recursive: true }));
  if (script !== null) {
    mkdirSync(path.join(root, "scripts"));
    writeFileSync(path.join(root, "scripts", "shell-files.sh"), script);
    chmodSync(path.join(root, "scripts", "shell-files.sh"), MODE_EXECUTABLE);
  }
  let stderr = "";
  const result = listShellFiles({ env: process.env, root, stderr: { write: (text) => (stderr += text) } });
  return { ...result, stderr };
}

await test("each line is one file, and an empty list stays one empty name, as a here-document reads it", (t) => {
  assert.deepEqual(read(t, '#!/bin/sh\nprintf "a b.sh\\n  c.sh\\n\\n"\n'), {
    files: ["a b.sh", "  c.sh"],
    status: 0,
    stderr: "",
  });
  assert.deepEqual(read(t, "#!/bin/sh\n"), { files: [""], status: 0, stderr: "" });
});

await test("a list that cannot be produced stops with its status", (t) => {
  assert.deepEqual(read(t, '#!/bin/sh\necho broken >&2\nprintf "partial.sh\\n"\nexit 9\n'), {
    files: [],
    status: STATUS_OWN,
    stderr: "broken\n",
  });
  const missing = read(t, null);
  assert.deepEqual({ files: missing.files, status: missing.status }, { files: [], status: 127 });
});
