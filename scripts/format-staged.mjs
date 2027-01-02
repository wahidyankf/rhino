#!/usr/bin/env node
// Formats the staged paths given as arguments. The logic is in lib/format-staged.mjs.
import { formatStaged } from "./lib/format-staged.mjs";

const ARGUMENTS_START = 2;

process.exitCode = formatStaged({
  env: process.env,
  paths: process.argv.slice(ARGUMENTS_START),
  stderr: process.stderr,
});
