// The format-check gate: refuses unformatted shell and unformatted Markdown, JSON, YAML, and JavaScript, without
// rewriting the worktree. Go formatting is checked by the quick gate. Shell files come from the one list the shell-lint
// gate analyses, so the formatter and the analyser cannot drift apart, and generated Husky shims are never treated as
// repository-owned source. The entry is scripts/format-check.mjs.
import { spawnSync } from "node:child_process";
import { exitStatus } from "./exit-status.mjs";
import { listShellFiles } from "./shell-file-list.mjs";

/**
 * @param {object} options - The run's inputs and outputs.
 * @param {string} options.root - The repository root, where both formatters run.
 * @param {NodeJS.ProcessEnv} options.env - The environment whose PATH holds go and pnpm.
 * @param {{ write: (text: string) => unknown }} options.stderr - Where a step that cannot start is named.
 * @param {import("node:child_process").StdioOptions} [options.stdio] - The formatters' streams.
 * @returns {number} The status of the first step that failed, or 0.
 */
export function runFormatCheck({ root, env, stderr, stdio = "inherit" }) {
  const list = listShellFiles({ env, root, stderr });
  if (list.status !== 0) {
    return list.status;
  }
  /** @type {readonly [string, string[]][]} */
  const formatters = [
    ["go", ["tool", "shfmt", "-d", "--", ...list.files]],
    ["pnpm", ["exec", "oxfmt", "--check", "."]],
  ];
  for (const [program, args] of formatters) {
    const status = exitStatus(program, spawnSync(program, args, { cwd: root, env, stdio }), stderr);
    if (status !== 0) {
      return status;
    }
  }
  return 0;
}
