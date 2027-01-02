// Tests for the steps of the tracked-path guard, with stand-ins for git and go. The guard's judgement of real indexes is
// tested through the entry, in ../check-tracked-paths.test.mjs.
import assert from "node:assert/strict";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { checkTrackedPaths } from "./check-tracked-paths.mjs";
import { FakeSignals } from "./signal-source.test-support.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_STEP = 3;
const STATUS_GO = 4;
const STATUS_NOT_FOUND = 127;
const STATUS_HANGUP = 129;

// The stand-in git records the environment of the guard's own commands, and fails at the step that FAIL_AT names.
const GIT = `#!/bin/sh
case "$*" in
"rev-parse --git-path index") step=index ;;
"ls-files") step=tracked ;;
"rev-parse --local-env-vars") step=variables ;;
"ls-files -z"*) step=list ;;
"update-index"*) step=update ;;
*) step=init ;;
esac
printf '%s GIT_DIR=%s GIT_INDEX_FILE=%s\\n' "$step" "\${GIT_DIR-unset}" "\${GIT_INDEX_FILE-unset}" >>"$LOG"
if [ "$step" = "$FAIL_AT" ]; then echo "stand-in git failed" >&2; exit 3; fi
case "$step" in
index) printf '%s\\n' index ;;
tracked) printf '%s' "$TRACKED" ;;
variables) printf '%s\\n' GIT_DIR GIT_INDEX_FILE ;;
list) printf 'a/.env.example' ;;
update) cat >>"$LOG" ;;
*) ;;
esac
`;
const GO = `#!/bin/sh
printf 'go %s GIT_DIR=%s GIT_WORK_TREE=%s GIT_INDEX_FILE=%s\\n' "$*" "$GIT_DIR" "$GIT_WORK_TREE" "$GIT_INDEX_FILE" >>"$LOG"
echo "on stderr" >&2
printf '%s\\n\\n' "$REPORT"
exit "\${GO_STATUS:-0}"
`;

/**
 * @typedef {object} Sandbox
 * @property {() => string} log - What the stand-ins recorded.
 * @property {string} root - The repository root.
 * @property {() => Promise<number>} run - One run of the guard.
 * @property {string} temporary - The TMPDIR of the run.
 * @property {{ stderr: string, stdout: string }} written - What the guard wrote.
 */

/**
 * @param {import("node:test").TestContext} t - The test that owns the sandbox.
 * @param {NodeJS.ProcessEnv} [extra] - The case's settings of the stand-ins.
 * @param {{ go?: boolean, index?: boolean, signals?: FakeSignals }} [options] - What the sandbox holds.
 * @returns {Sandbox} The sandbox.
 */
function sandbox(t, extra = {}, { go = true, index = true, signals = new FakeSignals() } = {}) {
  const root = mkdtempSync(path.join(os.tmpdir(), "tracked-paths-steps-"));
  t.after(() => rmSync(root, { force: true, recursive: true }));
  const bin = path.join(root, "bin");
  const temporary = path.join(root, "tmp");
  mkdirSync(bin);
  mkdirSync(temporary);
  for (const [name, script] of [["git", GIT], ...(go ? [["go", GO]] : [])]) {
    writeFileSync(path.join(bin, String(name)), String(script));
    chmodSync(path.join(bin, String(name)), MODE_EXECUTABLE);
  }
  // The stand-ins need only the shell's own programs, and PATH must not offer a real go.
  for (const name of ["cat"]) {
    writeFileSync(path.join(bin, name), '#!/bin/sh\nexec /bin/cat "$@"\n');
    chmodSync(path.join(bin, name), MODE_EXECUTABLE);
  }
  if (index) {
    writeFileSync(path.join(root, "index"), "index");
  }
  const log = path.join(root, "log");
  writeFileSync(log, "");
  const written = { stderr: "", stdout: "" };
  const env = { LOG: log, PATH: bin, REPORT: "checked 2 files", TMPDIR: temporary, TRACKED: "a\n", ...extra };
  const run = () =>
    checkTrackedPaths({
      env,
      root,
      signals,
      stderr: { write: (text) => (written.stderr += String(text)) },
      stdout: { write: (text) => (written.stdout += String(text)) },
    });
  return { log: () => readFileSync(log, "utf8"), root, run, temporary, written };
}

await test("the guard judges a copy of the index beside an empty Git directory", async (t) => {
  const fixture = sandbox(t);
  assert.equal(await fixture.run(), 0, fixture.written.stderr);
  assert.equal(fixture.written.stdout, "on stderr\nchecked 2 files\n");
  const log = fixture.log();
  assert.match(log, /^index GIT_DIR=unset GIT_INDEX_FILE=unset$/mu);
  assert.match(log, /^update GIT_DIR=unset GIT_INDEX_FILE=.*\/tracked-paths\.[^/]*\/index$/mu);
  assert.match(log, /a\/\.env\.example/u);
  assert.match(log, /^go run \.\/cmd\/rhino env validate GIT_DIR=.*\/empty\/\.git GIT_WORK_TREE=/mu);
  assert.deepEqual(readdirSync(fixture.temporary), []);
});

await test("a failing step ends the run with its status and no scratch left", async (t) => {
  await Promise.all(
    ["index", "tracked", "variables", "list", "update", "init"].map(async (step) => {
      const fixture = sandbox(t, { FAIL_AT: step });
      assert.equal(await fixture.run(), STATUS_STEP, step);
      assert.equal(fixture.written.stderr, "stand-in git failed\n", step);
      assert.deepEqual(readdirSync(fixture.temporary), []);
    })
  );
});

await test("an index that cannot be copied, or a scratch directory that cannot be made, ends the run", async (t) => {
  const fixture = sandbox(t, {}, { index: false });
  assert.equal(await fixture.run(), 1);
  assert.match(fixture.written.stderr, /^tracked-paths: .*ENOENT.*copyfile.*\n$/u);
  assert.deepEqual(readdirSync(fixture.temporary), []);
  const nowhere = sandbox(t, { TMPDIR: "/dev/null/nowhere" });
  assert.equal(await nowhere.run(), 1);
  assert.match(nowhere.written.stderr, /^tracked-paths: .*mkdtemp.*\n$/u);
});

await test("without TMPDIR the scratch directory is made under /tmp", async (t) => {
  const unset = sandbox(t, { TMPDIR: undefined });
  assert.equal(await unset.run(), 0, unset.written.stderr);
  const fixture = sandbox(t, { TMPDIR: "" });
  assert.equal(await fixture.run(), 0, fixture.written.stderr);
  assert.match(fixture.log(), /^update GIT_DIR=unset GIT_INDEX_FILE=\/tmp\/tracked-paths\.[^/]*\/index$/mu);
});

await test("the guard's report and status are RHINO's", async (t) => {
  const fixture = sandbox(t, { GO_STATUS: "4", REPORT: "one finding" });
  assert.equal(await fixture.run(), STATUS_GO);
  assert.equal(fixture.written.stdout, "on stderr\none finding\n");
});

await test("a missing go is 127", async (t) => {
  const fixture = sandbox(t, {}, { go: false });
  assert.equal(await fixture.run(), STATUS_NOT_FOUND);
  assert.match(fixture.written.stdout, /go: command not found\n$/u);
});

await test("a pass that judged no file of a non-empty index fails, and an empty index passes", async (t) => {
  const judged = sandbox(t, { REPORT: "checked 0 files" });
  assert.equal(await judged.run(), 1);
  assert.equal(judged.written.stderr, "[tracked-paths] the guard judged no file of a non-empty index\n");
  const empty = sandbox(t, { REPORT: "checked 0 files", TRACKED: "" });
  assert.equal(await empty.run(), 0);
});

await test("a signal outweighs the step it arrived in, and no later step runs", async (t) => {
  const signals = new FakeSignals();
  const fixture = sandbox(t, {}, { signals });
  const running = fixture.run();
  signals.emit("SIGHUP");
  assert.equal(await running, STATUS_HANGUP);
  assert.doesNotMatch(fixture.log(), /^tracked/mu);
  assert.deepEqual(readdirSync(fixture.temporary), []);
  assert.equal(signals.count("SIGHUP"), 0);
});
