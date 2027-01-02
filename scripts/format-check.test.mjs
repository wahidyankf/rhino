// The process behaviour of the format-check entry over the repository that holds it, with stand-ins for go and pnpm. The
// single steps are tested beside the logic, in lib/format-check.test.mjs.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const MODE_EXECUTABLE = 0o755;

await test("the gate checks the listed shell files with shfmt and the other sources with oxfmt, rewriting none", (t) => {
  const directory = mkdtempSync(path.join(os.tmpdir(), "format-check-entry-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  const log = path.join(directory, "log");
  for (const name of ["go", "pnpm"]) {
    writeFileSync(path.join(directory, name), `#!/bin/sh\nprintf '%s\\n' "${name} $*" >>"${log}"\n`);
    chmodSync(path.join(directory, name), MODE_EXECUTABLE);
  }
  const { status, stderr } = spawnSync(process.execPath, [path.join(import.meta.dirname, "format-check.mjs")], {
    cwd: directory,
    encoding: "utf8",
    env: { ...process.env, PATH: `${directory}${path.delimiter}${String(process.env.PATH)}` },
  });
  assert.equal(status, 0, stderr);
  const [shfmt, oxfmt, end] = readFileSync(log, "utf8").split("\n");
  assert.match(String(shfmt), /^go tool shfmt -d -- \.husky\/commit-msg \.husky\/pre-commit \.husky\/pre-push hippo /u);
  assert.equal(oxfmt, "pnpm exec oxfmt --check .");
  assert.equal(end, "");
});
