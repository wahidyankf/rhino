// Reads the one list of shell files that the formatter and the analyser share, from scripts/shell-files.sh. A list that
// cannot be produced stops the gate instead of checking an empty or partial list and passing.
import { spawnSync } from "node:child_process";
import { exitStatus } from "./exit-status.mjs";

const PROGRAM = "./scripts/shell-files.sh";

/**
 * @param {object} options - The run's inputs and outputs.
 * @param {string} options.root - The repository root.
 * @param {NodeJS.ProcessEnv} options.env - The environment of the list program.
 * @param {{ write: (text: string) => unknown }} options.stderr - Where its errors go.
 * @returns {{ files: string[], status: number }} One name per line, and the status of the list program.
 */
export function listShellFiles({ root, env, stderr }) {
  const result = spawnSync(PROGRAM, [], { cwd: root, encoding: "utf8", env, stdio: ["inherit", "pipe", "pipe"] });
  // A program that did not start has no streams.
  if (result.error === undefined) {
    stderr.write(result.stderr);
  }
  const status = exitStatus(PROGRAM, result, stderr);
  return { files: status === 0 ? result.stdout.replace(/\n+$/u, "").split("\n") : [], status };
}
