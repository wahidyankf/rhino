// The pinned ShellCheck this repository's shell-lint gate runs.
//
// Every analysis dispatches through here rather than through whatever `shellcheck` happens to be on PATH or in a runner
// image. An analyser that changes its rules between two runs of the same gate turns a clean tree red, or a defect green,
// without anyone editing a script, and a floating version is exactly that.
//
// Verification is unconditional and happens before execution. The cache keeps the verified release archive, re-digests
// it every run, and re-derives the executable from it, because a cache is a place other processes can write. A cached
// archive that no longer matches the pin is refused rather than fetched again: something changed it, and a fresh
// download would hide that.
//
// Exit 125 is this wrapper refusing to run: a malformed pin, a platform the pin does not name, a digest that does not
// match, or a version that is not the one the pin names. Every other exit code is ShellCheck's own. The entry is
// scripts/shellcheck.mjs.
import { createHash } from "node:crypto";
import {
  accessSync,
  chmodSync,
  closeSync,
  constants,
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  openSync,
  readFileSync,
  renameSync,
  rmSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { runChild, trapSignals } from "./child-process.mjs";
import { signalStatus } from "./exit-status.mjs";

const STATUS_REFUSED = 125;
const MODE_EXECUTABLE = 0o755;
/** @type {Readonly<Record<string, string>>} */
const SYSTEMS = { Darwin: "darwin", Linux: "linux" };
/** @type {Readonly<Record<string, string>>} */
const MACHINES = { aarch64: "aarch64", amd64: "x86_64", arm64: "aarch64", x86_64: "x86_64" };

/** @typedef {import("./child-process.mjs").Output} Output */
/** @typedef {import("./child-process.mjs").Outcome} Outcome */
/** @typedef {import("./child-process.mjs").ChildResult} ChildResult */
/** @typedef {(command: string, args: readonly string[], options?: object) => Promise<ChildResult>} Step */

/** The wrapper ending without running the analyser. */
class StopError extends Error {
  /**
   * @param {Outcome} outcome - How the wrapper ends.
   * @param {string} [refusal] - Why it refuses to run; nothing when a signal ends it.
   */
  constructor(outcome, refusal = "") {
    super(refusal);
    this.name = "StopError";
    this.outcome = outcome;
  }
}

/**
 * @param {string} reason - Why the wrapper refuses to run.
 * @returns {StopError} The refusal to throw.
 */
function refused(reason) {
  return new StopError({ signal: null, status: STATUS_REFUSED }, reason);
}

/**
 * Every key must resolve exactly once. A duplicate is ambiguous, and ambiguity in a pin is a configuration error rather
 * than something to resolve by preferring the first or the last.
 * @param {string} pin - The text of the pin.
 * @param {string} key - The key.
 * @returns {string} Its value.
 */
function pinned(pin, key) {
  const value = pin
    .split("\n")
    .filter((line) => !line.startsWith("#") && line.split("=")[0] === key)
    .map((line) => line.slice(line.indexOf("=") + 1))
    .join("\n")
    .replace(/\n+$/u, "");
  if (value === "") {
    throw refused(`the pin declares no ${key}`);
  }
  if (value.includes("\n")) {
    throw refused(`the pin declares ${key} more than once`);
  }
  return value;
}

/**
 * @param {string} root - The repository root.
 * @param {{ machine: string, system: string }} platform - The host, as `uname` names it.
 * @returns {{ digest: string, target: string, version: string }} The release pinned for this host.
 */
function readPin(root, platform) {
  let text;
  try {
    text = readFileSync(path.join(root, "shellcheck.lock"), "utf8");
  } catch {
    throw refused("there is no pin at shellcheck.lock, and an unpinned analyser is not a gate");
  }
  const version = pinned(text, "version");
  if (!/^v\d+\.\d+\.\d+$/u.test(version)) {
    throw refused("the pin declares an invalid stable version");
  }
  // Only the platforms the pin can name. Anything else is refused by name rather than approximated by a neighbour.
  const system = SYSTEMS[platform.system];
  if (system === undefined) {
    throw refused("there is no pinned ShellCheck for this operating system");
  }
  const machine = MACHINES[platform.machine];
  if (machine === undefined) {
    throw refused("there is no pinned ShellCheck for this architecture");
  }
  const target = `${system}.${machine}`;
  const digest = pinned(text, target);
  if (!/^[\da-f]{64}$/u.test(digest)) {
    throw refused(`the pin declares an invalid digest for ${target}`);
  }
  return { digest, target, version };
}

/**
 * @param {Buffer} bytes - The bytes to digest.
 * @returns {string} Their SHA-256.
 */
function sha256(bytes) {
  return createHash("sha256").update(bytes).digest("hex");
}

/**
 * A missing digest never matches a pin, so the caller refuses on the mismatch and this function itself never fails.
 * @param {string} file - The file.
 * @returns {string} Its SHA-256, or nothing when it cannot be read.
 */
function digestOf(file) {
  try {
    return sha256(readFileSync(file));
  } catch {
    return "";
  }
}

/**
 * @param {string} file - The file.
 * @returns {boolean} Whether it can be executed.
 */
function executable(file) {
  try {
    accessSync(file, constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

/**
 * @param {string} directory - Where the file goes.
 * @param {string} prefix - The start of its name.
 * @returns {{ directory: string, file: string }} A new private directory there and a file name in it.
 */
function reserve(directory, prefix) {
  const holder = mkdtempSync(path.join(directory, prefix));
  return { directory: holder, file: path.join(holder, "file") };
}

/**
 * Publishes the archive atomically, so a concurrent gate either sees no archive or sees a complete one, and never a
 * half-written download.
 * @param {string} source - The verified download.
 * @param {string} archive - Where it goes.
 */
function publish(source, archive) {
  const published = reserve(path.dirname(archive), ".archive.");
  try {
    copyFileSync(source, published.file);
    renameSync(published.file, archive);
  } finally {
    rmSync(published.directory, { force: true, recursive: true });
  }
}

/**
 * @param {object} release - The pinned release.
 * @param {string} release.archive - Where the verified archive goes.
 * @param {string} release.digest - The pinned digest.
 * @param {string} release.target - The platform.
 * @param {string} release.url - Where the archive is published.
 * @param {NodeJS.ProcessEnv} env - The environment of the download.
 * @param {{ digestOf: typeof digestOf, run: Step }} step - Digests one file, and runs one program.
 */
async function install({ archive, digest, target, url }, env, { digestOf: digested, run }) {
  const temporary = env.TMPDIR ?? "";
  const staging = mkdtempSync(path.join(temporary === "" ? "/tmp" : temporary, "shellcheck-install."));
  try {
    const download = path.join(staging, path.basename(archive));
    // A hook may run with no network. Say so plainly rather than failing with a transport error that reads like an
    // outage.
    const fetched = await run("curl", ["-fsSL", "--retry", "2", "-o", download, url], { quietStart: true });
    if (fetched.failure !== null) {
      throw refused("curl is required to install the pinned ShellCheck");
    }
    if (fetched.status !== 0) {
      throw refused(
        "the pinned ShellCheck could not be fetched, and this wrapper will not fall back to an unpinned one"
      );
    }
    // Verify before publishing. Verifying afterwards tells you what you already trusted.
    if (digested(download) !== digest) {
      throw refused(`the fetched archive does not match the pinned digest for ${target}`);
    }
    mkdirSync(path.dirname(archive), { recursive: true });
    publish(download, archive);
    if (digested(archive) !== digest) {
      throw refused(`the published archive for ${target} did not verify immediately after installation`);
    }
  } finally {
    rmSync(staging, { force: true, recursive: true });
  }
}

/**
 * The executable is derived from the verified archive, so it is compared with the archive's own member on every run
 * rather than with a recorded digest a writer could have replaced alongside it.
 * @param {string} archive - The verified archive.
 * @param {string} member - The analyser in it.
 * @param {string} binary - Where the executable goes.
 * @param {{ digestOf: typeof digestOf, run: Step }} step - Digests one file, and runs one program.
 */
async function extract(archive, member, binary, { digestOf: digested, run }) {
  const listed = await run("tar", ["-xzOf", archive, member]);
  if (listed.status !== 0) {
    throw refused(`the pinned archive does not carry ${member}`);
  }
  const expected = sha256(listed.stdout);
  if (executable(binary) && digested(binary) === expected) {
    return;
  }
  const extracted = reserve(path.dirname(binary), ".shellcheck.");
  try {
    const handle = openSync(extracted.file, "w");
    let written;
    try {
      written = await run("tar", ["-xzOf", archive, member], { stdio: ["ignore", handle, "inherit"] });
    } finally {
      closeSync(handle);
    }
    if (written.status !== 0) {
      throw refused("the pinned archive could not be extracted");
    }
    chmodSync(extracted.file, MODE_EXECUTABLE);
    renameSync(extracted.file, binary);
  } finally {
    rmSync(extracted.directory, { force: true, recursive: true });
  }
  if (digested(binary) !== expected) {
    throw refused("the extracted ShellCheck did not verify immediately after extraction");
  }
}

/**
 * @param {string} output - What `--version` printed.
 * @returns {string} The reported version.
 */
function reportedVersion(output) {
  return output
    .split("\n")
    .map((line) => line.trim().split(/\s+/u))
    .filter((fields) => fields[0] === "version:")
    .map((fields) => fields[1] ?? "")
    .join("\n");
}

/**
 * Verifies the pinned analyser, installing it first when the cache has no archive.
 * @param {{ digest: string, target: string, version: string }} pin - The pinned release.
 * @param {string} cache - The cache directory.
 * @param {NodeJS.ProcessEnv} env - The environment of the steps.
 * @param {{ digestOf: typeof digestOf, run: Step }} step - Digests one file, and runs one program.
 * @returns {Promise<string>} The verified executable.
 */
async function verified({ digest, target, version }, cache, env, step) {
  const { digestOf: digested, run } = step;
  const directory = `${cache}/${version}/${target}`;
  const name = `shellcheck-${version}.${target}.tar.gz`;
  const archive = `${directory}/${name}`;
  const binary = `${directory}/shellcheck`;
  if (existsSync(archive)) {
    if (digested(archive) !== digest) {
      throw refused(
        `the cached archive for ${target} does not match the pinned digest; remove ${directory} to fetch it again`
      );
    }
  } else {
    const url = `https://github.com/koalaman/shellcheck/releases/download/${version}/${name}`;
    await install({ archive, digest, target, url }, env, step);
  }
  await extract(archive, `shellcheck-${version}/shellcheck`, binary, step);
  const { status, stdout } = await run(binary, ["--version"], { stdio: ["inherit", "pipe", "ignore"] });
  if (status !== 0 || reportedVersion(stdout.toString("utf8")) !== version.slice(1)) {
    throw refused("the pinned executable reports a version the pin does not name");
  }
  return binary;
}

/**
 * Runs the pinned analyser with the arguments, after every verification.
 * @param {object} options - The run's inputs and outputs.
 * @param {readonly string[]} options.args - The analyser's arguments.
 * @param {string} options.root - The repository root, which holds the pin and the default cache.
 * @param {NodeJS.ProcessEnv} options.env - The environment; SHELLCHECK_INSTALL_CACHE moves the cache.
 * @param {Output} options.stderr - Where a refusal goes.
 * @param {{ machine: string, system: string }} [options.platform] - The host; this one when omitted.
 * @param {import("./child-process.mjs").SignalSource} [options.signals] - The emitter of HUP, INT, and TERM.
 * @param {typeof digestOf} [options.digest] - Takes the SHA-256 of a file, or nothing when it cannot be read.
 * @returns {Promise<Outcome>} How the analyser ended, or why the wrapper did not run it.
 */
export async function runShellcheck({
  args,
  root,
  env,
  stderr,
  platform = { machine: os.machine(), system: os.type() },
  signals,
  digest = digestOf,
}) {
  const traps = trapSignals(signals);
  /**
   * Runs one step before the analyser. A signal ends the wrapper once the step has ended.
   * @type {Step}
   */
  const run = async (command, commandArgs, options = {}) => {
    const result = await runChild(command, commandArgs, { env, stderr, ...options });
    const signal = traps.received();
    if (signal !== null) {
      throw new StopError({ signal, status: signalStatus(signal) });
    }
    return result;
  };
  try {
    // The cache lives in the ignored .cache directory beside the other build inputs. Tests may redirect it without
    // weakening any verification.
    const cacheOverride = env.SHELLCHECK_INSTALL_CACHE ?? "";
    const cache = cacheOverride === "" ? `${root}/.cache/shellcheck` : cacheOverride;
    const pin = readPin(root, platform);
    const binary = await verified(pin, cache, env, { digestOf: digest, run });
    /**
     * @param {import("node:child_process").ChildProcess} child - The running analyser.
     * @returns {void} Nothing; the child now gets each later signal.
     */
    const onStart = (child) => traps.forwardTo(child);
    const result = await runChild(binary, args, { env, onStart, stderr, stdio: "inherit" });
    return { signal: result.signal, status: result.status };
  } catch (error) {
    if (!(error instanceof StopError)) {
      stderr.write(`[shellcheck] ${String(error)}\n`);
      return { signal: null, status: 1 };
    }
    if (error.message !== "") {
      stderr.write(`[shellcheck] ${error.message}\n`);
    }
    return error.outcome;
  } finally {
    traps.release();
  }
}
