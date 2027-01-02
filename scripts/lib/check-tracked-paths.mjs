// Refuses a forbidden path anywhere in the Git index. `env validate` judges the changes staged against HEAD, and a
// pull-request checkout stages nothing, so it is shown the whole index instead: a copy of it beside an empty Git
// directory, where every path is new. The patterns stay in `environment.staged` in repo-config.yml. Only names are
// judged; no file is opened for them. The entry is scripts/check-tracked-paths.mjs.
import { closeSync, copyFileSync, mkdtempSync, openSync, readFileSync, rmSync, writeSync } from "node:fs";
import path from "node:path";
import { runChild, trapSignals } from "./child-process.mjs";
import { signalStatus } from "./exit-status.mjs";

// `allowed` takes exact paths only, so the one template each consumer may keep leaves the copy first. A template in a
// protected folder stays, as the agent policy protects the whole folder.
const TEMPLATES = [
  ":(glob)**/.env.example",
  ":(exclude,glob,icase)**/secrets/**",
  ":(exclude,glob,icase)**/credentials/**",
];
const JUDGED = /checked [1-9]\d* /u;

/** @typedef {import("./child-process.mjs").Output} Output */
/** @typedef {import("./child-process.mjs").ChildResult} ChildResult */

/**
 * @typedef {object} Steps
 * @property {(command: string, args: readonly string[], options?: object) => Promise<ChildResult>} run - Runs one step.
 * @property {(args: readonly string[], options?: object) => Promise<Buffer>} git - Runs Git, which must succeed.
 */

/** A step that ended the run, with the status to end with. */
class StopError extends Error {
  /** @param {number} status - The exit status. */
  constructor(status) {
    super("stop");
    this.name = "StopError";
    this.status = status;
  }
}

/**
 * @param {string} root - The repository root.
 * @param {NodeJS.ProcessEnv} env - The environment of the run.
 * @param {Output} stderr - Where each step's errors go.
 * @param {ReturnType<typeof trapSignals>} traps - The signals that end the run.
 * @returns {Steps} The runners of a step and of a Git step.
 */
function steps(root, env, stderr, traps) {
  /**
   * Runs one step. A signal ends the run: going on after it would judge a state that nobody asked for.
   * @param {string} command - The program.
   * @param {readonly string[]} args - Its arguments.
   * @param {Partial<Parameters<typeof runChild>[2]>} [options] - How it runs.
   * @returns {Promise<ChildResult>} The result, whatever its status.
   */
  const run = async (command, args, options = {}) => {
    const result = await runChild(command, args, { cwd: root, env, stderr, ...options });
    if (traps.received() !== null) {
      throw new StopError(result.status);
    }
    return result;
  };
  /**
   * @param {readonly string[]} args - The Git arguments.
   * @param {Partial<Parameters<typeof runChild>[2]>} [options] - How Git runs.
   * @returns {Promise<Buffer>} Git's standard output, when it succeeds.
   */
  const git = async (args, options) => {
    const { status, stdout } = await run("git", args, options);
    if (status !== 0) {
      throw new StopError(status);
    }
    return stdout;
  };
  return { git, run };
}

/**
 * @param {Buffer} output - What a command printed.
 * @returns {string} The text without its last line breaks, as a shell's command substitution reads it.
 */
function lines(output) {
  return output.toString("utf8").replace(/\n+$/u, "");
}

/**
 * Copies the index, leaves out the allowed templates, and judges the copy with the repository's own policy.
 * @param {string} root - The repository root.
 * @param {NodeJS.ProcessEnv} env - The environment of the run.
 * @param {string} scratch - The directory that holds the copy and the empty Git directory.
 * @param {{ index: string, stderr: Output, stdout: Output, tracked: string }} state - What the run knows.
 * @param {Steps} step - The runners of each step.
 * @returns {Promise<number>} The exit status.
 */
async function judge(root, env, scratch, { index, stderr, stdout, tracked }, { git, run }) {
  const copy = path.join(scratch, "index");
  copyFileSync(path.resolve(root, index), copy);
  const local = lines(await git(["rev-parse", "--local-env-vars"])).split("\n");
  const clean = Object.fromEntries(Object.entries(env).filter(([name]) => !local.includes(name)));
  const staged = { ...clean, GIT_INDEX_FILE: copy };
  const templates = await run("git", ["ls-files", "-z", "--", ...TEMPLATES], { env: staged });
  const removal = await run("git", ["update-index", "-z", "--force-remove", "--stdin"], {
    env: staged,
    input: templates.stdout,
  });
  // As a pipeline under pipefail: the last step that failed gives the status.
  const pipeline = removal.status || templates.status;
  if (pipeline !== 0) {
    return pipeline;
  }
  const empty = path.join(scratch, "empty");
  await git(["init", "-q", empty], { env: clean });
  const reportFile = path.join(scratch, "report");
  const handle = openSync(reportFile, "w");
  /**
   * @param {string | Buffer} text - What to add to the report.
   * @returns {number} The bytes written.
   */
  const toReport = (text) => writeSync(handle, String(text));
  let validation;
  try {
    validation = await run("go", ["run", "./cmd/rhino", "env", "validate"], {
      env: { ...staged, GIT_DIR: path.join(empty, ".git"), GIT_WORK_TREE: root },
      // A program that cannot start is named in the report, where its own errors would be.
      stderr: { write: toReport },
      stdio: ["inherit", handle, handle],
    });
  } finally {
    closeSync(handle);
  }
  const report = lines(readFileSync(reportFile));
  stdout.write(`${report}\n`);
  if (validation.status !== 0) {
    return validation.status;
  }
  // A pass that judged nothing is no pass while the index tracks files.
  if (tracked !== "" && !JUDGED.test(report)) {
    stderr.write("[tracked-paths] the guard judged no file of a non-empty index\n");
    return 1;
  }
  return 0;
}

/**
 * Judges the whole index of the repository.
 * @param {object} options - The run's inputs and outputs.
 * @param {string} options.root - The repository root.
 * @param {NodeJS.ProcessEnv} options.env - The environment of the run; a hook names the index it is committing here.
 * @param {Output} options.stdout - Where RHINO's report goes.
 * @param {Output} options.stderr - Where each problem goes.
 * @param {import("./child-process.mjs").SignalSource} [options.signals] - The emitter of HUP, INT, and TERM.
 * @returns {Promise<number>} The exit status; 128 plus the signal's number when a signal ended the run.
 */
export async function checkTrackedPaths({ root, env, stdout, stderr, signals }) {
  const traps = trapSignals(signals);
  const step = steps(root, env, stderr, traps);
  let scratch = null;
  let status;
  try {
    // Read the index path before clearing Git's variables.
    const index = lines(await step.git(["rev-parse", "--git-path", "index"]));
    const tracked = lines(await step.git(["ls-files"]));
    const temporary = env.TMPDIR ?? "";
    scratch = mkdtempSync(path.join(temporary === "" ? "/tmp" : temporary, "tracked-paths."));
    status = await judge(root, env, scratch, { index, stderr, stdout, tracked }, step);
  } catch (error) {
    if (error instanceof StopError) {
      ({ status } = error);
    } else {
      stderr.write(`tracked-paths: ${String(error)}\n`);
      status = 1;
    }
  } finally {
    if (scratch !== null) {
      rmSync(scratch, { force: true, recursive: true });
    }
    traps.release();
  }
  const signal = traps.received();
  return signal === null ? status : signalStatus(signal);
}
