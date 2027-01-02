#!/usr/bin/env node
// The tool-versions gate: python3, jq, and uv report the versions that .mise.toml pins. The logic is in
// lib/check-tool-versions.mjs.
import { checkToolVersions } from "./lib/check-tool-versions.mjs";

process.exitCode = checkToolVersions({ env: process.env, stderr: process.stderr, stdout: process.stdout });
