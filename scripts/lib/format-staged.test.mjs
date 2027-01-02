// Tests for the choice of staged paths to format, with a stand-in oxfmt.
import assert from "node:assert/strict";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { formatStaged } from "./format-staged.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_OXFMT = 2;
const STATUS_NOT_FOUND = 127;
const STATUS_TERMINATE = 143;

/**
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @param {readonly string[]} paths - The paths the gate selected.
 * @param {{ files?: readonly string[], formatter?: string | null }} [options] - The files present and what oxfmt does.
 * @returns {{ formatted: string[], status: number, stderr: string }} The files oxfmt got, the status, and errors.
 */
function format(t, paths, { files = paths, formatter = "exit 0" } = {}) {
  const directory = mkdtempSync(path.join(os.tmpdir(), "format-staged-steps-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  const log = path.join(directory, "log");
  writeFileSync(log, "");
  for (const name of files) {
    mkdirSync(path.dirname(path.join(directory, name)), { recursive: true });
    writeFileSync(path.join(directory, name), "staged\n");
  }
  symlinkSync("nowhere", path.join(directory, "dangling.md"));
  if (formatter !== null) {
    const oxfmt = path.join(directory, "oxfmt");
    writeFileSync(oxfmt, `#!/bin/sh\nprintf '%s|' "$@" >>"${log}"\necho >>"${log}"\n${formatter}\n`);
    chmodSync(oxfmt, MODE_EXECUTABLE);
  }
  let stderr = "";
  const status = formatStaged({
    cwd: directory,
    env: { PATH: directory },
    paths,
    stderr: { write: (text) => (stderr += text) },
    stdio: "ignore",
  });
  const formatted = readFileSync(log, "utf8")
    .split("\n")
    .slice(0, -1)
    .map((line) => line.replace(/^--write\|--no-error-on-unmatched-pattern\|(?<file>.*)\|$/u, "$<file>"));
  return { formatted, status, stderr };
}

await test("each Markdown, data, and JavaScript path is formatted alone, in order", (t) => {
  const paths = ["a.md", "b.json", "c.yml", "d.yaml", "e.js", "f.mjs", "g.cjs", "h.ts", "i.tsx", "deep/j k.jsx", ".md"];
  assert.deepEqual(format(t, paths), { formatted: paths, status: 0, stderr: "" });
});

await test("deletions, generated manifests, and other files are left alone", (t) => {
  const skipped = [".claude/skills/catalog.json", ".claude/skills/provenance.json", "k.go", "l.sh", "m.MD", "md"];
  const result = format(t, ["gone.md", ...skipped, "dangling.md"], { files: skipped });
  assert.deepEqual(result, { formatted: ["dangling.md"], status: 0, stderr: "" });
  assert.deepEqual(format(t, []), { formatted: [], status: 0, stderr: "" });
});

await test("the first file oxfmt cannot format ends the run with its status", (t) => {
  assert.deepEqual(format(t, ["a.md", "b.md"], { formatter: "exit 2" }), {
    formatted: ["a.md"],
    status: STATUS_OXFMT,
    stderr: "",
  });
  assert.equal(format(t, ["a.md"], { formatter: "kill -s TERM $$" }).status, STATUS_TERMINATE);
  assert.deepEqual(format(t, ["a.md"], { formatter: null }), {
    formatted: [],
    status: STATUS_NOT_FOUND,
    stderr: "oxfmt: command not found\n",
  });
});
