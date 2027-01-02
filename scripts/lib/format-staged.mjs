// Formats only the paths the gate selected from the index or an immutable review range. The entry is
// scripts/format-staged.mjs.
import { spawnSync } from "node:child_process";
import { lstatSync } from "node:fs";
import path from "node:path";
import { exitStatus } from "./exit-status.mjs";

// These manifests are byte-for-byte output of `harness adapters generate`. Reformatting them would make a generated
// adapter stale immediately.
const GENERATED = new Set([".claude/skills/catalog.json", ".claude/skills/provenance.json"]);
const FORMATTED = /\.(?:md|json|yml|yaml|js|mjs|cjs|ts|tsx|jsx)$/u;

/**
 * A selected path can be a deletion. It has no working-tree bytes to format, and asking the formatter to read it turns a
 * valid removal into a false pre-commit failure.
 * @param {string} file - The path.
 * @returns {boolean} Whether a file or a link stands at it.
 */
function present(file) {
  try {
    lstatSync(file);
    return true;
  } catch {
    return false;
  }
}

/**
 * @param {object} options - The run's inputs and outputs.
 * @param {readonly string[]} options.paths - The selected paths.
 * @param {NodeJS.ProcessEnv} options.env - The environment whose PATH holds oxfmt.
 * @param {{ write: (text: string) => unknown }} options.stderr - Where a formatter that cannot start is named.
 * @param {string} [options.cwd] - The directory the paths are relative to; the working directory when omitted.
 * @param {import("node:child_process").StdioOptions} [options.stdio] - The formatter's streams.
 * @returns {number} The status of the first formatting that failed, or 0.
 */
export function formatStaged({ paths, env, stderr, cwd = process.cwd(), stdio = "inherit" }) {
  for (const file of paths) {
    if (GENERATED.has(file) || !FORMATTED.test(file) || !present(path.resolve(cwd, file))) {
      continue;
    }
    // Paths under the .oxfmtrc.json ignorePatterns are skipped by oxfmt itself, so the generated adapter bytes, the
    // byte-identical fixtures, and the lock file stay untouched. A staged path the ignore list names is a valid change,
    // so the formatter must not fail the commit for it.
    const result = spawnSync("oxfmt", ["--write", "--no-error-on-unmatched-pattern", file], { cwd, env, stdio });
    const status = exitStatus("oxfmt", result, stderr);
    if (status !== 0) {
      return status;
    }
  }
  return 0;
}
