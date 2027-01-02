// Tests for the integration target's steps, with stand-in unshare and go programs that are alone on PATH.
import assert from "node:assert/strict";
import { chmodSync, existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";
import { FakeSignals } from "./signal-source.test-support.mjs";
import { runTestIntegration } from "./test-integration.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_SUITES_FAILED = 1;
const STATUS_NOT_FOUND = 127;
const POLL_MILLISECONDS = 10;
const ARGUMENTS = "test -race -count=1 -tags integration ./cmd/... ./internal/... ./scripts/... ./tests/bdd/...";
const ALLOWED = "network denial: integration suites run under: unshare -rn\n";
const WITHOUT = "network denial: integration suites run without it\n";

/** @returns {{ text: string, write: (chunk: unknown) => void }} A stream that keeps what is written. */
function sink() {
  return {
    text: "",
    write(chunk) {
      this.text += String(chunk);
    },
  };
}

// A go that records its arguments and working directory, and an unshare that records, then runs what follows -rn.
const GO = String.raw`printf "go %s in %s\n" "$*" "$PWD" >>"$LOG"`;
const UNSHARE = [String.raw`printf "unshare %s\n" "$*" >>"$LOG"`, "shift", '[ "$1" = true ] || exec "$@"'].join("\n");

/**
 * @param {import("node:test").TestContext} t - The test that owns the directory.
 * @param {Record<string, string>} programs - The shell body of each stand-in program.
 * @returns {{ directory: string, log: () => string[] }} The directory on PATH, and what the programs recorded.
 */
function standIns(t, programs) {
  const directory = mkdtempSync(path.join(os.tmpdir(), "rhino-test-integration-"));
  t.after(() => rmSync(directory, { force: true, recursive: true }));
  for (const [name, body] of Object.entries(programs)) {
    const file = path.join(directory, name);
    writeFileSync(file, `#!/bin/sh\n${body}\n`);
    chmodSync(file, MODE_EXECUTABLE);
  }
  const record = path.join(directory, "record");
  return {
    directory,
    log: () => (existsSync(record) ? readFileSync(record, "utf8").split("\n").filter(Boolean) : []),
  };
}

/**
 * @param {string} directory - The directory of the stand-ins, which is also the repository root.
 * @param {object} [options] - What differs from a plain run.
 * @param {NodeJS.ProcessEnv} [options.env] - More of the environment.
 * @param {import("./child-process.mjs").SignalSource} [options.signals] - The emitter of the signals.
 * @returns {Promise<{ outcome: import("./child-process.mjs").Outcome, stderr: string, stdout: string }>} The run.
 */
async function run(directory, { env = {}, signals = new FakeSignals() } = {}) {
  const stdout = sink();
  const stderr = sink();
  const outcome = await runTestIntegration({
    env: { LOG: path.join(directory, "record"), PATH: directory, ...env },
    root: directory,
    signals,
    stderr,
    stdout,
  });
  return { outcome, stderr: stderr.text, stdout: stdout.text };
}

/** @param {string} file - A file that a stand-in makes once it runs. */
async function appears(file) {
  if (!existsSync(file)) {
    await sleep(POLL_MILLISECONDS);
    await appears(file);
  }
}

await test("a host that allows the namespace runs every suite inside it", async (t) => {
  const stand = standIns(t, { go: GO, unshare: UNSHARE });
  const { outcome, stderr, stdout } = await run(stand.directory);
  assert.deepEqual({ outcome, stderr }, { outcome: { signal: null, status: 0 }, stderr: "" });
  assert.equal(stdout, `${ALLOWED}+ unshare -rn go ${ARGUMENTS}\n`);
  assert.deepEqual(stand.log(), [
    "unshare -rn true",
    `unshare -rn go ${ARGUMENTS}`,
    `go ${ARGUMENTS} in ${stand.directory}`,
  ]);
});

await test("a host that refuses the namespace says why, runs without it, and gives the status of go", async (t) => {
  const stand = standIns(t, {
    go: `${GO}\nexit 1`,
    unshare: 'echo "unshare: unshare failed: Operation not permitted" >&2\nexit 1',
  });
  const { outcome, stderr, stdout } = await run(stand.directory);
  assert.deepEqual(outcome, { signal: null, status: STATUS_SUITES_FAILED });
  assert.equal(
    stderr,
    `network denial: unavailable here, unshare -rn refused: unshare: unshare failed: Operation not permitted\n${WITHOUT}`
  );
  assert.equal(stdout, `+ go ${ARGUMENTS}\n`);
  assert.deepEqual(stand.log(), [`go ${ARGUMENTS} in ${stand.directory}`]);
});

await test("a host with no unshare says so and runs without it", async (t) => {
  const stand = standIns(t, { go: GO });
  const { outcome, stderr } = await run(stand.directory);
  assert.deepEqual(outcome, { signal: null, status: 0 });
  assert.equal(stderr, `network denial: unavailable here, unshare -rn refused: unshare: command not found\n${WITHOUT}`);
  assert.deepEqual(stand.log(), [`go ${ARGUMENTS} in ${stand.directory}`]);
});

await test("a host with no go ends with the status a shell gives a missing command", async (t) => {
  const stand = standIns(t, { unshare: "exit 1" });
  const { outcome, stderr } = await run(stand.directory);
  assert.deepEqual(outcome, { signal: null, status: STATUS_NOT_FOUND });
  assert.match(stderr, /\ngo: command not found\n$/u);
});

await test("no Git variable of the caller reaches the suites, and the rest of the environment does", async (t) => {
  const names = [
    "GIT_DIR",
    "GIT_WORK_TREE",
    "GIT_INDEX_FILE",
    "GIT_OBJECT_DIRECTORY",
    "GIT_ALTERNATE_OBJECT_DIRECTORIES",
    "GIT_COMMON_DIR",
    "GIT_NAMESPACE",
    "GIT_PREFIX",
  ];
  const stand = standIns(t, { go: '/usr/bin/env >>"$LOG"' });
  await run(stand.directory, { env: { ...Object.fromEntries(names.map((name) => [name, "x"])), KEPT: "yes" } });
  const seen = new Set(stand.log().map((line) => line.split("=")[0]));
  assert.deepEqual(
    names.filter((name) => seen.has(name)),
    []
  );
  assert.ok(stand.log().includes("KEPT=yes"));
});

await test("a signal during the probe stops the run before any suite", async (t) => {
  const stand = standIns(t, { go: GO, unshare: ': >"$LOG.probing"\nexec /bin/sleep 30' });
  const signals = new FakeSignals();
  const running = run(stand.directory, { signals });
  await appears(path.join(stand.directory, "record.probing"));
  signals.emit("SIGINT");
  const { outcome, stderr, stdout } = await running;
  assert.deepEqual(outcome, { signal: "SIGINT", status: 130 });
  assert.deepEqual({ log: stand.log(), stderr, stdout }, { log: [], stderr: "", stdout: "" });
  assert.equal(signals.listeners.size, 0);
});

await test("a signal during the suites is passed to them and ends the run by that signal", async (t) => {
  const stand = standIns(t, { go: ': >"$LOG.running"\nexec /bin/sleep 30' });
  const signals = new FakeSignals();
  const running = run(stand.directory, { signals });
  await appears(path.join(stand.directory, "record.running"));
  signals.emit("SIGTERM");
  const { outcome } = await running;
  assert.deepEqual(outcome, { signal: "SIGTERM", status: 143 });
  assert.equal(signals.listeners.size, 0);
});

await test("suites that a signal ended report that signal", async (t) => {
  const stand = standIns(t, { go: "kill -s HUP $$" });
  const { outcome } = await run(stand.directory);
  assert.deepEqual(outcome, { signal: "SIGHUP", status: 129 });
});
