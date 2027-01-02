// The process behaviour of the js-toolchain entry: its status and output. The rules are tested beside the logic, in
// lib/check-js-toolchain.test.mjs. Each run checks a small synthetic repository in a temporary directory.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "check-js-toolchain.mjs");
const CATEGORIES = ["correctness", "suspicious", "pedantic", "perf", "style", "restriction", "nursery"];
/** @type {Readonly<Record<string, string>>} */
const PASSING_TREE = {
  ".mise.toml": '[tools]\nnode = "24.0.0"\npnpm = "10.0.0"\n',
  ".oxlintrc.json": `{ "categories": { ${CATEGORIES.map((name) => `"${name}": "error"`).join(", ")} } }\n`,
  "package.json": JSON.stringify({
    devDependencies: { typescript: "7.0.0" },
    packageManager: "pnpm@10.0.0",
    scripts: { lint: "oxlint --type-aware --deny-warnings ." },
  }),
  "pnpm-lock.yaml": "lockfileVersion: '9.0'\n",
  "pnpm-workspace.yaml": "minimumReleaseAge: 10080\n",
  "repo-config.yml": "id: js-typecheck\n",
  "tsconfig.json":
    '{ "compilerOptions": { "allowJs": true, "checkJs": true, "strict": true, "noUncheckedIndexedAccess": true } }\n',
};

await test("the entry exits 0 and prints the summary, and exits 1 and prints each failure", (t) => {
  const fixture = mkdtempSync(path.join(os.tmpdir(), "toolchain-entry-"));
  t.after(() => rmSync(fixture, { force: true, recursive: true }));
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
  Object.assign(env, {
    GIT_CEILING_DIRECTORIES: path.dirname(fixture),
    GIT_CONFIG_GLOBAL: os.devNull,
    GIT_CONFIG_SYSTEM: os.devNull,
  });
  const runEntry = () => {
    const { status, stderr, stdout } = spawnSync(process.execPath, [SCRIPT], { cwd: fixture, encoding: "utf8", env });
    return { status, stderr, stdout };
  };
  execFileSync("git", ["init", "--quiet", fixture], { env });
  for (const [name, text] of Object.entries(PASSING_TREE)) {
    writeFileSync(path.join(fixture, name), text);
  }
  execFileSync("git", ["add", "-A"], { cwd: fixture, env });
  assert.deepEqual(runEntry(), {
    status: 0,
    stderr: "",
    stdout: `js-toolchain: rules 1-3, 6-9, 14, and 15 hold, and rule 4 install checks and rule 13 heading, reason, and scope checks hold, over ${Object.keys(PASSING_TREE).length} tracked files\n`,
  });
  execFileSync("git", ["rm", "--quiet", "--cached", "pnpm-lock.yaml"], { cwd: fixture, env });
  assert.deepEqual(runEntry(), { status: 1, stderr: "rule 2: pnpm-lock.yaml is not tracked\n", stdout: "" });
});
