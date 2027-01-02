// The shell-lint gate: the pinned ShellCheck with every optional check enabled and style severity, over the one shell
// file list. Every finding fails the gate, notes and style suggestions included, so nothing stays below a threshold. The
// entry is scripts/shell-lint.mjs.
import { listShellFiles } from "./shell-file-list.mjs";

const STRICT = ["--enable=all", "--severity=style", "--format=gcc", "--"];

/** @typedef {import("./child-process.mjs").Outcome} Outcome */

/**
 * @param {object} options - The run's inputs and outputs.
 * @param {string} options.root - The repository root.
 * @param {NodeJS.ProcessEnv} options.env - The environment of the list program.
 * @param {{ write: (text: string) => unknown }} options.stderr - Where the list program's errors go.
 * @param {(args: readonly string[]) => Promise<Outcome>} options.analyse - Runs the pinned analyser.
 * @returns {Promise<Outcome>} How the gate ended.
 */
export async function runShellLint({ root, env, stderr, analyse }) {
  const { files, status } = listShellFiles({ env, root, stderr });
  return status === 0 ? analyse([...STRICT, ...files]) : { signal: null, status };
}
