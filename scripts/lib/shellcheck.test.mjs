// Tests for every step of the pinned ShellCheck wrapper, over a synthetic pin, archive, and download.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  accessSync,
  chmodSync,
  constants,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { runShellcheck } from "./shellcheck.mjs";
import { FakeSignals } from "./signal-source.test-support.mjs";

const MODE_EXECUTABLE = 0o755;
const STATUS_REFUSED = 125;
const STATUS_ANALYSER = 7;
const STATUS_TERMINATE = 143;
const VERSION = "v9.8.7";
const MEMBER = `shellcheck-${VERSION}/shellcheck`;
const ARCHIVE = `shellcheck-${VERSION}.linux.x86_64.tar.gz`;
const LINUX = { machine: "x86_64", system: "Linux" };
// A stand-in analyser: it reports the pinned version, and otherwise writes its arguments and directory and exits 7.
const ANALYSER = `#!/bin/sh
if [ "$1" = "--version" ]; then printf 'ShellCheck - stand-in\\nversion: 9.8.7\\n'; exit 0; fi
{ pwd; printf '%s\\n' "$@"; } >"$RECORD"
exit 7
`;

/**
 * @param {string} file - The file to wait for.
 * @returns {Promise<void>} Settled once the file exists.
 */
function appears(file) {
  return new Promise((resolve) => {
    const poll = () => (existsSync(file) ? resolve() : setImmediate(poll));
    poll();
  });
}

/**
 * @param {string} file - The file to digest.
 * @returns {string} Its SHA-256.
 */
const sha256 = (file) => createHash("sha256").update(readFileSync(file)).digest("hex");

/**
 * @param {string} file - The script to write.
 * @param {string} script - Its text.
 */
function executable(file, script) {
  mkdirSync(path.dirname(file), { recursive: true });
  writeFileSync(file, script);
  chmodSync(file, MODE_EXECUTABLE);
}

/**
 * @typedef {object} Sandbox
 * @property {string} bin - The only directory on PATH.
 * @property {NodeJS.ProcessEnv} env - The environment of the run.
 * @property {string} fetches - The arguments curl got.
 * @property {string} install - The platform's directory in the cache.
 * @property {(text: string) => void} pin - Replaces the pin.
 * @property {string} record - What the analyser wrote.
 * @property {string} release - The synthetic release archive.
 * @property {string} root - The repository root.
 * @property {(options?: Partial<Parameters<typeof runShellcheck>[0]>) => ReturnType<typeof runShellcheck>} run
 * @property {string} temporary - The TMPDIR of the run.
 * @property {{ stderr: string }} written - What the wrapper wrote.
 */

/**
 * A repository with a pin of a synthetic release, and a PATH whose curl copies that release.
 * @param {import("node:test").TestContext} t - The test that owns the sandbox.
 * @param {{ analyser?: string, curl?: string | null, member?: string }} [options] - What the release and curl do.
 * @returns {Sandbox} The sandbox.
 */
function sandbox(t, { analyser = ANALYSER, curl, member = MEMBER } = {}) {
  const root = mkdtempSync(path.join(os.tmpdir(), "shellcheck-steps-"));
  t.after(() => rmSync(root, { force: true, recursive: true }));
  executable(path.join(root, "release", member), analyser);
  const release = path.join(root, "release.tar.gz");
  execFileSync("tar", ["-czf", release, "-C", path.join(root, "release"), member]);
  const bin = path.join(root, "bin");
  mkdirSync(bin);
  // Only the tools the wrapper runs, so a case can take curl away.
  for (const tool of ["cp", "gzip", "sh", "tar"]) {
    symlinkSync(execFileSync("sh", ["-c", `command -v ${tool}`], { encoding: "utf8" }).trim(), path.join(bin, tool));
  }
  if (curl !== null) {
    executable(
      path.join(bin, "curl"),
      curl ?? '#!/bin/sh\nprintf "%s\\n" "$@" >>"$FETCHES"\nshift 4\ncp "$RELEASE" "$1"\n'
    );
  }
  const temporary = path.join(root, "tmp");
  mkdirSync(temporary);
  /**
   * @param {string} text - The new contents of the pin.
   * @returns {void} Nothing; the pin is replaced.
   */
  const pin = (text) => writeFileSync(path.join(root, "shellcheck.lock"), text);
  pin(`# comment=ignored\nversion=${VERSION}\nlinux.x86_64=${sha256(release)}\n`);
  const record = path.join(root, "record");
  const fetches = path.join(root, "fetches");
  const install = path.join(root, ".cache", "shellcheck", VERSION, "linux.x86_64");
  const written = { stderr: "" };
  const env = { FETCHES: fetches, PATH: bin, RECORD: record, RELEASE: release, TMPDIR: temporary };
  /**
   * @param {Partial<Parameters<typeof runShellcheck>[0]>} [options] - What differs from a Linux run.
   * @returns {ReturnType<typeof runShellcheck>} How the wrapper ended.
   */
  const run = (options = {}) =>
    runShellcheck({
      args: ["--flag", "a.sh"],
      env,
      platform: LINUX,
      root,
      signals: new FakeSignals(),
      stderr: { write: (text) => (written.stderr += String(text)) },
      ...options,
    });
  return { bin, env, fetches, install, pin, record, release, root, run, temporary, written };
}

/**
 * @param {ReturnType<typeof sandbox>} fixture - The sandbox to run.
 * @param {string} message - The refusal the run must make.
 * @param {Partial<Parameters<typeof runShellcheck>[0]>} [options] - What differs from a Linux run.
 */
async function refuses(fixture, message, options) {
  fixture.written.stderr = "";
  assert.deepEqual(await fixture.run(options), { signal: null, status: STATUS_REFUSED });
  assert.equal(fixture.written.stderr, `[shellcheck] ${message}\n`);
  assert.ok(!existsSync(fixture.record), "the analyser ran before the refusal");
}

await test("the first run fetches, verifies, and runs the pinned analyser; the next run reuses the archive", async (t) => {
  const fixture = sandbox(t);
  assert.deepEqual(await fixture.run(), { signal: null, status: STATUS_ANALYSER });
  assert.equal(readFileSync(fixture.record, "utf8"), `${process.cwd()}\n--flag\na.sh\n`);
  const fetched = readFileSync(fixture.fetches, "utf8").split("\n");
  assert.deepEqual(
    fetched.slice(0, -1).filter((argument) => !argument.startsWith(fixture.temporary)),
    ["-fsSL", "--retry", "2", "-o", `https://github.com/koalaman/shellcheck/releases/download/${VERSION}/${ARCHIVE}`]
  );
  accessSync(path.join(fixture.install, "shellcheck"), constants.X_OK);
  assert.deepEqual(readdirSync(fixture.install).toSorted(), ["shellcheck", ARCHIVE].toSorted());
  assert.deepEqual(readdirSync(fixture.temporary), []);
  rmSync(fixture.fetches);
  // A changed executable is derived from the verified archive again.
  writeFileSync(path.join(fixture.install, "shellcheck"), "#!/bin/sh\nexit 0\n");
  assert.deepEqual(await fixture.run(), { signal: null, status: STATUS_ANALYSER });
  assert.deepEqual(await fixture.run(), { signal: null, status: STATUS_ANALYSER });
  assert.ok(!existsSync(fixture.fetches));
});

await test("each platform the pin can name takes its own target, and every other platform is refused", async (t) => {
  await Promise.all(
    [
      ["Darwin", "arm64", "the pin declares an invalid digest for darwin.aarch64"],
      ["Darwin", "x86_64", "the pin declares an invalid digest for darwin.x86_64"],
      ["Linux", "aarch64", "the pin declares an invalid digest for linux.aarch64"],
      ["Linux", "amd64", "the pin declares an invalid digest for linux.x86_64"],
      ["Windows_NT", "x86_64", "there is no pinned ShellCheck for this operating system"],
      ["Linux", "riscv64", "there is no pinned ShellCheck for this architecture"],
    ].map(async ([system = "", machine = "", message = ""]) => {
      const fixture = sandbox(t);
      const targets = ["darwin.aarch64", "darwin.x86_64", "linux.aarch64", "linux.x86_64"];
      fixture.pin([`version=${VERSION}`, ...targets.map((target) => `${target}=short`), ""].join("\n"));
      await refuses(fixture, message, { platform: { machine, system } });
    })
  );
});

await test("the host's own platform is used when none is given", async (t) => {
  const fixture = sandbox(t);
  fixture.pin(`version=${VERSION}\n`);
  assert.deepEqual(await fixture.run({ platform: undefined }), { signal: null, status: STATUS_REFUSED });
  assert.match(fixture.written.stderr, /^\[shellcheck\] the pin declares no (?:darwin|linux)\.(?:aarch64|x86_64)\n$/u);
});

await test("a pin that is missing, incomplete, repeated, or malformed is refused", async (t) => {
  await Promise.all(
    [
      ["", "the pin declares no version"],
      ["version=\n", "the pin declares no version"],
      [`version=${VERSION}\nversion=${VERSION}\n`, "the pin declares version more than once"],
      ["version=latest\n", "the pin declares an invalid stable version"],
      ["version\n", "the pin declares an invalid stable version"],
      [`version=${VERSION}\n`, "the pin declares no linux.x86_64"],
    ].map(async ([text = "", message = ""]) => {
      const fixture = sandbox(t);
      fixture.pin(text);
      await refuses(fixture, message);
    })
  );
  const unpinned = sandbox(t);
  rmSync(path.join(unpinned.root, "shellcheck.lock"));
  await refuses(unpinned, "there is no pin at shellcheck.lock, and an unpinned analyser is not a gate");
});

await test("a download that cannot be made, or is not the pinned one, is refused and leaves nothing", async (t) => {
  const absent = sandbox(t, { curl: null });
  await refuses(absent, "curl is required to install the pinned ShellCheck");
  const failing = sandbox(t, { curl: '#!/bin/sh\necho "stand-in curl" >&2\nexit 22\n' });
  assert.deepEqual(await failing.run(), { signal: null, status: STATUS_REFUSED });
  assert.equal(
    failing.written.stderr,
    "stand-in curl\n[shellcheck] the pinned ShellCheck could not be fetched, " +
      "and this wrapper will not fall back to an unpinned one\n"
  );
  const other = sandbox(t);
  other.pin(`version=${VERSION}\nlinux.x86_64=${"0".repeat(sha256(other.release).length)}\n`);
  await refuses(other, "the fetched archive does not match the pinned digest for linux.x86_64");
  for (const fixture of [absent, failing, other]) {
    assert.ok(!existsSync(path.join(fixture.install, ARCHIVE)));
    assert.deepEqual(readdirSync(fixture.temporary), []);
  }
});

await test("an archive without the analyser, or with another version of it, is refused", async (t) => {
  const empty = sandbox(t, { member: "shellcheck-v0.0.0/other" });
  assert.deepEqual(await empty.run(), { signal: null, status: STATUS_REFUSED });
  assert.ok(empty.written.stderr.endsWith(`[shellcheck] the pinned archive does not carry ${MEMBER}\n`));
  await Promise.all(
    [
      "#!/bin/sh\necho 'version: 1.2.3'\n",
      "#!/bin/sh\necho 'version:'\n",
      "#!/bin/sh\necho 'version: 9.8.7'\nexit 1\n",
    ].map((analyser) =>
      refuses(sandbox(t, { analyser }), "the pinned executable reports a version the pin does not name")
    )
  );
});

await test("an archive or an executable that changes right after it is installed is refused", async (t) => {
  await Promise.all(
    [
      [ARCHIVE, "the published archive for linux.x86_64 did not verify immediately after installation"],
      ["shellcheck", "the extracted ShellCheck did not verify immediately after extraction"],
    ].map(async ([changed = "", message = ""]) => {
      const fixture = sandbox(t);
      /**
       * Another writer changes the installed file between its installation and its check.
       * @param {string} file - The file to digest.
       * @returns {string} Its digest, or another one for the changed file.
       */
      const digest = (file) => {
        if (file === path.join(fixture.install, changed)) {
          return "changed";
        }
        return existsSync(file) ? sha256(file) : "";
      };
      await refuses(fixture, message, { digest });
    })
  );
});

await test("an archive that cannot be extracted a second time is refused", async (t) => {
  const fixture = sandbox(t);
  const tar = path.join(fixture.bin, "tar");
  const real = execFileSync("sh", ["-c", "command -v tar"], { encoding: "utf8" }).trim();
  rmSync(tar);
  // The first extraction, which only digests the analyser, succeeds; the second fails.
  executable(tar, `#!/bin/sh\nif [ -e "$0.used" ]; then exit 2; fi\n: >"$0.used"\nexec ${real} "$@"\n`);
  await refuses(fixture, "the pinned archive could not be extracted");
  assert.deepEqual(readdirSync(fixture.install), [ARCHIVE]);
});

await test("a step of the install that fails is an error, not a pass", async (t) => {
  const fixture = sandbox(t);
  // The install directory's parent is a file, so the directory cannot be made.
  mkdirSync(path.join(fixture.root, ".cache", "shellcheck"), { recursive: true });
  writeFileSync(path.join(fixture.root, ".cache", "shellcheck", VERSION), "a file\n");
  assert.deepEqual(await fixture.run(), { signal: null, status: 1 });
  assert.match(fixture.written.stderr, /^\[shellcheck\] .+\n$/u);
  assert.deepEqual(readdirSync(fixture.temporary), []);
});

await test("a relative cache is used as given", async (t) => {
  const fixture = sandbox(t);
  const cache = path.relative(process.cwd(), path.join(fixture.root, "elsewhere"));
  // An unset TMPDIR stages the download under /tmp.
  assert.deepEqual(await fixture.run({ env: { ...fixture.env, SHELLCHECK_INSTALL_CACHE: cache, TMPDIR: undefined } }), {
    signal: null,
    status: STATUS_ANALYSER,
  });
  assert.ok(existsSync(path.join(cache, VERSION, "linux.x86_64", ARCHIVE)));
});

await test("a signal during the download removes the staging directory and ends the wrapper by it", async (t) => {
  const signals = new FakeSignals();
  const fixture = sandbox(t);
  const running = fixture.run({ signals });
  signals.emit("SIGTERM");
  assert.deepEqual(await running, { signal: "SIGTERM", status: STATUS_TERMINATE });
  assert.deepEqual(readdirSync(fixture.temporary), []);
  assert.ok(!existsSync(fixture.record));
  assert.equal(signals.count("SIGTERM"), 0);
});

await test("a signal reaches the running analyser, and the wrapper ends as the analyser does", async (t) => {
  const analyser = `#!/bin/sh
if [ "$1" = "--version" ]; then echo 'version: 9.8.7'; exit 0; fi
: >"$RECORD"
exec sleep 30
`;
  const signals = new FakeSignals();
  const fixture = sandbox(t, { analyser });
  symlinkSync("/bin/sleep", path.join(fixture.bin, "sleep"));
  const running = fixture.run({ signals });
  await appears(fixture.record);
  signals.emit("SIGINT");
  assert.deepEqual(await running, { signal: "SIGINT", status: 130 });
});
