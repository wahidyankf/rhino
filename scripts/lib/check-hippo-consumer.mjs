// Enforces RHINO's HIPPO consumer, tier, and worktree contracts over one repository. The entry is
// scripts/check-hippo-consumer.mjs.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { isDeepStrictEqual } from "node:util";
import { exitStatus } from "./exit-status.mjs";

const STATUS_UNREADABLE = 2;
const STATUS_MALFORMED = 5;
// The status that git grep documents for a search that matched no line.
const STATUS_NO_MATCH = 1;
const TIERS = ["heavy", "light", "standard"];
const POLICY_SCHEMA = 3;
const LOCK_PINS = [/^version=v(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)$/u, /^commit=[\da-f]{40}$/u];
const WRAPPER_PARTS = ["HIPPO_DEFAULT_IDENTITY", "--path-format=absolute --git-common-dir"];
const RESOURCE_RULE = "docs/reference/resource-aware-development.md";
const PHRASES = [
  "`124`",
  "never-started",
  "`125`",
  "never retried",
  "protocol-mismatch",
  "Hippo repository at the commit in `hippo.lock`",
  "30 days",
];
// Runs of the space characters of the C locale, which a wrapped line puts between two words.
const SPACES = /[\t\n\v\f\r ]+/gu;
const SELF = ":(exclude)scripts/lib/check-hippo-consumer.mjs";
const UNTIERED = {
  expression: String.raw`\./hippo run --class (ephemeral|service|transactional)`,
  heading: "HIPPO commands missing --resource-tier",
  unless: "--resource-tier",
};
const NESTED = {
  expression: String.raw`\./hippo run .*-- (rtk )?p?npm (run|test)( |$)`,
  heading: "HIPPO commands double-guard package scripts",
  unless: null,
};

/** @typedef {{ write: (text: string) => unknown }} Output */

/** A broken rule: the status to end with, and what to say about it, if anything. */
class RefusalError extends Error {
  /**
   * @param {number} status - The exit status.
   * @param {string} [report] - What goes to standard error.
   */
  constructor(status, report = "") {
    super(report);
    this.name = "RefusalError";
    this.status = status;
  }
}

/**
 * @param {string} root - The repository root.
 * @param {string} name - A file in it.
 * @param {number} [status] - The status when the file cannot be read.
 * @returns {string} Its contents.
 */
function read(root, name, status = STATUS_UNREADABLE) {
  try {
    return readFileSync(path.join(root, name), "utf8");
  } catch (error) {
    throw new RefusalError(status, `check-hippo-consumer: cannot read ${path.join(root, name)}: ${String(error)}\n`);
  }
}

/**
 * Judges one JSON document. A document that cannot be judged is not a document that was judged false.
 * @param {string} root - The repository root.
 * @param {string} name - The document.
 * @param {(document: unknown) => boolean} holds - The rule over the parsed document.
 */
function checkJson(root, name, holds) {
  const text = read(root, name);
  let result;
  try {
    result = holds(JSON.parse(text));
  } catch (error) {
    throw new RefusalError(STATUS_MALFORMED, `check-hippo-consumer: cannot judge ${name}: ${String(error)}\n`);
  }
  if (!result) {
    throw new RefusalError(1);
  }
}

/**
 * @param {unknown} value - A parsed JSON value.
 * @param {string} name - A key.
 * @returns {unknown} The key's value; null for a missing key or a null document. Other values have no keys.
 */
function member(value, name) {
  if (value === null) {
    return null;
  }
  if (typeof value !== "object" || Array.isArray(value)) {
    throw new TypeError(`cannot read "${name}" of a value that is not an object`);
  }
  return Reflect.get(value, name) ?? null;
}

/**
 * @param {unknown} value - A parsed JSON value that must be an object.
 * @returns {string[]} Its keys in order.
 */
function sortedKeys(value) {
  if (value === null || typeof value !== "object") {
    throw new TypeError("a value that is not an object has no keys");
  }
  return Object.keys(value).toSorted();
}

/**
 * @param {string} root - The repository root.
 */
function checkPins(root) {
  checkJson(root, "hippo.identity.json", (identity) => {
    const schema = member(identity, "schemaVersion");
    return schema === 1 && member(identity, "source") === "rhino";
  });
  checkJson(root, "hippo.local.json.example", (policy) => {
    if (member(policy, "schemaVersion") !== POLICY_SCHEMA) {
      return false;
    }
    return isDeepStrictEqual(sortedKeys(member(member(policy, "coordination"), "tiers")), TIERS);
  });
  const lock = read(root, "hippo.lock").split("\n");
  const wrapper = read(root, "hippo");
  if (!LOCK_PINS.every((pin) => lock.some((line) => pin.test(line)))) {
    throw new RefusalError(1);
  }
  if (!WRAPPER_PARTS.every((part) => wrapper.includes(part))) {
    throw new RefusalError(1);
  }
}

/**
 * Markdown prose is wrapped at 120 columns, so a required phrase may span a line break plus a list-item indent. Each
 * phrase is matched with every run of space read as one space.
 * @param {string} root - The repository root.
 * @param {string} name - The document.
 * @param {readonly string[]} phrases - The phrases it must hold.
 */
function checkPhrases(root, name, phrases) {
  const text = read(root, name, 1).replaceAll(SPACES, " ");
  if (!phrases.every((phrase) => text.includes(phrase))) {
    throw new RefusalError(1);
  }
}

/**
 * Refuses every tracked line that matches the expression and does not carry the excusing text, and refuses to pass a
 * search that Git did not complete.
 * @param {string} root - The repository root.
 * @param {NodeJS.ProcessEnv} env - The environment of Git.
 * @param {Output} stderr - Where Git's errors go.
 * @param {typeof UNTIERED | typeof NESTED} rule - The rule over the lines.
 */
function checkCommands(root, env, stderr, { expression, heading, unless }) {
  const found = spawnSync("git", ["-C", root, "grep", "-n", "-E", expression, "--", ".", SELF], {
    encoding: "utf8",
    env,
    maxBuffer: Number.POSITIVE_INFINITY,
  });
  const status = exitStatus("git", found, stderr);
  // A Git that did not start has no output, and exitStatus has already named it.
  if (found.error === undefined) {
    stderr.write(found.stderr);
  }
  if (status !== 0 && status !== STATUS_NO_MATCH) {
    const cause = found.signal === null ? `status ${status}` : `signal ${found.signal}`;
    throw new RefusalError(
      status,
      `check-hippo-consumer: git grep ended with ${cause}, so the tracked lines were not judged\n`
    );
  }
  const lines = found.stdout.split("\n").filter((line) => line !== "" && (unless === null || !line.includes(unless)));
  if (lines.length > 0) {
    throw new RefusalError(1, `FAIL: ${heading}:\n${lines.join("\n")}\n`);
  }
}

/**
 * Checks the contracts and reports the result.
 * @param {object} options - The run's inputs and outputs.
 * @param {string} options.root - The repository root.
 * @param {NodeJS.ProcessEnv} options.env - The environment of Git.
 * @param {Output} options.stdout - Where the summary of a pass goes.
 * @param {Output} options.stderr - Where each failure goes.
 * @returns {number} The exit status.
 */
export function checkHippoConsumer({ root, env, stdout, stderr }) {
  try {
    checkPins(root);
    checkPhrases(root, RESOURCE_RULE, PHRASES);
    checkPhrases(root, "AGENTS.md", ["{repository location}/worktrees/<name>/"]);
    checkCommands(root, env, stderr, UNTIERED);
    checkCommands(root, env, stderr, NESTED);
  } catch (error) {
    if (!(error instanceof RefusalError)) {
      throw error;
    }
    stderr.write(error.message);
    return error.status;
  }
  stdout.write("PASS: Rhino Hippo consumer policy is aligned\n");
  return 0;
}
