// Proves, offline and in a scratch copy of the program, so the repository's own pin and cache are never read or written,
// that the pinned ShellCheck wrapper refuses, with exit 125 and before any analyser runs, the pins it cannot verify: a
// cached archive whose digest is not the pinned one, and a pin that names no archive for this platform. The other
// refusals and the download are tested beside the logic, in lib/shellcheck.test.mjs.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const PROGRAM = ["shellcheck.mjs", "lib/shellcheck.mjs", "lib/child-process.mjs", "lib/exit-status.mjs"];
const TARGETS = ["darwin.aarch64", "darwin.x86_64", "linux.aarch64", "linux.x86_64"];
const PINNED = "0".repeat("0123456789012345678901234567890123456789012345678901234567890123".length);
const STATUS_REFUSED = 125;
const MODE_EXECUTABLE = 0o755;

/**
 * @param {string} file - The script to write.
 * @param {string} script - Its text.
 */
function executable(file, script) {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, script);
  chmodSync(file, MODE_EXECUTABLE);
}

/** @param {string} archive - A cached archive to stand as a directory, which no digest can be taken of. */
function asDirectory(archive) {
  rmSync(archive, { force: true, recursive: true });
  mkdirSync(archive);
}

/**
 * @typedef {object} Scratch
 * @property {(fragment: string, extra?: NodeJS.ProcessEnv) => string} expectRefusal - Asserts a refusal.
 * @property {(text: string) => void} pin - Writes the scratch tree's pin.
 * @property {(fill?: (archive: string) => void) => void} pinCachedMismatch - Pins digests no cached archive has.
 * @property {string} work - The scratch directory.
 */

/**
 * A scratch tree with a copy of the wrapper, and a cached archive of a stand-in analyser that records being executed. If
 * the wrapper ever runs it, the marker exists and the refusal came too late.
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @returns {Scratch} The tree.
 */
function scratch(t) {
  const work = mkdtempSync(path.join(os.tmpdir(), "rhino-shellcheck-pin-"));
  t.after(() => rmSync(work, { force: true, recursive: true }));
  for (const name of PROGRAM) {
    const copy = path.join(work, "tree", "scripts", name);
    mkdirSync(path.dirname(copy), { recursive: true });
    copyFileSync(path.join(import.meta.dirname, name), copy);
  }
  const marker = path.join(work, "executed");
  executable(path.join(work, "fake", "shellcheck-v0.11.0", "shellcheck"), `#!/bin/sh\ntouch "${marker}"\n`);
  const fake = path.join(work, "fake.tar.gz");
  execFileSync("tar", ["-czf", fake, "-C", path.join(work, "fake"), "shellcheck-v0.11.0"]);
  const cache = path.join(work, "cache");
  /**
   * @param {string} text - The contents of the scratch tree's pin.
   * @returns {void} Nothing; the pin is written.
   */
  const pin = (text) => writeFileSync(path.join(work, "tree", "shellcheck.lock"), text);
  /** @param {(archive: string) => void} [fill] - What stands at each platform's cached archive. */
  const pinCachedMismatch = (fill = (archive) => copyFileSync(fake, archive)) => {
    pin(["version=v0.11.0", ...TARGETS.map((target) => `${target}=${PINNED}`), ""].join("\n"));
    for (const target of TARGETS) {
      const directory = path.join(cache, "v0.11.0", target);
      mkdirSync(directory, { recursive: true });
      fill(path.join(directory, `shellcheck-v0.11.0.${target}.tar.gz`));
    }
  };

  /**
   * @param {string} fragment - What the refusal must name.
   * @param {NodeJS.ProcessEnv} [extra] - More environment for the wrapper.
   * @returns {string} What the wrapper wrote to stderr.
   */
  const expectRefusal = (fragment, extra = {}) => {
    const { status, stderr } = spawnSync(
      process.execPath,
      [path.join(work, "tree", "scripts", "shellcheck.mjs"), "--version"],
      { encoding: "utf8", env: { ...process.env, SHELLCHECK_INSTALL_CACHE: cache, ...extra } }
    );
    assert.equal(status, STATUS_REFUSED, stderr);
    assert.ok(stderr.includes(fragment), `expected a refusal naming "${fragment}": ${stderr}`);
    assert.ok(!existsSync(marker), "the analyser ran before the refusal");
    return stderr;
  };
  return { expectRefusal, pin, pinCachedMismatch, work };
}

await test("a cached archive whose digest is not the pinned one is refused before any analyser runs", (t) => {
  const { expectRefusal, pinCachedMismatch } = scratch(t);
  pinCachedMismatch();
  expectRefusal("does not match the pinned digest");
});

// A digest that cannot be taken never matches. The wrapper's refusal is its own message and nothing else, with failing
// digest tools first on PATH, with a PATH that holds only a failing shasum, and with an archive that cannot be read.
await test("a digest that cannot be taken is refused with the wrapper's message alone", (t) => {
  const { expectRefusal, pinCachedMismatch, work } = scratch(t);
  const failing = path.join(work, "failing");
  const bare = path.join(work, "bare");
  for (const tool of ["sha256sum", "shasum"]) {
    executable(path.join(failing, tool), '#!/bin/sh\necho "stand-in digest tool failed" >&2\nexit 1\n');
  }
  mkdirSync(bare);
  symlinkSync(path.join(failing, "shasum"), path.join(bare, "shasum"));
  const full = `${failing}${path.delimiter}${String(process.env.PATH)}`;
  /** @type {readonly [string, ((archive: string) => void)?][]} */
  const cases = [[full], [bare], [full, asDirectory]];
  for (const [search, fill] of cases) {
    pinCachedMismatch(fill);
    const stderr = expectRefusal("does not match the pinned digest", { PATH: search });
    const others = stderr.split("\n").filter((line) => line !== "" && !line.startsWith("[shellcheck] "));
    assert.deepEqual(others, [], "stderr carries more than the wrapper's own message");
  }
});

await test("a pin that names a version and no platform archive is refused", (t) => {
  const { expectRefusal, pin } = scratch(t);
  pin("version=v0.11.0\n");
  expectRefusal("the pin declares no");
});

await test("the entry judges the pin of the repository that holds it", (t) => {
  const cache = mkdtempSync(path.join(os.tmpdir(), "rhino-shellcheck-entry-"));
  t.after(() => rmSync(cache, { force: true, recursive: true }));
  const pinFile = path.join(path.dirname(import.meta.dirname), "shellcheck.lock");
  assert.ok(existsSync(pinFile));
  // Every platform's archive of the pinned version is a directory, which no digest can be taken of.
  for (const target of TARGETS) {
    mkdirSync(path.join(cache, "v0.11.0", target, `shellcheck-v0.11.0.${target}.tar.gz`), { recursive: true });
  }
  const { status, stderr } = spawnSync(process.execPath, [path.join(import.meta.dirname, "shellcheck.mjs")], {
    encoding: "utf8",
    env: { ...process.env, SHELLCHECK_INSTALL_CACHE: cache },
  });
  assert.equal(status, STATUS_REFUSED, stderr);
  assert.match(stderr, /^\[shellcheck\] the cached archive for .* does not match the pinned digest; remove /u);
});
