#!/usr/bin/env node
// The integration target over the repository that holds this script. The logic is in lib/test-integration.mjs.
import path from "node:path";
import { endLike } from "./lib/child-process.mjs";
import { runTestIntegration } from "./lib/test-integration.mjs";

endLike(
  await runTestIntegration({
    env: process.env,
    root: path.dirname(import.meta.dirname),
    stderr: process.stderr,
    stdout: process.stdout,
  })
);
