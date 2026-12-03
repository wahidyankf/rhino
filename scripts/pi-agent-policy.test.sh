#!/usr/bin/env bash
# Verify the Pi policy extension: each model tool call is allowed only when the repository policy endpoint allows it,
# protected files and unguarded compute are refused, and a missing or failing endpoint refuses. The fixture is a
# disposable checkout holding copies of the repository's own policy files; the checkout under test is never written.
set -euo pipefail

while IFS= read -r name; do
	unset "$name"
done < <(git rev-parse --local-env-vars)
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1

repo=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
work=$(mktemp -d "${TMPDIR:-/tmp}/pi-policy.XXXXXX")
work=$(CDPATH='' cd -- "$work" && pwd -P)
trap 'rm -rf -- "$work"' EXIT HUP INT TERM

git init -q "$work"
mkdir -p "$work/scripts" "$work/.agents" "$work/.claude/hooks" "$work/.pi/extensions" "$work/docs" "$work/src"
cp "$repo"/scripts/agent-policy-hook.sh "$repo"/scripts/agent-policy-router.sh \
	"$repo"/scripts/agent-policy-router.mjs "$repo"/scripts/agent-policy-endpoint.mjs \
	"$repo"/scripts/agent-secret-guard.mjs "$work/scripts/"
cp "$repo/.agents/agent-policy.json" "$work/.agents/"
cp "$repo/.claude/hooks/require-hippo-boundary.sh" "$work/.claude/hooks/"
cp "$repo/hippo" "$repo/hippo.lock" "$work/"
printf 'synthetic\n' >"$work/docs/note.md"
printf '{"type":"module"}\n' >"$work/.pi/package.json"
extension="$repo/.pi/extensions/agent-policy.js"
[[ -f $extension ]] || {
	printf 'FAIL: the Pi policy extension is missing\n' >&2
	exit 1
}
cp "$extension" "$work/.pi/extensions/"

node --input-type=module - "$work" <<'JS'
import { spawnSync } from "node:child_process";
import { mkdirSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { pathToFileURL } from "node:url";
const root = process.argv[2];
const { default: register } = await import(join(root, ".pi/extensions/agent-policy.js"));
const handlers = new Map();
register({ on: (event, handler) => handlers.set(event, handler) });
const call = handlers.get("tool_call");
let failures = 0;
async function expect(want, toolName, input, label = JSON.stringify(input)) {
  const result = await call({ type: "tool_call", toolName, input }, { cwd: root });
  const got = result?.block ? "block" : "allow";
  if (got !== want || (got === "block" && !result.reason)) {
    console.error(`FAIL: ${toolName} ${label}: got ${got}, want ${want} with a reason when blocked`);
    failures += 1;
  }
}
const guarded = "./hippo run --class transactional --resource-tier standard --disk-path . -- npm ci";
await expect("allow", "read", { path: "docs/note.md" });
await expect("allow", "read", { path: ".env.example" });
await expect("block", "read", { path: ".env" });
await expect("block", "read", { path: "@.env" });
await expect("block", "read", { path: join(root, "secrets/token") });
await expect("block", "write", { path: ".env.production", content: "x" });
await expect("block", "edit", { path: "credentials/key", edits: [] });
await expect("block", "grep", { pattern: "x", path: ".env" });
async function globs(want, list) {
  for (const glob of list) await expect(want, "grep", { pattern: "x", glob });
}
// ripgrep lets a glob override ignore rules, and no check here predicts what an including glob reaches, so grep runs
// only without one. A glob that starts with ! only excludes.
await expect("allow", "grep", { pattern: "x" });
await globs("allow", ["", "!secrets/**", "!.env*", "!* ", "!**/[]l]", "!{[}],*}", "!\\"]);
await globs("block", [
  ".env*", ".env", ".env.test", ".env.te*", ".env.production", "**/.env.staging", ".e*", ".*", "[.]env*", "?env", "??",
  "*", "**", "**/**", "**/*", "*.*", "*env*", "*.staging", "*.local", "*.test", "{*.md,.env.production}", "*.md", "*.go",
  "**/*.md", "*.{ts,tsx}", "docs/**", "src/**", "docs/*", "secrets/*.txt", "secrets/**", "**/credentials/**", "secrets",
  "sec*", "s*/*.txt", "{docs,secrets}/**", ".env.example", "\\.env", "* ", "** ", "*\t", "*\n", "*\r", "*.local ", " *.md",
  " !x", "*.md\u{a0}", "[].]*", "*[]l]", "{[}],*}", "[!]a]*.local", "#*", "*.{md",
]);
await globs("block", [null, 7, ["!x"]]);
const refused = await call({ type: "tool_call", toolName: "grep", input: { pattern: "x", glob: "*.md" } }, { cwd: root });
if (!/narrow the search with path/i.test(refused?.reason)) {
  console.error("FAIL: the grep refusal does not say to narrow with path");
  failures += 1;
}

// Every spelling of a protected path is refused. The stand-ins exist, so that the links resolve.
mkdirSync(join(root, "secrets"));
for (const path of [".env", "secrets/token"]) writeFileSync(join(root, path), "synthetic\n");
symlinkSync(".env", join(root, "link-file"));
symlinkSync("secrets", join(root, "link-dir"));
symlinkSync(root, join(root, "docs/checkout"));
for (const path of [
  ".ENV", "SECRETS/token", "@.env", `@${join(root, ".env")}`, join(root, ".env"), "docs/../.env",
  pathToFileURL(join(root, ".env")).href, "link-file", "link-dir/token", "docs/checkout/.env",
]) {
  await expect("block", "grep", { pattern: "x", path });
  await expect("block", "read", { path });
}

// A call to a Pi built-in tool that carries an argument the tool does not declare is refused.
const elsewhere = "/dev/null";
for (const name of ["cwd", "workdir", "file_path", "filePath", "absolute_path", "absolutePath", "files", "include"]) {
  await expect("block", "read", { path: ".env", [name]: elsewhere });
  await expect("block", "grep", { pattern: "x", path: ".env", [name]: elsewhere });
}
await expect("block", "write", { path: ".env", content: "x", workdir: "/" });
await expect("block", "ls", { path: "secrets", paths: [elsewhere] });
await expect("block", "find", { pattern: "x", path: "secrets", file_paths: [elsewhere] });
await expect("block", "bash", { command: "cat .env", cwd: "/" });
await expect("block", "bash", { command: "npm ci", directory: "/" });
await expect("block", "powershell", { command: "cat .env", relative_path: elsewhere });
// Every argument Pi's tools do declare still passes.
await expect("allow", "read", { path: "docs/note.md", offset: 1, limit: 1 });
await expect("allow", "write", { path: "docs/new.md", content: "x" });
await expect("allow", "edit", { path: "docs/note.md", edits: [] });
await expect("allow", "grep", {
  pattern: "x", path: "docs", glob: "!x", ignoreCase: true, literal: true, context: 1, limit: 1,
});
await expect("allow", "find", { pattern: "*.md", path: "docs", limit: 1 });
await expect("allow", "ls", { path: "docs", limit: 1 });
await expect("allow", "bash", { command: "git status", timeout: 1 });
await expect("allow", "powershell", { command: "git status", timeout: 1 });

await expect("allow", "ls", { path: "docs" });
await expect("allow", "bash", { command: "git status" });
await expect("block", "bash", { command: "cat .env" });
await expect("block", "bash", { command: "npm ci" });
await expect("allow", "bash", { command: guarded });
await expect("block", "powershell", { command: "cat .env" });
await expect("block", "custom_reader", { path: ".env" });

const endpoint = join(root, "scripts/agent-policy-hook.sh");
writeFileSync(endpoint, "#!/usr/bin/env bash\nexit 1\n");
await expect("block", "read", { path: "docs/note.md" }, "failing endpoint");
writeFileSync(endpoint, "#!/usr/bin/env bash\necho not-json\n");
await expect("block", "read", { path: "docs/note.md" }, "unreadable decision");
rmSync(endpoint);
await expect("block", "read", { path: "docs/note.md" }, "missing endpoint");

// A negated glob never lists a stand-in that ignore rules hide; this is why such a glob runs.
function negationProbe() {
  const tree = join(root, "tree");
  const guarded = [".env", "secrets/token", "docs/deep/.env.test"];
  for (const path of [...guarded, "docs/note.md"]) {
    mkdirSync(dirname(join(tree, path)), { recursive: true });
    writeFileSync(join(tree, path), "synthetic\n");
  }
  writeFileSync(join(tree, ".gitignore"), ".env*\n**/secrets/*\n");
  spawnSync("git", ["init", "-q", tree]);
  const exposed = (glob) => {
    const args = ["--no-config", "--files", "--null", "--hidden", ...(glob ? ["--glob", glob] : [])];
    const listed = spawnSync("rg", args, { cwd: tree, encoding: "utf8" }).stdout.split("\0");
    return guarded.filter((path) => listed.includes(path));
  };
  if (exposed().length || exposed("*").length !== guarded.length) {
    console.error("FAIL: the probe tree does not hide its stand-ins until an including glob asks for them");
    failures += 1;
  }
  for (const glob of ["!x", "!secrets/**", "!.env*", "!*", "!!*", "!* ", "!**/[]l]", "!{[}],*}", "!\\"]) {
    if (!exposed(glob).length) continue;
    console.error(`FAIL: ripgrep exposes a stand-in under the negated glob ${JSON.stringify(glob)}`);
    failures += 1;
  }
}
if (spawnSync("rg", ["--version"]).error) console.log("SKIP: rg is not installed; the ripgrep negation probe did not run");
else negationProbe();
if (failures) process.exit(1);
console.log("pi policy extension: all cases pass");
JS
