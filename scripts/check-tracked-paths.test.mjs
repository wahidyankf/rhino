// Verifies the tracked-path guard against the repository's own declared policy: a forbidden path anywhere in the Git index
// is refused, whether it is staged or already committed, as a pull-request checkout has it. Each case runs in a fixture
// repository it creates and removes; the checkout under test is never written. The fixture holds a copy of this
// repository's Go source, so the guard builds RHINO there as it does here. The failures of the single steps are tested
// beside the logic, in lib/check-tracked-paths.test.mjs.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import {
  chmodSync,
  copyFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const REPOSITORY = path.dirname(import.meta.dirname);
const GUARD_FILES = [
  "scripts/check-tracked-paths.mjs",
  "scripts/lib/check-tracked-paths.mjs",
  "scripts/lib/child-process.mjs",
  "scripts/lib/exit-status.mjs",
];
const SOURCES = ["cmd", "internal", "go.mod", "go.sum", "repo-config.yml"];
const FORBIDDEN = [
  ".env",
  "apps/web/.env.production",
  "apps/web/.env.example.bak",
  "apps/.env.example/.env",
  "repo-config.local.yml",
  "nested/agent-context.local.yml",
  ".claude/agents/a.md",
  ".codex/agents/a.toml",
  ".opencode/agents/a.md",
  ".commandcode/agents/a.md",
  ".pi/agents/a.md",
  ".agents/agents/a/AGENT.md",
  "secrets/token",
  "apps/web/secrets/key",
  "credentials/key",
  "apps/web/credentials/deep/key",
  "secrets/.env.example",
  "apps/web/credentials/.env.example",
  "Secrets/.env.example",
  "apps/web/CREDENTIALS/.env.example",
  "hippo.local.json",
  "tools/hippo.local.json",
  ".claude/settings.local.json",
  "apps/web/.claude/settings.local.json",
  ".commandcode/taste/taste.md",
  ".serena/memories/note.md",
  ".serena/cache/index",
  ".serena/project.local.yml",
  ".rhino-adapter-transaction-1/a.md",
  "nested/.rhino-adapter-transaction-1/a.md",
  ".commandcode/settings.local.json",
  "apps/web/.commandcode/settings.local.json",
  "apps/web/.commandcode/taste/taste.md",
  "apps/web/.serena/memories/note.md",
];
const STATUS_HANGUP = 129;
const STATUS_INTERRUPT = 130;
const STATUS_TERMINATE = 143;
const SIGNALS = [
  ["HUP", STATUS_HANGUP],
  ["INT", STATUS_INTERRUPT],
  ["TERM", STATUS_TERMINATE],
];
const MODE_EXECUTABLE = 0o755;
const STATUS_UNREADABLE_INDEX = 128;

/** @returns {NodeJS.ProcessEnv} The environment without Git's repository variables or the host's Git configuration. */
function cleanEnvironment() {
  const local = execFileSync("git", ["rev-parse", "--local-env-vars"], { encoding: "utf8" }).split("\n");
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !local.includes(key)));
  Object.assign(env, { GIT_CONFIG_GLOBAL: os.devNull, GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_SYSTEM: os.devNull });
  return env;
}

const ENVIRONMENT = cleanEnvironment();
const work = realpathSync(mkdtempSync(path.join(os.tmpdir(), "tracked-paths-test-")));
const template = path.join(work, "template");
const primary = path.join(work, "repo");
const linked = path.join(work, "linked");

/**
 * @param {string} fixture - The repository to work in.
 * @param {readonly string[]} args - The Git arguments.
 * @param {NodeJS.ProcessEnv} [extra] - More environment for this command.
 */
function git(fixture, args, extra = {}) {
  const identity = [
    "-c",
    "user.name=test",
    "-c",
    "user.email=test@example.invalid",
    "-c",
    "core.excludesFile=/dev/null",
  ];
  execFileSync("git", ["-C", fixture, ...identity, ...args], { env: { ...ENVIRONMENT, ...extra } });
}

/**
 * Creates synthetic files.
 * @param {readonly string[]} paths - The files, relative to the fixture.
 * @param {string} [fixture] - The repository that gets them.
 */
function put(paths, fixture = primary) {
  for (const name of paths) {
    mkdirSync(path.dirname(path.join(fixture, name)), { recursive: true });
    writeFileSync(path.join(fixture, name), "synthetic\n");
  }
}

/** @param {...string} paths - Files to create and force into the index. */
function stage(...paths) {
  put(paths);
  git(primary, ["add", "-f", "--", ...paths]);
}

/** @param {...string} paths - Files to create, force into the index, and commit. */
function commitPaths(...paths) {
  stage(...paths);
  git(primary, ["commit", "-q", "-m", "paths"]);
}

function resetFixture() {
  rmSync(primary, { force: true, recursive: true });
  rmSync(linked, { force: true, recursive: true });
  cpSync(template, primary, { recursive: true });
  execFileSync("git", ["init", "-q", primary], { env: ENVIRONMENT });
  put(["README.md"]);
  // The copied source stays untracked, so each case judges only the paths that it tracks.
  git(primary, ["add", "--", "README.md"]);
  git(primary, ["commit", "-q", "-m", "fixture"]);
}

/**
 * Runs the fixture's guard from its root.
 * @param {NodeJS.ProcessEnv} [extra] - More environment for the guard.
 * @param {string} [fixture] - The repository whose guard runs.
 * @returns {{ output: string, status: number | null }} What the guard wrote, and its status.
 */
function runGuard(extra = {}, fixture = primary) {
  const { status, stderr, stdout } = spawnSync(process.execPath, ["scripts/check-tracked-paths.mjs"], {
    cwd: fixture,
    encoding: "utf8",
    env: { ...ENVIRONMENT, ...extra },
  });
  return { output: `${stdout}${stderr}`, status };
}

/** @param {NodeJS.ProcessEnv} [extra] - More environment for the guard. */
function allows(extra) {
  const { output, status } = runGuard(extra);
  assert.equal(status, 0, output.split("\n").slice(0, -1).join("\n"));
}

/**
 * The guard must exit 1 and name the path.
 * @param {string} name - The forbidden path.
 * @param {NodeJS.ProcessEnv} [extra] - More environment for the guard.
 * @param {string} [fixture] - The repository whose guard runs.
 */
function refuses(name, extra, fixture) {
  const { output, status } = runGuard(extra, fixture);
  assert.equal(status, 1, output);
  assert.ok(output.includes(name), `the finding does not name ${name}: ${output}`);
}

/**
 * @param {string} name - A program that stands in for the real one.
 * @param {string} script - Its shell text.
 * @returns {string} A PATH with the stand-in first.
 */
function standIn(name, script) {
  const directory = mkdtempSync(path.join(work, "shim-"));
  writeFileSync(path.join(directory, name), `#!/bin/sh\n${script}`);
  chmodSync(path.join(directory, name), MODE_EXECUTABLE);
  return `${directory}${path.delimiter}${String(ENVIRONMENT.PATH)}`;
}

/** @param {string} fixture - The directory that gets the guard and the sources it builds. */
function copyGuard(fixture) {
  mkdirSync(path.join(fixture, "scripts", "lib"), { recursive: true });
  for (const name of GUARD_FILES) {
    copyFileSync(path.join(REPOSITORY, name), path.join(fixture, name));
  }
}

await test("the guard judges the whole index of a fixture repository", async (t) => {
  t.after(() => rmSync(work, { force: true, recursive: true }));
  assert.ok(existsSync(path.join(REPOSITORY, "scripts/check-tracked-paths.mjs")), "the tracked-path guard is missing");
  copyGuard(template);
  for (const name of SOURCES) {
    cpSync(path.join(REPOSITORY, name), path.join(template, name), { recursive: true });
  }

  await t.test("a clean tree is allowed", () => {
    resetFixture();
    allows();
  });

  await t.test("tracked example templates, at the root and beside a consumer, are allowed", () => {
    resetFixture();
    commitPaths(".env.example", "apps/web/.env.example", "repo-config.local.example.yml", "hippo.local.json.example");
    allows();
  });

  await t.test("tracked tool configuration beside machine-local tool files is allowed", () => {
    resetFixture();
    commitPaths(".serena/project.yml", ".serena/README.md", ".commandcode/settings.json", ".claude/settings.json");
    allows();
  });

  await t.test("ordinary files whose names only mention a protected folder are allowed", () => {
    resetFixture();
    commitPaths("docs/secrets.md", "src/credentials.go");
    allows();
  });

  // Subtests of one test run one at a time, in the order they are declared, so each has the fixture to itself.
  await Promise.all(
    FORBIDDEN.map((name) =>
      t.test(`${name} committed, nothing staged, is refused`, () => {
        resetFixture();
        commitPaths(name);
        refuses(name);
      })
    )
  );

  await t.test("a forced add before its commit is refused", () => {
    resetFixture();
    stage(".env");
    refuses(".env");
  });

  await t.test("a forced add of the local resource policy before its commit is refused", () => {
    resetFixture();
    stage("hippo.local.json");
    refuses("hippo.local.json");
  });

  await t.test("a staged removal of a tracked forbidden path is allowed", () => {
    resetFixture();
    commitPaths(".env");
    git(primary, ["rm", "-q", "--cached", ".env"]);
    allows();
  });

  // A partial commit hands its hook another index.
  await t.test("the index that Git names is the one judged", () => {
    resetFixture();
    const other = path.join(work, "other-index");
    copyFileSync(path.join(primary, ".git", "index"), other);
    put([".env"]);
    git(primary, ["add", "-f", ".env"], { GIT_INDEX_FILE: other });
    allows();
    refuses(".env", { GIT_INDEX_FILE: other });
  });

  await t.test("a hook environment that names the Git directory is judged the same", () => {
    resetFixture();
    stage(".env");
    refuses(".env", { GIT_DIR: path.join(primary, ".git"), GIT_WORK_TREE: primary });
  });

  await t.test("a linked worktree is judged", () => {
    resetFixture();
    commitPaths(".env");
    git(primary, ["worktree", "add", "-q", linked, "-b", "linked"]);
    cpSync(template, linked, { recursive: true });
    refuses(".env", {}, linked);
  });

  await t.test("an unreadable index does not pass", () => {
    resetFixture();
    writeFileSync(path.join(primary, ".git", "index"), "not an index\n");
    assert.equal(runGuard().status, STATUS_UNREADABLE_INDEX);
  });

  // A stand-in for the program the guard waits on stands in for what can happen during the check.
  await t.test("HUP, INT, or TERM during the check ends the run with its status and no scratch left", () => {
    resetFixture();
    commitPaths(".pi/agents/a.md");
    const scratch = mkdtempSync(path.join(work, "tmp-"));
    const shim = standIn("go", 'kill -s "$SHIM_SIGNAL" "$PPID"\n');
    for (const [signal, expected] of SIGNALS) {
      const { output, status } = runGuard({ PATH: shim, SHIM_SIGNAL: String(signal), TMPDIR: scratch });
      assert.equal(status, expected, `${signal} during the check: ${output}`);
      assert.deepEqual(readdirSync(scratch), []);
    }
  });

  await t.test("a check that judged no file of a non-empty index fails and says so", () => {
    resetFixture();
    const empty = path.join(work, "empty-index");
    git(primary, ["read-tree", "--empty"], { GIT_INDEX_FILE: empty });
    const real = execFileSync("sh", ["-c", "command -v git"], { encoding: "utf8", env: ENVIRONMENT }).trim();
    const shim = standIn(
      "git",
      `if [ "$*" = "rev-parse --git-path index" ]; then printf '%s\\n' "${empty}"; else exec "${real}" "$@"; fi\n`
    );
    const { output, status } = runGuard({ PATH: shim });
    assert.equal(status, 1, output);
    assert.ok(output.includes("judged no file"), output);
  });
});

await test("the entry judges the repository that holds it, and an index it cannot read does not pass", (t) => {
  const directory = mkdtempSync(path.join(os.tmpdir(), "tracked-paths-entry-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  const index = path.join(directory, "index");
  writeFileSync(index, "not an index\n");
  const { status } = spawnSync(process.execPath, [path.join(import.meta.dirname, "check-tracked-paths.mjs")], {
    env: { ...ENVIRONMENT, GIT_INDEX_FILE: index, TMPDIR: directory },
  });
  assert.equal(status, STATUS_UNREADABLE_INDEX);
  assert.deepEqual(readdirSync(directory), ["index"]);
});
