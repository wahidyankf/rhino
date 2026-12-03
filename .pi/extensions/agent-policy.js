// Pi's binding to the repository policy endpoint, which refuses protected paths and compute without a HIPPO boundary.
// Every model tool call is checked; a call the endpoint cannot answer for is refused.
import { spawn } from "node:child_process";
import { readdirSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const endpoint = fileURLToPath(
  new URL("../../scripts/agent-policy-hook.sh", import.meta.url),
);
// opened rewrites a path as Pi's tools do before they open it, so the endpoint judges the same file.
function opened(path) {
  const plain = path.replace(/\p{Zs}/gu, " ").replace(/^@/, "");
  if (plain === "~" || plain.startsWith("~/"))
    return join(homedir(), plain.slice(2));
  return plain.startsWith("file://") ? fileURLToPath(plain) : plain;
}

// The names .agents/agent-policy.json protects; the extension's test fails when the two differ.
const protectedDirectories = ["secrets", "credentials"];
const isProtectedDirectory = (name) =>
  protectedDirectories.includes(name.toLowerCase());
const isEnvironmentFile = (name) =>
  /^\.env/i.test(name) && name.toLowerCase() !== ".env.example";
// Conventional environment file names, to judge a segment that starts with a wildcard.
const environmentNames = [
  ".env",
  ...[
    "local",
    "development",
    "dev",
    "test",
    "testing",
    "staging",
    "stage",
    "production",
    "prod",
    "ci",
    "docker",
    "secret",
    "vault",
    "backup",
    "bak",
    "override",
  ].map((suffix) => `.env.${suffix}`),
];
const entryLimit = 100000;
// A glob is judged only when it is plain: ASCII letters, digits, _ . - * ? , / and balanced, unnested braces.
// ripgrep reads whitespace, classes, and escapes in ways that this guard does not repeat, so it refuses them.
const plainGlob = /^(?:[A-Za-z0-9_.*?,/-]|\{[A-Za-z0-9_.*?,/-]*\})+$/;
const braceLimit = 4;

function braceAlternatives(glob) {
  const braces = glob.match(/\{([^{}]*)\}/);
  if (!braces) return [glob];
  const before = glob.slice(0, braces.index);
  const after = glob.slice(braces.index + braces[0].length);
  return braces[1]
    .split(",")
    .flatMap((option) => braceAlternatives(before + option + after));
}

// expression reads an expanded plain glob at least as widely as ripgrep does. ripgrep's ? is one byte, so here it
// counts as any run of a name's characters.
function expression(glob) {
  const source = glob.replace(/\*\*\/|\/\*\*$|\*\*|\*|\?|\./g, (token) => {
    if (token === "**/") return "(?:.*/)?";
    if (token === "/**") return "/.*";
    if (token === "**") return ".*";
    return token === "." ? "\\." : "[^/]*";
  });
  return new RegExp(`^${source}$`, "is");
}

const couldName = (segment, names) =>
  names.some((name) => expression(segment).test(name));
const couldNameEnvironmentFile = (segment) =>
  segment.toLowerCase() !== ".env.example" &&
  (isEnvironmentFile(segment.split(/[*?]/)[0]) ||
    couldName(segment, environmentNames));

// refusedByName: whether the glob's own text could name a protected file or directory. A last segment of ** under a
// named directory names only that directory; what it holds is judged on disk.
function refusedByName(glob) {
  const segments = glob.split("/").filter((part) => part && part !== ".");
  const last = segments.pop();
  if (!last) return true;
  const directories = segments.filter((part) => part !== "**");
  if (directories.some((part) => couldName(part, protectedDirectories)))
    return true;
  if (last === "**") return directories.length === 0;
  return (
    couldNameEnvironmentFile(last) || couldName(last, protectedDirectories)
  );
}

// reachesProtectedFile: whether the glob matches a protected file that exists under the searched directory. ripgrep
// follows no symbolic link, and neither does this walk.
function reachesProtectedFile(globs, cwd, base) {
  if (!statSync(base, { throwIfNoEntry: false })?.isDirectory()) return false;
  const matchers = globs.map((glob) => ({
    byName: !glob.includes("/"),
    pattern: expression(glob.replace(/^\//, "")),
  }));
  const pending = [base];
  let entries = 0;
  while (pending.length) {
    const directory = pending.pop();
    for (const entry of readdirSync(directory, { withFileTypes: true })) {
      if (++entries > entryLimit) return true;
      const path = join(directory, entry.name);
      if (entry.isDirectory()) {
        if (entry.name !== ".git") pending.push(path);
        continue;
      }
      const seen = relative(cwd, path);
      if (
        !isEnvironmentFile(entry.name) &&
        !seen.split("/").slice(0, -1).some(isProtectedDirectory)
      )
        continue;
      const candidates = [seen, relative(base, path)];
      const matched = matchers.some(({ byName, pattern }) =>
        byName
          ? pattern.test(entry.name)
          : candidates.some((candidate) => pattern.test(candidate)),
      );
      if (matched) return true;
    }
  }
  return false;
}

// refusedGlob: ripgrep lets a glob override ignore rules, so a search glob must not reach a protected file. A glob
// that starts with ! only excludes: ripgrep then lists nothing that it would not list without it. A glob that is not
// plain, and a search that cannot be judged, is refused.
export function refusedGlob(glob, cwd, path = ".") {
  if (glob.startsWith("!")) return false;
  if (!plainGlob.test(glob) || glob.split("{").length > braceLimit + 1)
    return true;
  try {
    const globs = braceAlternatives(glob);
    return (
      globs.some(refusedByName) ||
      reachesProtectedFile(globs, cwd, resolve(cwd, path))
    );
  } catch {
    return true;
  }
}

// ask resolves with why the endpoint refuses the call, or "" when it may run.
function ask(cwd, tool, input) {
  const refused = "Repository policy could not answer; tool refused.";
  return new Promise((resolve) => {
    const child = spawn("/bin/bash", [endpoint], {
      stdio: ["pipe", "pipe", "ignore"],
      timeout: 30000,
    });
    let output = "";
    child.stdout.on("data", (chunk) => (output += chunk));
    child.stdin.on("error", () => resolve(refused));
    child.once("error", () => resolve(refused));
    child.once("close", (code) => {
      if (code !== 0) return resolve(refused);
      if (!output.trim()) return resolve("");
      try {
        const decision = JSON.parse(output).hookSpecificOutput;
        if (decision.permissionDecision === "allow") return resolve("");
        resolve(decision.permissionDecisionReason || refused);
      } catch {
        resolve(refused);
      }
    });
    child.stdin.end(
      JSON.stringify({ cwd, tool_name: tool, tool_input: input }),
    );
  });
}

export default function (pi) {
  pi.on("tool_call", async (event, ctx) => {
    const input = { ...event.input };
    if (typeof input.path === "string") input.path = opened(input.path);
    if (
      event.toolName === "grep" &&
      typeof input.glob === "string" &&
      refusedGlob(input.glob, ctx.cwd, input.path)
    ) {
      return {
        block: true,
        reason:
          "Repository secret policy refuses a search glob that could reach environment or secret files. " +
          "Use plain ASCII that names a directory or an ordinary file type, or drop the glob.",
      };
    }
    const tool = event.toolName === "powershell" ? "bash" : event.toolName;
    const reason = await ask(ctx.cwd, tool, input);
    return reason ? { block: true, reason } : undefined;
  });
}
