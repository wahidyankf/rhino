// The process behaviour of the npm retirement entry: its arguments, status, and output. The retirement rules are tested
// beside the logic, in lib/retire-ci-node-npm.test.mjs. The mise and Node executables here are fakes in a fixture home.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, mkdtempSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const SCRIPT = path.join(import.meta.dirname, "retire-ci-node-npm.mjs");
const MODE_EXECUTABLE = 0o755;
const MODE_FILE = 0o644;

/**
 * @param {string} home - The fixture home, which is also the project directory.
 * @param {readonly string[]} args - The arguments of the entry.
 * @returns {{ status: number | null, stderr: string, stdout: string }} The status and output of the entry.
 */
function runEntry(home, args) {
  const { status, stderr, stdout } = spawnSync(process.execPath, [SCRIPT, ...args], {
    cwd: home,
    encoding: "utf8",
    env: { HOME: home, PATH: "/usr/bin:/bin" },
  });
  return { status, stderr, stdout };
}

/**
 * @param {string} file - A file to write.
 * @param {string} text - Its contents.
 * @param {number} mode - Its mode, set after the write so that the umask does not decide it.
 */
function writeFixture(file, text, mode) {
  writeFileSync(file, text);
  chmodSync(file, mode);
}

/**
 * Writes a fixture home with one installed Node image that still bundles npm, and a fake mise that selects it.
 * @param {string} home - An empty directory.
 * @returns {string} The fake mise executable.
 */
function writeHome(home) {
  const image = path.join(home, ".local/share/mise/installs/node/24.0.0");
  const mise = path.join(home, "mise");
  const config = path.join(home, ".mise.toml");
  // The retirement refuses a path that others can write, so each mode is set and the umask does not decide it.
  for (const directory of [
    ".local",
    ".local/share",
    ".local/share/mise",
    ".local/share/mise/installs",
    ".local/share/mise/installs/node",
    ".local/share/mise/installs/node/24.0.0",
    ...["bin", "lib", "lib/node_modules", "lib/node_modules/npm"].map(
      (part) => `.local/share/mise/installs/node/24.0.0/${part}`
    ),
  ]) {
    mkdirSync(path.join(home, directory));
    chmodSync(path.join(home, directory), MODE_EXECUTABLE);
  }
  writeFixture(config, '[tools]\nnode = "24.0.0"\n', MODE_FILE);
  writeFixture(path.join(image, "lib/node_modules/npm/package.json"), '{"name":"npm"}', MODE_FILE);
  symlinkSync("../lib/node_modules/npm/bin/npm-cli.js", path.join(image, "bin/npm"));
  const selection = JSON.stringify([
    {
      active: true,
      install_path: image,
      installed: true,
      requested_version: "24.0.0",
      source: { path: config, type: "mise.toml" },
      version: "24.0.0",
    },
  ]);
  for (const [file, body] of [
    [path.join(image, "bin/node"), "echo v24.0.0"],
    [mise, `case "$1" in\nls) printf '%s\\n' '${selection}' ;;\nwhere) printf '%s\\n' '${image}' ;;\nesac`],
  ]) {
    writeFixture(String(file), `#!/bin/sh\n${body}\n`, MODE_EXECUTABLE);
  }
  return mise;
}

await test("the entry exits 1 and prints the refusal, and exits 0 and prints the retirement", (t) => {
  const home = realpathSync(mkdtempSync(path.join(os.tmpdir(), "retire-ci-node-npm-entry-")));
  t.after(() => rmSync(home, { force: true, recursive: true }));
  const mise = writeHome(home);
  assert.deepEqual(runEntry(home, []), {
    status: 1,
    stderr: "npm retirement refused: absolute mise executable required\n",
    stdout: "",
  });
  assert.deepEqual(runEntry(home, [mise]), { status: 0, stderr: "", stdout: "bundled npm retired\n" });
});
