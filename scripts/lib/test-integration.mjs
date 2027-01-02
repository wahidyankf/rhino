// The integration gate: the tagged suites (-tags integration) over every authored package, with -race, as the
// test:integration target. The suites may use the real host (git, symlinks, processes) but never the network (C21).
// The entry is scripts/test-integration.mjs.
//
// Network denial: the run goes into a fresh network namespace when the host allows one. A host that refuses the
// namespace prints the refusal and the suites run without it; the denial is never silently skipped.
import { runChild, trapSignals } from "./child-process.mjs";
import { signalStatus } from "./exit-status.mjs";

// The variables that would point Git at another repository than the checkout under test.
const GIT_VARIABLES = new Set([
  "GIT_DIR",
  "GIT_WORK_TREE",
  "GIT_INDEX_FILE",
  "GIT_OBJECT_DIRECTORY",
  "GIT_ALTERNATE_OBJECT_DIRECTORIES",
  "GIT_COMMON_DIR",
  "GIT_NAMESPACE",
  "GIT_PREFIX",
]);
const DENIAL = ["unshare", "-rn"];
const SUITES = [
  "go",
  "test",
  "-race",
  "-count=1",
  "-tags",
  "integration",
  "./cmd/...",
  "./internal/...",
  "./scripts/...",
  "./tests/bdd/...",
];

/** @typedef {import("./child-process.mjs").Output} Output */
/** @typedef {import("./child-process.mjs").Outcome} Outcome */

/**
 * Runs a program that gets each HUP, INT, or TERM the run receives meanwhile.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {ReturnType<typeof trapSignals>} traps - The signals of the run.
 * @param {Parameters<typeof runChild>[2]} options - How it runs.
 * @returns {ReturnType<typeof runChild>} How it ended.
 */
function forwarded([program = "", ...args], traps, options) {
  return runChild(program, args, { ...options, onStart: (child) => traps.forwardTo(child) });
}

/**
 * @param {ReturnType<typeof trapSignals>} traps - The signals of the run.
 * @param {{ cwd: string, env: NodeJS.ProcessEnv, stderr: Output, stdout: Output }} options - The run's surroundings.
 * @returns {Promise<Outcome>} How the probe or the suites ended.
 */
async function suites(traps, { cwd, env, stderr, stdout }) {
  let reason = "";
  const probe = await forwarded([...DENIAL, "true"], traps, {
    cwd,
    env,
    stderr: { write: (chunk) => (reason += String(chunk)) },
  });
  if (traps.received() !== null) {
    return probe;
  }
  const denied = probe.status === 0;
  if (denied) {
    stdout.write(`network denial: integration suites run under: ${DENIAL.join(" ")}\n`);
  } else {
    const said = `${reason}${String(probe.stdout)}`.replace(/\n+$/u, "");
    stderr.write(`network denial: unavailable here, ${DENIAL.join(" ")} refused: ${said}\n`);
    stderr.write("network denial: integration suites run without it\n");
  }
  const command = denied ? [...DENIAL, ...SUITES] : SUITES;
  stdout.write(`+ ${command.join(" ")}\n`);
  return forwarded(command, traps, { cwd, env, stderr, stdio: "inherit" });
}

/**
 * Runs the integration suites of a checkout.
 * @param {object} options - The run's inputs and outputs.
 * @param {string} options.root - The repository root.
 * @param {NodeJS.ProcessEnv} options.env - The environment of the run.
 * @param {Output} options.stdout - Where the denial and the command are named.
 * @param {Output} options.stderr - Where a refusal of the denial is named.
 * @param {import("./child-process.mjs").SignalSource} [options.signals] - The emitter of HUP, INT, and TERM.
 * @returns {Promise<Outcome>} How the run ended: as the suites ended, or by the signal that stopped it.
 */
export async function runTestIntegration({ root, env, stdout, stderr, signals }) {
  const traps = trapSignals(signals);
  const clean = Object.fromEntries(Object.entries(env).filter(([name]) => !GIT_VARIABLES.has(name)));
  try {
    const { signal, status } = await suites(traps, { cwd: root, env: clean, stderr, stdout });
    const received = traps.received();
    return received === null ? { signal, status } : { signal: received, status: signalStatus(received) };
  } finally {
    traps.release();
  }
}
