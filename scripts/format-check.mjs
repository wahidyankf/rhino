#!/usr/bin/env node
// The format-check gate over the repository that holds this script. The logic is in lib/format-check.mjs.
import path from "node:path";
import { runFormatCheck } from "./lib/format-check.mjs";

process.exitCode = runFormatCheck({
  env: process.env,
  root: path.dirname(import.meta.dirname),
  stderr: process.stderr,
});
