#!/usr/bin/env node
// Runs the pinned ShellCheck of the repository that holds this script with the given arguments. The logic, and what is
// verified before the analyser runs, is in lib/shellcheck.mjs.
import path from "node:path";
import { endLike } from "./lib/child-process.mjs";
import { runShellcheck } from "./lib/shellcheck.mjs";

const ARGUMENTS_START = 2;

endLike(
  await runShellcheck({
    args: process.argv.slice(ARGUMENTS_START),
    env: process.env,
    root: path.dirname(import.meta.dirname),
    stderr: process.stderr,
  })
);
