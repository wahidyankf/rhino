// Tests for the statuses that a shell would report for a child run with spawnSync.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { test } from "node:test";
import { exitStatus, signalStatus } from "./exit-status.mjs";

const STATUS_OWN = 3;
const STATUS_NOT_RUNNABLE = 126;
const STATUS_NOT_FOUND = 127;
const STATUS_HANGUP = 129;
const STATUS_INTERRUPT = 130;
const STATUS_TERMINATE = 143;

/**
 * @param {string} command - The command to run.
 * @param {readonly string[]} args - Its arguments.
 * @returns {{ status: number, stderr: string }} The status a shell would report and what was written about it.
 */
function run(command, args) {
  let written = "";
  const status = exitStatus(command, spawnSync(command, args, { stdio: "ignore" }), {
    write: (text) => (written += text),
  });
  return { status, stderr: written };
}

await test("a child's own status is reported as it is", () => {
  assert.deepEqual(run("/bin/sh", ["-c", "exit 3"]), { status: STATUS_OWN, stderr: "" });
});

await test("a child that a signal ended reports 128 plus the signal number", () => {
  assert.deepEqual(run("/bin/sh", ["-c", "kill -s TERM $$"]), { status: STATUS_TERMINATE, stderr: "" });
  assert.equal(signalStatus("SIGHUP"), STATUS_HANGUP);
  assert.equal(signalStatus("SIGINT"), STATUS_INTERRUPT);
});

await test("a missing command is 127 and a file that cannot run is 126", () => {
  assert.deepEqual(run("no-such-command-here", []), {
    status: STATUS_NOT_FOUND,
    stderr: "no-such-command-here: command not found\n",
  });
  const blocked = run("/dev/null", []);
  assert.equal(blocked.status, STATUS_NOT_RUNNABLE);
  assert.match(blocked.stderr, /^\/dev\/null: .+\n$/u);
});
