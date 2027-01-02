// Runs one child process without blocking, so that a HUP, INT, or TERM that arrives while it runs is recorded and the
// caller can clean up before it ends, as a shell's trap does.
import { spawn } from "node:child_process";
import { signalStatus, startFailure } from "./exit-status.mjs";

/** @type {readonly NodeJS.Signals[]} */
const TRAPPED = ["SIGHUP", "SIGINT", "SIGTERM"];

/** @typedef {{ signal: NodeJS.Signals | null, status: number }} Outcome */
/** @typedef {Outcome & { failure: string | null, stdout: Buffer }} ChildResult */
/** @typedef {{ write: (chunk: string | Buffer) => unknown }} Output */
/**
 * @typedef {object} Traps
 * @property {() => NodeJS.Signals | null} received - The first signal, if one arrived.
 * @property {(child: { kill: (signal: NodeJS.Signals) => boolean }) => void} forwardTo - Sends a child later signals.
 * @property {() => void} release - Stops hearing the signals.
 */
/**
 * @typedef {object} SignalSource - What emits the signals, as the process does.
 * @property {(signal: NodeJS.Signals, listener: (signal: NodeJS.Signals) => void) => unknown} on
 * @property {(signal: NodeJS.Signals, listener: (signal: NodeJS.Signals) => void) => unknown} removeListener
 */

/**
 * Keeps the first HUP, INT, or TERM instead of dying on it, until released.
 * @param {SignalSource} [source] - The emitter of the signals; this process when omitted.
 * @returns {Traps} The trap over those signals.
 */
export function trapSignals(source = process) {
  /** @type {NodeJS.Signals | null} */
  let received = null;
  /** @type {Set<{ kill: (signal: NodeJS.Signals) => boolean }>} */
  const children = new Set();
  /** @param {NodeJS.Signals} signal - The signal that arrived. */
  const onSignal = (signal) => {
    received ??= signal;
    for (const child of children) {
      child.kill(signal);
    }
  };
  for (const signal of TRAPPED) {
    source.on(signal, onSignal);
  }
  return {
    /** @param {{ kill: (signal: NodeJS.Signals) => boolean }} child - A child that gets each later signal. */
    forwardTo(child) {
      children.add(child);
    },
    received: () => received,
    release() {
      for (const signal of TRAPPED) {
        source.removeListener(signal, onSignal);
      }
    },
  };
}

/**
 * Runs a program. Captured standard error is passed to the given stream and captured standard output is returned.
 * @param {string} command - The program.
 * @param {readonly string[]} args - Its arguments.
 * @param {object} options - How it runs.
 * @param {Output} options.stderr - Where captured standard error and a failure to start go.
 * @param {string} [options.cwd] - Its working directory.
 * @param {NodeJS.ProcessEnv} [options.env] - Its environment.
 * @param {string | Buffer} [options.input] - What it reads; the caller's own standard input when omitted.
 * @param {import("node:child_process").StdioOptions} [options.stdio] - Streams, when they are not captured.
 * @param {(child: import("node:child_process").ChildProcess) => void} [options.onStart] - Told of the running child.
 * @param {boolean} [options.quietStart] - Leaves a failure to start to a caller that reports it in its own words.
 * @returns {Promise<ChildResult>} How it ended, as a shell reports it.
 */
export function runChild(command, args, { cwd, env, input, onStart, quietStart = false, stderr, stdio }) {
  const child = spawn(command, args, {
    cwd,
    env,
    stdio: stdio ?? [input === undefined ? "inherit" : "pipe", "pipe", "pipe"],
  });
  /** @type {Buffer[]} */
  const chunks = [];
  /** @type {Error | null} */
  let failed = null;
  /**
   * @param {Buffer} chunk - Captured standard output.
   * @returns {void} Nothing; the chunk is kept.
   */
  const keep = (chunk) => {
    chunks.push(chunk);
  };
  /**
   * @param {Buffer} chunk - Captured standard error.
   * @returns {void} Nothing; the chunk is passed on.
   */
  const forward = (chunk) => {
    stderr.write(chunk);
  };
  child.stdout?.on("data", keep);
  child.stderr?.on("data", forward);
  child.on("error", (error) => {
    failed = error;
  });
  child.stdin?.on("error", () => {
    // A child that ends without reading its input reports through its status, as in a shell pipeline.
  });
  child.stdin?.end(input);
  onStart?.(child);
  return new Promise((resolve) => {
    /**
     * @param {number | null} code - The child's own status.
     * @param {NodeJS.Signals | null} signal - The signal that ended it.
     */
    const onClose = (code, signal) => {
      let failure = null;
      let status = signal === null ? Number(code) : signalStatus(signal);
      if (failed !== null) {
        failure = String(Reflect.get(failed, "code"));
        status = startFailure(command, failed, quietStart ? { write: () => true } : stderr);
      }
      // A signal delivered while the child ran is handled before the caller goes on.
      setImmediate(() => resolve({ failure, signal, status, stdout: Buffer.concat(chunks) }));
    };
    child.on("close", onClose);
  });
}

/**
 * Ends this process the way a finished piece of work ended: with its status, and by its signal when one ended it.
 * @param {Outcome} outcome - How the work ended.
 * @param {{ exitCode?: string | number | null, kill: (pid: number, signal: NodeJS.Signals) => unknown, pid: number }}
 *   [target] - The process; this one when omitted.
 */
export function endLike(outcome, target = process) {
  target.exitCode = outcome.status;
  if (outcome.signal !== null) {
    target.kill(target.pid, outcome.signal);
  }
}
