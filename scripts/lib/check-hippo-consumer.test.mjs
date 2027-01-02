// Tests for each rule of the Hippo consumer check, over a synthetic repository in a temporary directory.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { checkHippoConsumer } from "./check-hippo-consumer.mjs";

const STATUS_UNREADABLE = 2;
const STATUS_MALFORMED = 5;
const STATUS_OTHER = 2;
const STATUS_NOT_RUNNABLE = 126;
const STATUS_NOT_FOUND = 127;
const STATUS_GIT_FATAL = 128;
const STATUS_SIGTERM = 143;
const EXECUTABLE = 0o755;
const NOT_EXECUTABLE = 0o644;
const COMMIT = "0".repeat("0123456789012345678901234567890123456789".length);
const RULE =
  "`124` `125` never-started never retried protocol-mismatch\n" +
  "Hippo repository at the commit in `hippo.lock` 30 days\n";
const PHRASES = [
  "`124`",
  "never-started",
  "`125`",
  "never retried",
  "protocol-mismatch",
  "Hippo repository at the commit in `hippo.lock`",
  "30 days",
];
const TIERS = '{"schemaVersion":3,"coordination":{"tiers":{"standard":{},"heavy":{},"light":{}}}}';
/** @type {Readonly<Record<string, string>>} */
const PASSING = {
  "AGENTS.md": "{repository location}/worktrees/<name>/\n",
  "docs/reference/resource-aware-development.md": RULE,
  hippo: "# HIPPO_DEFAULT_IDENTITY\n# --path-format=absolute --git-common-dir\n",
  "hippo.identity.json": '{"schemaVersion":1,"source":"rhino"}',
  "hippo.local.json.example": TIERS,
  "hippo.lock": `version=v0.13.4\ncommit=${COMMIT}\n`,
};
// The offending commands are joined from parts, so the check does not find them in this file.
const GUARD = ["./hippo", "run"].join(" ");
const UNTIERED = `${GUARD} --class ephemeral -- true`;
const NESTED = `${GUARD} --class ephemeral --resource-tier light -- ${["pnpm", "run"].join(" ")} lint`;

const ENVIRONMENT = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith("GIT_")));
Object.assign(ENVIRONMENT, { GIT_CONFIG_GLOBAL: os.devNull, GIT_CONFIG_SYSTEM: os.devNull });

/**
 * @param {import("node:test").TestContext} t - The test that owns the directory.
 * @param {string} body - What the stand-in does.
 * @param {number} [mode] - The permissions of the file.
 * @returns {string} A directory that holds only a stand-in for git.
 */
function standInGit(t, body, mode = EXECUTABLE) {
  const directory = mkdtempSync(path.join(os.tmpdir(), "hippo-consumer-git-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  writeFileSync(path.join(directory, "git"), `#!/bin/sh\n${body}\n`, { mode });
  return directory;
}

/**
 * @param {string} cause - How git grep ended.
 * @returns {string} What the check says when it could not judge the tracked lines.
 */
function unjudged(cause) {
  return `check-hippo-consumer: git grep ended with ${cause}, so the tracked lines were not judged\n`;
}

/**
 * @param {import("node:test").TestContext} t - The test that owns the repository.
 * @param {Readonly<Record<string, string | null>>} changes - Files to replace, or to leave out with null.
 * @param {NodeJS.ProcessEnv} [extra] - More environment for the check.
 * @returns {{ status: number, stderr: string, stdout: string }} The result of one run of the check.
 */
function check(t, changes, extra = {}) {
  const root = mkdtempSync(path.join(os.tmpdir(), "hippo-consumer-rules-"));
  t.after(() => rmSync(root, { force: true, recursive: true }));
  for (const [name, text] of Object.entries({ ...PASSING, ...changes })) {
    if (text !== null) {
      mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
      writeFileSync(path.join(root, name), text);
    }
  }
  execFileSync("git", ["init", "--quiet", root], { env: ENVIRONMENT });
  execFileSync("git", ["add", "-A"], { cwd: root, env: ENVIRONMENT });
  const written = { stderr: "", stdout: "" };
  const status = checkHippoConsumer({
    env: { ...ENVIRONMENT, ...extra },
    root,
    stderr: { write: (text) => (written.stderr += text) },
    stdout: { write: (text) => (written.stdout += text) },
  });
  return { status, ...written };
}

await test("a consuming repository that follows every rule passes", (t) => {
  assert.deepEqual(check(t, {}), { status: 0, stderr: "", stdout: "PASS: Rhino Hippo consumer policy is aligned\n" });
});

await test("an identity or a policy example with another value is refused without a message", (t) => {
  for (const [name, text] of [
    ["hippo.identity.json", '{"schemaVersion":2,"source":"rhino"}'],
    ["hippo.identity.json", '{"schemaVersion":1,"source":"other"}'],
    ["hippo.local.json.example", TIERS.replace('"schemaVersion":3', '"schemaVersion":2')],
    ["hippo.local.json.example", '{"schemaVersion":3,"coordination":{"tiers":{"heavy":{},"light":{}}}}'],
  ]) {
    assert.deepEqual(check(t, { [String(name)]: String(text) }), { status: 1, stderr: "", stdout: "" });
  }
});

await test("a missing JSON file is 2, and one that cannot be judged is 5", (t) => {
  const missing = check(t, { "hippo.identity.json": null });
  assert.equal(missing.status, STATUS_UNREADABLE);
  assert.match(missing.stderr, /^check-hippo-consumer: cannot read .*hippo\.identity\.json/u);
  assert.equal(check(t, { "hippo.identity.json": "null" }).status, 1);
  for (const text of ["{bad", "[]"]) {
    const result = check(t, { "hippo.identity.json": text });
    assert.equal(result.status, STATUS_MALFORMED, text);
    assert.match(result.stderr, /hippo\.identity\.json/u);
  }
  for (const text of ['{"schemaVersion":3}', '{"schemaVersion":3,"coordination":{"tiers":null}}']) {
    assert.equal(check(t, { "hippo.local.json.example": text }).status, STATUS_MALFORMED, text);
  }
});

await test("a lock without a stable version or a full commit is refused", (t) => {
  for (const lock of [
    `commit=${COMMIT}\n`,
    `version=v01.0.0\ncommit=${COMMIT}\n`,
    `version=v0.13.4\r\ncommit=${COMMIT}\n`,
    "version=v0.13.4\ncommit=abc\n",
  ]) {
    assert.deepEqual(check(t, { "hippo.lock": lock }), { status: 1, stderr: "", stdout: "" });
  }
  assert.equal(check(t, { "hippo.lock": null }).status, STATUS_UNREADABLE);
});

await test("a wrapper without its identity or its common Git directory is refused", (t) => {
  for (const text of ["# HIPPO_DEFAULT_IDENTITY\n", "# --path-format=absolute --git-common-dir\n"]) {
    assert.deepEqual(check(t, { hippo: text }), { status: 1, stderr: "", stdout: "" });
  }
  assert.equal(check(t, { hippo: null }).status, STATUS_UNREADABLE);
});

await test("each required phrase is required, and a missing document is refused", (t) => {
  for (const phrase of PHRASES) {
    const rule = RULE.replaceAll(phrase, "");
    assert.equal(check(t, { "docs/reference/resource-aware-development.md": rule }).status, 1, phrase);
  }
  assert.equal(check(t, { "AGENTS.md": "worktrees\n" }).status, 1);
  const missing = check(t, { "AGENTS.md": null });
  assert.equal(missing.status, 1);
  assert.match(missing.stderr, /^check-hippo-consumer: cannot read .*AGENTS\.md/u);
});

await test("a tracked HIPPO command without a resource tier is named", (t) => {
  assert.deepEqual(check(t, { "note.md": `${UNTIERED}\n`, "ok.md": `${NESTED.replace("pnpm run", "go test")}\n` }), {
    status: 1,
    stderr: `FAIL: HIPPO commands missing --resource-tier:\nnote.md:1:${UNTIERED}\n`,
    stdout: "",
  });
});

await test("a tracked HIPPO command that guards a package script again is named", (t) => {
  assert.deepEqual(check(t, { "note.md": `${NESTED}\n` }), {
    status: 1,
    stderr: `FAIL: HIPPO commands double-guard package scripts:\nnote.md:1:${NESTED}\n`,
    stdout: "",
  });
});

await test("tracked HIPPO commands that name a resource tier and run no package script pass", (t) => {
  const result = check(t, { "note.md": `${GUARD} --class ephemeral --resource-tier light -- true\n` });
  assert.deepEqual(result, { status: 0, stderr: "", stdout: "PASS: Rhino Hippo consumer policy is aligned\n" });
});

await test("a git that cannot start is named and fails the check", (t) => {
  assert.deepEqual(check(t, {}, { PATH: "" }), {
    status: STATUS_NOT_FOUND,
    stderr: `git: command not found\n${unjudged("status 127")}`,
    stdout: "",
  });
});

await test("a git that cannot be run fails the check", (t) => {
  const result = check(t, {}, { PATH: standInGit(t, "exit 1", NOT_EXECUTABLE) });
  assert.equal(result.status, STATUS_NOT_RUNNABLE);
  assert.equal(result.stdout, "");
  assert.ok(result.stderr.endsWith(unjudged("status 126")), result.stderr);
});

await test("a git that cannot read the repository fails the check with its own status", (t) => {
  const result = check(t, {}, { GIT_DIR: path.join(os.devNull, "missing") });
  assert.equal(result.status, STATUS_GIT_FATAL);
  assert.equal(result.stdout, "");
  assert.match(result.stderr, /^fatal: not a git repository/u);
  assert.ok(result.stderr.endsWith(unjudged("status 128")), result.stderr);
});

await test("a git grep status other than a match or no match fails the check", (t) => {
  assert.deepEqual(check(t, {}, { PATH: standInGit(t, "exit 2") }), {
    status: STATUS_OTHER,
    stderr: unjudged("status 2"),
    stdout: "",
  });
});

await test("a git ended by a signal fails the check", (t) => {
  assert.deepEqual(check(t, {}, { PATH: standInGit(t, "kill -TERM $$") }), {
    status: STATUS_SIGTERM,
    stderr: unjudged("signal SIGTERM"),
    stdout: "",
  });
});

await test("the check does not judge its own source", (t) => {
  const result = check(t, { "scripts/lib/check-hippo-consumer.mjs": `${UNTIERED}\n${NESTED}\n` });
  assert.equal(result.status, 0, result.stderr);
});
