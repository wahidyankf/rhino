// Pi's binding to the repository policy endpoint, which refuses protected paths and compute without a HIPPO boundary.
// Every model tool call is checked; a call the endpoint cannot answer for is refused.
import { spawn } from "node:child_process";
import { homedir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const endpoint = fileURLToPath(
  new URL("../../scripts/agent-policy-hook.sh", import.meta.url),
);
// Names a search glob must not reach: ripgrep lets a glob override ignore rules.
const protectedNames = [
  ".env",
  ...["local", "production"].map((suffix) => `.env.${suffix}`),
];

// opened rewrites a path as Pi's tools do before they open it, so the endpoint judges the same file.
function opened(path) {
  const plain = path.replace(/\p{Zs}/gu, " ").replace(/^@/, "");
  if (plain === "~" || plain.startsWith("~/"))
    return join(homedir(), plain.slice(2));
  return plain.startsWith("file://") ? fileURLToPath(plain) : plain;
}

function braceAlternatives(glob) {
  const braces = glob.match(/\{([^{}]*)\}/);
  if (!braces) return [glob];
  const before = glob.slice(0, braces.index);
  const after = glob.slice(braces.index + braces[0].length);
  return braces[1]
    .split(",")
    .flatMap((option) => braceAlternatives(before + option + after));
}

function reachesProtectedName(glob) {
  if (glob.startsWith("!")) return false;
  return braceAlternatives(glob).some((alternative) => {
    const source = alternative
      .split("/")
      .pop()
      .replace(/[.+^$()|{}\\]/g, "\\$&")
      .replace(/\*/g, ".*")
      .replace(/\?/g, ".");
    try {
      const matcher = new RegExp(`^${source}$`, "i");
      return protectedNames.some((name) => matcher.test(name));
    } catch {
      return true;
    }
  });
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
      reachesProtectedName(input.glob)
    ) {
      return {
        block: true,
        reason:
          "Repository secret policy refuses a search glob that reaches environment files.",
      };
    }
    const tool = event.toolName === "powershell" ? "bash" : event.toolName;
    const reason = await ask(ctx.cwd, tool, input);
    return reason ? { block: true, reason } : undefined;
  });
}
