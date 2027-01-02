// Drives the pinned HIPPO wrapper offline, in a scratch tree, with a stand-in release served from a local directory. The
// real cache, the real pin, and the network are never used. HIPPO_WRAPPER_UNDER_TEST names another wrapper to drive.
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  accessSync,
  chmodSync,
  constants,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  statSync,
  utimesSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const VERSION = "v9.9.9";
const COMMIT = "0123456789012345678901234567890123456789";
const OTHER_COMMIT = "9999999999999999999999999999999999999999";
const DIGEST_LENGTH = 64;
const ZEROS = "0".repeat(DIGEST_LENGTH);
const GOOS = os.platform() === "darwin" ? "darwin" : "linux";
const GOARCH = os.arch() === "x64" ? "amd64" : "arm64";
const ASSET = `hippo_${VERSION}_${GOOS}_${GOARCH}.tar.gz`;
const STATUS_BOOTSTRAP = 125;
const MODE_EXECUTABLE = 0o755;
const WRAPPER_TIMEOUT = 60_000;
const LIVE_SECONDS = "300";
const OLD = new Date("2020-01-01T00:00:00");
const IDLE_RELEASES = [
  { name: "v1.0.0", used: new Date("2020-01-01T00:00:00") },
  { name: "v1.0.1", used: new Date("2020-02-01T00:00:00") },
  { name: "v1.0.2", used: new Date("2020-03-01T00:00:00") },
  { name: "v1.0.3", used: new Date("2020-04-01T00:00:00") },
];

const wrapper = process.env.HIPPO_WRAPPER_UNDER_TEST ?? path.join(import.meta.dirname, "..", "hippo");
// The caller may itself run under the wrapper, which exports these.
const inherited = Object.fromEntries(
  Object.entries(process.env).filter(
    ([name]) =>
      !["HIPPO_DEFAULT_CONFIG", "HIPPO_DEFAULT_IDENTITY", "HIPPO_INSTALL_CACHE", "HIPPO_DOWNLOAD_BASE_URL"].includes(
        name
      )
  )
);

/**
 * @param {string} file - A file.
 * @returns {string} Its SHA-256 digest.
 */
function digestOf(file) {
  return createHash("sha256").update(readFileSync(file)).digest("hex");
}

/** @returns {number} The number of a process that has already exited. */
function deadProcess() {
  return spawnSync("sh", ["-c", "exit 0"]).pid;
}

/**
 * @param {string} directory - The cache.
 * @returns {string[]} The lock, owner record, staging directory, and temporary file that an install left behind.
 */
function residue(directory) {
  return readdirSync(directory, { recursive: true })
    .map(String)
    .filter((entry) => {
      const name = path.basename(entry);
      return (
        name.startsWith(".install-owner.") ||
        name.startsWith(".install.") ||
        name.includes(".tmp.") ||
        (name.endsWith(".lock") && name !== ".install-guard.lock")
      );
    });
}

/**
 * Makes the scratch tree with a copy of the wrapper, and removes it when the test ends or a signal stops it.
 * @param {import("node:test").TestContext} t - The test that owns the tree.
 * @returns {string} The scratch directory.
 */
function scratch(t) {
  const work = mkdtempSync(path.join(os.tmpdir(), "rhino-hippo-wrapper."));
  const remove = () => rmSync(work, { force: true, recursive: true });
  /** @param {NodeJS.Signals} signal - The signal that stops the run. */
  const stopped = (signal) => {
    remove();
    process.kill(process.pid, signal);
  };
  /** @type {NodeJS.Signals[]} */
  const signals = ["SIGHUP", "SIGINT", "SIGTERM"];
  for (const signal of signals) {
    process.once(signal, stopped);
  }
  t.after(() => {
    remove();
    for (const signal of signals) {
      process.removeListener(signal, stopped);
    }
  });
  for (const name of ["tree", "release", "build"]) {
    mkdirSync(path.join(work, name));
  }
  copyFileSync(wrapper, path.join(work, "tree", "hippo"));
  chmodSync(path.join(work, "tree", "hippo"), MODE_EXECUTABLE);
  return work;
}

/** @typedef {{ status: number | null, stderr: string, stdout: string }} Run - How a run ended and what it wrote. */
/**
 * @typedef {object} Bootstrapper - The copy of the wrapper in the scratch tree, and its stand-in release.
 * @property {string} binary - The cached executable.
 * @property {string} binaryDirectory - The cache directory of the pinned release and platform.
 * @property {string} cache - The cache root.
 * @property {(digest: string) => void} pin - Writes the lock with a digest for this platform.
 * @property {(reported: string, member?: string) => void} publish - Builds a stand-in release and pins its digest.
 * @property {string} release - The directory that serves the release.
 * @property {(...args: string[]) => Run} run - Runs the copy of the wrapper against the local release.
 * @property {string} tree - The scratch repository that holds the copy.
 */

/**
 * @param {string} work - The scratch directory.
 * @returns {Bootstrapper} The wrapper in that tree.
 */
function bootstrapper(work) {
  const tree = path.join(work, "tree");
  const release = path.join(work, "release");
  const cache = path.join(work, "cache");
  const binaryDirectory = path.join(cache, VERSION, `${GOOS}-${GOARCH}`);
  /**
   * @param {string} digest - The digest the lock pins for this platform.
   */
  const pin = (digest) => {
    writeFileSync(path.join(tree, "hippo.lock"), `version=${VERSION}\ncommit=${COMMIT}\n${GOOS}-${GOARCH}=${digest}\n`);
  };
  /**
   * @param {string} reported - The commit that the stand-in reports.
   * @param {string} [member] - The name of the archive member.
   */
  const publish = (reported, member = "hippo") => {
    const standIn = path.join(work, "build", member);
    const identity = JSON.stringify({ commit: reported, schemaVersion: 1, version: VERSION }, [
      "schemaVersion",
      "version",
      "commit",
    ]);
    const lines = [
      "#!/bin/sh",
      'if [ "$1" = version ]; then',
      `\tprintf '%s\\n' '${identity}'`,
      "\texit 0",
      "fi",
      String.raw`printf '%s\n' "$@"`,
      String.raw`printf 'identity=%s\n' "$HIPPO_DEFAULT_IDENTITY"`,
      "",
    ];
    writeFileSync(standIn, lines.join("\n"));
    chmodSync(standIn, MODE_EXECUTABLE);
    const archive = path.join(release, ASSET);
    const packed = spawnSync("tar", ["-czf", archive, "-C", path.join(work, "build"), member], { encoding: "utf8" });
    assert.equal(packed.status, 0, packed.stderr);
    pin(digestOf(archive));
  };
  /**
   * @param {...string} args - The arguments of the wrapper.
   * @returns {Run} How it ended and what it wrote.
   */
  const runWrapper = (...args) => {
    const { status, stderr, stdout } = spawnSync(path.join(tree, "hippo"), args, {
      encoding: "utf8",
      env: { ...inherited, HIPPO_DOWNLOAD_BASE_URL: `file://${release}`, HIPPO_INSTALL_CACHE: cache },
      timeout: WRAPPER_TIMEOUT,
    });
    return { status, stderr, stdout };
  };
  return {
    binary: path.join(binaryDirectory, "hippo"),
    binaryDirectory,
    cache,
    pin,
    publish,
    release,
    run: runWrapper,
    tree,
  };
}

/**
 * @param {{ status: number | null, stderr: string }} result - A run of the wrapper.
 * @param {number} status - The status it must end with.
 * @param {string} [fragment] - Text its standard error must name.
 */
function expect(result, status, fragment) {
  assert.equal(result.status, status, result.stderr);
  if (fragment !== undefined) {
    assert.ok(result.stderr.includes(fragment), `expected stderr to name "${fragment}": ${result.stderr}`);
  }
}

// The cases run in order over one scratch tree, because each starts from the cache the one before it left.
await test("the HIPPO wrapper installs, verifies, reclaims, and retains as pinned", async (t) => {
  const hippo = bootstrapper(scratch(t));
  const { binary, binaryDirectory, cache, release, tree } = hippo;

  await t.test("a fresh install", () => {
    hippo.publish(COMMIT);
    const result = hippo.run("run", "--", "true");
    expect(result, 0);
    const expected = [
      "run",
      "--concurrency-env",
      "CARGO_BUILD_JOBS",
      "--concurrency-env",
      "RUST_TEST_THREADS",
      "--",
      "true",
      `identity=${tree}/hippo.identity.json`,
    ];
    assert.equal(result.stdout.replace(/\n+$/u, ""), expected.join("\n"));
    accessSync(binary, constants.X_OK);
    assert.deepEqual(residue(cache), []);
  });

  await t.test("a cached run with no release server", () => {
    renameSync(release, `${release}.away`);
    const result = hippo.run("status");
    renameSync(`${release}.away`, release);
    expect(result, 0);
  });

  await t.test("a tampered cached binary is installed again", () => {
    writeFileSync(binary, "#!/bin/sh\nexit 3\n");
    expect(hippo.run("status"), 0);
  });

  await t.test("a wrong digest", () => {
    rmSync(cache, { force: true, recursive: true });
    hippo.pin(ZEROS);
    expect(hippo.run("status"), STATUS_BOOTSTRAP, "checksum mismatch");
    assert.equal(existsSync(binary), false, "the binary was published");
  });

  await t.test("an archive without hippo", () => {
    hippo.publish(COMMIT, "other");
    expect(hippo.run("status"), STATUS_BOOTSTRAP, "invalid inventory");
  });

  await t.test("a wrong identity", () => {
    hippo.publish(OTHER_COMMIT);
    expect(hippo.run("status"), STATUS_BOOTSTRAP, "identity does not match");
  });

  await t.test("a dead owner's install lock is reclaimed", () => {
    hippo.publish(COMMIT);
    writeFileSync(`${binaryDirectory}.lock`, `${deadProcess()}\n${ZEROS}\n`);
    expect(hippo.run("status"), 0);
    assert.deepEqual(residue(cache), []);
  });

  await t.test("a dead owner's legacy directory lock is reclaimed", () => {
    rmSync(cache, { force: true, recursive: true });
    mkdirSync(`${binaryDirectory}.lock`, { recursive: true });
    writeFileSync(path.join(`${binaryDirectory}.lock`, "pid"), `${deadProcess()}\n`);
    writeFileSync(path.join(`${binaryDirectory}.lock`, "identity"), `${ZEROS}\n`);
    expect(hippo.run("status"), 0);
    assert.equal(existsSync(`${binaryDirectory}.lock`), false, "the legacy directory lock is still there");
  });

  await t.test("an empty legacy directory lock is reclaimed", () => {
    rmSync(cache, { force: true, recursive: true });
    mkdirSync(`${binaryDirectory}.lock`, { recursive: true });
    expect(hippo.run("status"), 0);
  });

  const owner = deadProcess();
  const staleClaim = path.join(cache, VERSION, `.release-claim.${owner}.${ZEROS}.abcdef`);
  const orphan = path.join(cache, VERSION, `.install-owner.${owner}.${ZEROS}.abcdef`);
  const abandon = () => {
    writeFileSync(orphan, "");
    utimesSync(orphan, OLD, OLD);
  };

  await t.test("a cached run clears abandoned records", () => {
    writeFileSync(staleClaim, "");
    abandon();
    expect(hippo.run("status"), 0);
    assert.equal(existsSync(staleClaim), false, "the dead owner's release claim is still there");
  });

  await t.test("an install clears abandoned records", () => {
    rmSync(binary, { force: true });
    abandon();
    expect(hippo.run("status"), 0);
    assert.equal(existsSync(orphan), false, "the abandoned owner record is still there");
  });

  // Retention runs after an install: the pinned release and the two newest idle releases stay, and so does a release a
  // live process has claimed.
  await t.test("retention after an install", (c) => {
    for (const { name } of IDLE_RELEASES) {
      mkdirSync(path.join(cache, name), { recursive: true });
    }
    const live = spawn("sleep", [LIVE_SECONDS], { stdio: "ignore" });
    c.after(() => live.kill());
    const listed = spawnSync("ps", ["-o", "lstart=", "-p", String(live.pid)], {
      encoding: "utf8",
      env: { ...process.env, LC_ALL: "C" },
    });
    const started = String(listed.stdout.split("\n")[0]).trim().split(/\s+/u).join(" ");
    const identity = createHash("sha256").update(`${started}\n`).digest("hex");
    writeFileSync(path.join(cache, "v1.0.0", `.release-claim.${live.pid}.${identity}.abcdef`), "");
    for (const { name, used } of IDLE_RELEASES) {
      utimesSync(path.join(cache, name), used, used);
    }
    rmSync(binary, { force: true });
    expect(hippo.run("status"), 0);
    /**
     * @param {string} name - A release in the cache.
     * @returns {boolean} Whether it is still there.
     */
    const kept = (name) => statSync(path.join(cache, name), { throwIfNoEntry: false }) !== undefined;
    assert.equal(kept("v1.0.0"), true, "retention removed a claimed release");
    assert.equal(kept("v1.0.1"), false, "retention kept the third idle release");
    assert.equal(kept("v1.0.2"), true, "retention removed a recent idle release");
    assert.equal(kept("v1.0.3"), true, "retention removed the newest idle release");
  });

  await t.test("a pin without a commit", () => {
    writeFileSync(path.join(tree, "hippo.lock"), `version=${VERSION}\n`);
    expect(hippo.run("status"), STATUS_BOOTSTRAP, "missing or duplicate commit");
  });

  await t.test("a missing pin", () => {
    rmSync(path.join(tree, "hippo.lock"), { force: true });
    expect(hippo.run("status"), STATUS_BOOTSTRAP, "no pin");
  });
});
