#!/usr/bin/env node
// Checks RHINO's HIPPO consumer, tier, and worktree contracts over the repository that holds this script. The logic is
// in lib/check-hippo-consumer.mjs.
import path from "node:path";
import { checkHippoConsumer } from "./lib/check-hippo-consumer.mjs";

process.exitCode = checkHippoConsumer({
  env: process.env,
  root: path.dirname(import.meta.dirname),
  stderr: process.stderr,
  stdout: process.stdout,
});
