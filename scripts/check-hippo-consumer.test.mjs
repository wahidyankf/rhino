// The process behaviour of the check-hippo-consumer entry. Markdown prose is wrapped at 120 columns, and a wrapped list
// item puts the line break plus its indent between two words of a required phrase. The check must match such a phrase in
// both directions: accept it when it is present across a wrap, and refuse the document when it is absent. A check
// verified only on the wrapped-accept case would pass while accepting everything. The single rules are tested beside the
// logic, in lib/check-hippo-consumer.test.mjs.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "check-hippo-consumer.mjs");
const LOGIC = ["check-hippo-consumer.mjs", "exit-status.mjs"];
const PASS = "PASS: Rhino Hippo consumer policy is aligned\n";
const COMMIT_LENGTH = 40;

const FLAT_RULE = [
  "`124` `125` never-started",
  "`hippo.coordination.protocol-mismatch` is never retried: drain first.",
  "Hippo repository at the commit in `hippo.lock`; kept 30 days.",
].join("\n");
const WRAPPED_RULE = [
  "`124` `125` never-started",
  "- **`125`** `hippo.coordination.protocol-mismatch` is never",
  "  retried: drain first. The Hippo repository at the commit in",
  "  `hippo.lock`; kept",
  "    30",
  "  days.",
].join("\n");
const MISSING_RULE = [
  "`124` `125` never-started",
  "`hippo.coordination.protocol-mismatch` is retried once: drain first.",
  "Hippo repository at the commit in `hippo.lock`; kept 30 days.",
].join("\n");

const ENVIRONMENT = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
Object.assign(ENVIRONMENT, { GIT_CONFIG_GLOBAL: os.devNull, GIT_CONFIG_SYSTEM: os.devNull });

/**
 * Builds a minimal consuming repository whose resource rule is the given text.
 * @param {string} root - The directory to fill.
 * @param {string} rule - The text of the resource rule.
 */
function makeFixture(root, rule) {
  mkdirSync(path.join(root, "scripts", "lib"), { recursive: true });
  mkdirSync(path.join(root, "docs", "reference"), { recursive: true });
  copyFileSync(SCRIPT, path.join(root, "scripts", "check-hippo-consumer.mjs"));
  for (const name of LOGIC) {
    copyFileSync(path.join(import.meta.dirname, "lib", name), path.join(root, "scripts", "lib", name));
  }
  const files = {
    "AGENTS.md": "{repository location}/worktrees/<name>/\n",
    "docs/reference/resource-aware-development.md": `${rule}\n`,
    hippo: "#!/bin/sh\n# HIPPO_DEFAULT_IDENTITY\n# --path-format=absolute --git-common-dir\n",
    "hippo.identity.json": '{"schemaVersion":1,"source":"rhino"}\n',
    "hippo.local.json.example": '{"schemaVersion":3,"coordination":{"tiers":{"heavy":{},"light":{},"standard":{}}}}\n',
    "hippo.lock": `version=v0.13.4\ncommit=${"0".repeat(COMMIT_LENGTH)}\n`,
  };
  for (const [name, text] of Object.entries(files)) {
    writeFileSync(path.join(root, name), text);
  }
  execFileSync("git", ["init", "--quiet", root], { env: ENVIRONMENT });
}

/**
 * @param {string} script - The entry to run.
 * @returns {{ status: number | null, stdout: string }} The status and standard output of the entry.
 */
function runEntry(script) {
  const { status, stdout } = spawnSync(process.execPath, [script], { encoding: "utf8", env: ENVIRONMENT });
  return { status, stdout };
}

/** @type {readonly [string, string, { status: number, stdout: string }][]} */
const CASES = [
  ["phrases on single lines are accepted", FLAT_RULE, { status: 0, stdout: PASS }],
  ["phrases wrapped across lines with indentation are accepted", WRAPPED_RULE, { status: 0, stdout: PASS }],
  ["a document without a required phrase is refused", MISSING_RULE, { status: 1, stdout: "" }],
];

await Promise.all(
  CASES.map(([label, rule, expected]) =>
    test(label, (t) => {
      const root = mkdtempSync(path.join(os.tmpdir(), "hippo-consumer-"));
      t.after(() => rmSync(root, { force: true, recursive: true }));
      makeFixture(root, rule);
      assert.deepEqual(runEntry(path.join(root, "scripts", "check-hippo-consumer.mjs")), expected);
    })
  )
);

await test("the entry judges the repository that holds it", () => {
  assert.deepEqual(runEntry(SCRIPT), { status: 0, stdout: PASS });
});
