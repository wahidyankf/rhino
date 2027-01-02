#!/usr/bin/env node
// The shell-lint gate over the repository that holds this script. The logic is in lib/shell-lint.mjs, and every analysis
// goes through the pinned wrapper in lib/shellcheck.mjs.
import path from "node:path";
import { endLike } from "./lib/child-process.mjs";
import { runShellLint } from "./lib/shell-lint.mjs";
import { runShellcheck } from "./lib/shellcheck.mjs";

const root = path.dirname(import.meta.dirname);
const { env, stderr } = process;
// The listed files are relative to the repository root, so the analyser runs there.
process.chdir(root);

endLike(
  await runShellLint({
    analyse: (args) => runShellcheck({ args, env, root, stderr }),
    env,
    root,
    stderr,
  })
);
