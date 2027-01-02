// The status that a shell reports for a child run with spawnSync: its own exit code, 128 plus the signal number when a
// signal ended it, 127 when the command is missing, and 126 when it cannot be run.
import os from "node:os";

const SIGNAL_OFFSET = 128;
const STATUS_NOT_RUNNABLE = 126;
const STATUS_NOT_FOUND = 127;

/** @typedef {{ write: (text: string) => unknown }} Output */

/**
 * @param {NodeJS.Signals} signal - The signal that ended a process.
 * @returns {number} The status a shell reports for it.
 */
export function signalStatus(signal) {
  return SIGNAL_OFFSET + os.constants.signals[signal];
}

/**
 * @param {string} command - The command that could not start.
 * @param {Error} error - Why it could not start.
 * @param {Output} stderr - Where the reason goes.
 * @returns {number} The status a shell reports for it.
 */
export function startFailure(command, error, stderr) {
  const missing = Reflect.get(error, "code") === "ENOENT";
  stderr.write(`${command}: ${missing ? "command not found" : error.message}\n`);
  return missing ? STATUS_NOT_FOUND : STATUS_NOT_RUNNABLE;
}

/**
 * @param {string} command - The command that ran.
 * @param {{ error?: Error, signal: NodeJS.Signals | null, status: number | null }} result - What spawnSync returned.
 * @param {Output} stderr - Where the reason goes when the command did not start.
 * @returns {number} The status a shell reports for the run.
 */
export function exitStatus(command, result, stderr) {
  if (result.error !== undefined) {
    return startFailure(command, result.error, stderr);
  }
  return result.signal === null ? Number(result.status) : signalStatus(result.signal);
}
