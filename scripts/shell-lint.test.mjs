// The shell-lint gate hands every listed file to the pinned wrapper with every optional check enabled at style severity,
// and fails when the wrapper fails. The single steps are tested beside the logic, in lib/shell-lint.test.mjs.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const PROGRAM = [
  "shell-lint.mjs",
  "lib/shell-lint.mjs",
  "lib/shell-file-list.mjs",
  "lib/child-process.mjs",
  "lib/exit-status.mjs",
];
const TARGETS = ["darwin.aarch64", "darwin.x86_64", "linux.aarch64", "linux.x86_64"];
const STATUS_REFUSED = 125;
const MODE_EXECUTABLE = 0o755;

await test("the gate passes the strict flags and the whole file list to the wrapper, and takes its status", (t) => {
  const work = mkdtempSync(path.join(os.tmpdir(), "rhino-shell-lint-"));
  t.after(() => rmSync(work, { force: true, recursive: true }));
  const scripts = path.join(work, "tree", "scripts");
  for (const name of PROGRAM) {
    mkdirSync(path.dirname(path.join(scripts, name)), { recursive: true });
    copyFileSync(path.join(import.meta.dirname, name), path.join(scripts, name));
  }
  const list = path.join(scripts, "shell-files.sh");
  writeFileSync(list, '#!/bin/sh\nprintf "%s\\n" first.sh second.sh\n');
  chmodSync(list, MODE_EXECUTABLE);
  // A stand-in wrapper that records its arguments and fails with 1.
  const record = path.join(work, "arguments");
  writeFileSync(
    path.join(scripts, "lib", "shellcheck.mjs"),
    [
      'import { writeFileSync } from "node:fs";',
      "export async function runShellcheck({ args }) {",
      `  writeFileSync(${JSON.stringify(record)}, args.join("\\n"));`,
      "  return { signal: null, status: 1 };",
      "}",
      "",
    ].join("\n")
  );
  const { status, stderr } = spawnSync(process.execPath, [path.join(scripts, "shell-lint.mjs")], { encoding: "utf8" });
  assert.equal(status, 1, stderr);
  assert.equal(
    readFileSync(record, "utf8"),
    ["--enable=all", "--severity=style", "--format=gcc", "--", "first.sh", "second.sh"].join("\n")
  );
});

await test("the entry runs the pinned wrapper over the repository that holds it", (t) => {
  const cache = mkdtempSync(path.join(os.tmpdir(), "rhino-shell-lint-entry-"));
  t.after(() => rmSync(cache, { force: true, recursive: true }));
  // An archive that is a directory has no digest, so the pinned wrapper refuses before any download or analysis.
  for (const target of TARGETS) {
    mkdirSync(path.join(cache, "v0.11.0", target, `shellcheck-v0.11.0.${target}.tar.gz`), { recursive: true });
  }
  assert.ok(existsSync(path.join(import.meta.dirname, "shellcheck.mjs")));
  const { status, stderr } = spawnSync(process.execPath, [path.join(import.meta.dirname, "shell-lint.mjs")], {
    encoding: "utf8",
    env: { ...process.env, SHELLCHECK_INSTALL_CACHE: cache },
  });
  assert.equal(status, STATUS_REFUSED, stderr);
  assert.match(stderr, /^\[shellcheck\] the cached archive for .* does not match the pinned digest; remove /u);
});
