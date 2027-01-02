#!/usr/bin/env node
// Retires the bundled npm from the selected mise-managed CI Node image before the frozen install. The one argument is
// the absolute mise executable. The logic is in lib/retire-ci-node-npm.mjs.
import { runRetirement } from "./lib/retire-ci-node-npm.mjs";

const ARGUMENTS_START = 2;

process.exitCode = runRetirement({
  argv: process.argv.slice(ARGUMENTS_START),
  env: process.env,
  stderr: process.stderr,
  stdout: process.stdout,
});
