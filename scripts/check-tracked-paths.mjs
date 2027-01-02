#!/usr/bin/env node
// Refuses a forbidden path anywhere in the Git index of the repository that holds this script. The logic is in
// lib/check-tracked-paths.mjs.
import path from "node:path";
import { checkTrackedPaths } from "./lib/check-tracked-paths.mjs";

process.exitCode = await checkTrackedPaths({
  env: process.env,
  root: path.dirname(import.meta.dirname),
  stderr: process.stderr,
  stdout: process.stdout,
});
