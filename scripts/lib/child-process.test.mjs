// Tests for the child runner and the signal trap that the guard and the ShellCheck wrapper share.
import assert from "node:assert/strict";
import { test } from "node:test";
import { endLike, runChild, trapSignals } from "./child-process.mjs";
import { FakeSignals } from "./signal-source.test-support.mjs";

const STATUS_OWN = 3;
const STATUS_NOT_FOUND = 127;
const STATUS_TERMINATE = 143;
const OWN_PID = 4242;

/** @returns {{ text: string, write: (chunk: unknown) => void }} A stream that keeps what is written. */
function sink() {
  return {
    text: "",
    write(chunk) {
      this.text += String(chunk);
    },
  };
}

await test("runChild returns the status and stdout, and forwards stderr", async () => {
  const stderr = sink();
  const result = await runChild("/bin/sh", ["-c", "printf out; printf err >&2; exit 3"], { stderr });
  assert.deepEqual(
    { signal: result.signal, status: result.status, stderr: stderr.text, stdout: String(result.stdout) },
    { signal: null, status: STATUS_OWN, stderr: "err", stdout: "out" }
  );
});

await test("runChild writes its input to the child", async () => {
  const result = await runChild("/bin/sh", ["-c", "cat"], { input: "given", stderr: sink() });
  assert.equal(String(result.stdout), "given");
});

await test("a child that ends without reading its input reports through its status", async () => {
  // More than a pipe holds, so writing it fails once the child has gone.
  const input = "x".repeat("0123456789".length ** "0123456".length);
  const result = await runChild("/bin/sh", ["-c", "exit 3"], { input, stderr: sink() });
  assert.equal(result.status, STATUS_OWN);
});

await test("runChild tells of the running child", async () => {
  /** @type {(number | undefined)[]} */
  const started = [];
  await runChild("/bin/sh", ["-c", "exit 0"], { onStart: (child) => started.push(child.pid), stderr: sink() });
  assert.equal(started.length, 1);
});

await test("runChild gives inherited and redirected streams no capture", async () => {
  const result = await runChild("/bin/sh", ["-c", "exit 0"], { stderr: sink(), stdio: "ignore" });
  assert.deepEqual({ status: result.status, stdout: String(result.stdout) }, { status: 0, stdout: "" });
});

await test("runChild reports a signalled child and a missing command as a shell does", async () => {
  const signalled = await runChild("/bin/sh", ["-c", "kill -s TERM $$"], { stderr: sink() });
  assert.deepEqual(
    { signal: signalled.signal, status: signalled.status },
    { signal: "SIGTERM", status: STATUS_TERMINATE }
  );
  const stderr = sink();
  const missing = await runChild("no-such-command-here", [], { stderr });
  assert.deepEqual(
    { code: missing.failure, status: missing.status, stderr: stderr.text },
    { code: "ENOENT", status: STATUS_NOT_FOUND, stderr: "no-such-command-here: command not found\n" }
  );
  const quiet = sink();
  const silent = await runChild("no-such-command-here", [], { quietStart: true, stderr: quiet });
  assert.deepEqual({ status: silent.status, stderr: quiet.text }, { status: STATUS_NOT_FOUND, stderr: "" });
});

await test("the trap keeps the first signal, forwards each one, and releases the handlers", () => {
  const source = new FakeSignals();
  const traps = trapSignals(source);
  /** @type {string[]} */
  const forwarded = [];
  traps.forwardTo({ kill: (signal) => forwarded.push(signal) > 0 });
  assert.equal(traps.received(), null);
  source.emit("SIGINT");
  source.emit("SIGTERM");
  assert.equal(traps.received(), "SIGINT");
  assert.deepEqual(forwarded, ["SIGINT", "SIGTERM"]);
  traps.release();
  source.emit("SIGHUP");
  assert.deepEqual(forwarded, ["SIGINT", "SIGTERM"]);
  assert.equal(source.listeners.size, 0);
});

await test("a signal that arrives while a child runs is recorded by the time the run returns", async (t) => {
  const traps = trapSignals();
  t.after(() => traps.release());
  await runChild("/bin/sh", ["-c", 'kill -s HUP "$PPID"'], { stderr: sink() });
  assert.equal(traps.received(), "SIGHUP");
});

await test("endLike sets the exit status, and raises the signal that ended the work", () => {
  /** @type {unknown[][]} */
  const killed = [];
  /**
   * @param {number} pid - The process.
   * @param {string} signal - The signal.
   * @returns {boolean} That the signal was sent.
   */
  const kill = (pid, signal) => killed.push([pid, signal]) > 0;
  const target = { exitCode: 0, kill, pid: OWN_PID };
  endLike({ signal: null, status: STATUS_OWN }, target);
  assert.deepEqual({ exitCode: target.exitCode, killed }, { exitCode: STATUS_OWN, killed: [] });
  endLike({ signal: "SIGTERM", status: STATUS_TERMINATE }, target);
  assert.deepEqual(
    { exitCode: target.exitCode, killed },
    { exitCode: STATUS_TERMINATE, killed: [[OWN_PID, "SIGTERM"]] }
  );
});
