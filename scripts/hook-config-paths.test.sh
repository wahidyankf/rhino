#!/usr/bin/env bash
# Verify that every command in the native hook configs runs a script Git tracks. A config that names an untracked script
# fails on every checkout that lacks it, so each command's repository path must resolve to a tracked file.
set -euo pipefail

repo=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
cd -- "$repo"

node --input-type=module - "$repo" <<'JS'
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";

const root = process.argv[2];
const configs = [".claude/settings.json", ".codex/hooks.json", ".commandcode/settings.json", ".muse/hooks.json"];
// A command names its repository script through the host's project variable or the Git top-level expansion.
const anchor = /(?:\$CLAUDE_PROJECT_DIR|\$\(git rev-parse --show-toplevel\))"?\/([^\s"']+)/g;

function commands(node, found = []) {
  if (Array.isArray(node)) node.forEach((item) => commands(item, found));
  else if (node !== null && typeof node === "object") {
    for (const [key, value] of Object.entries(node)) {
      if (key === "command" && typeof value === "string") found.push(value);
      else commands(value, found);
    }
  }
  return found;
}

function tracked(path) {
  try {
    execFileSync("git", ["-C", root, "ls-files", "--error-unmatch", "--", path], { stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
}

let failures = 0;
let checked = 0;
for (const config of configs) {
  if (!existsSync(`${root}/${config}`)) continue;
  for (const command of commands(JSON.parse(readFileSync(`${root}/${config}`, "utf8")))) {
    for (const [, path] of command.matchAll(anchor)) {
      checked += 1;
      if (!tracked(path)) {
        failures += 1;
        console.error(`FAIL: ${config} runs ${path}, which Git does not track`);
      }
    }
  }
}

if (checked === 0) {
  console.error("FAIL: no hook command resolved to a repository script; the matcher no longer reads the configs");
  process.exit(1);
}
if (failures > 0) process.exit(1);
console.log(`ok: ${checked} hook command paths resolve to tracked files`);
JS
