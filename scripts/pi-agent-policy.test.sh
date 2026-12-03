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
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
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
// ripgrep lets a glob override ignore rules, so a glob that could name a protected file or directory is refused,
// whether or not such a file exists yet.
await globs("block", [
  ".env*", ".env", ".env.test", ".env.te*", ".env.production", "**/.env.staging", ".e*", ".*", "[.]env*", "?env",
  "*", "**", "**/**", "**/*", "*.*", "*env*", "*.staging", "*.local", "*.test", "{*.md,.env.production}",
  "secrets/*.txt", "secrets/**", "**/secrets/*.md", "**/credentials/**", "secrets", "credentials", "sec*",
  "s*/*.txt", "*/notes.md", "{docs,secrets}/**", "docs/*", "docs/secrets/**", "\\.env", "",
]);
await globs("allow", [
  ".env.example", "**/*.md", "*.md", "*.go", "*.{ts,tsx}", "docs/**", "src/**", "{docs,src}/**", "src/**/*.go",
  ".github/**", "docs/*.md", "*_test.go", ".editorconfig", "env*", "!secrets/**", "!.env*",
]);
await expect("allow", "grep", { pattern: "x" });

// A name that no rule can foresee is judged against the files that exist.
function present(path) {
  mkdirSync(join(root, path, ".."), { recursive: true });
  writeFileSync(join(root, path), "synthetic\n");
  return () => rmSync(join(root, path));
}
let remove = present("docs/deep/.env.test");
await globs("block", ["docs/**", "{src,docs}/**", "docs/**/*test"]);
await globs("allow", ["src/**", "docs/*.md", "**/*.md"]);
await expect("block", "grep", { pattern: "x", path: "docs", glob: "deep/**" });
await expect("allow", "grep", { pattern: "x", path: "src", glob: "**/*.md" });
remove();
await globs("allow", ["docs/**"]);
remove = present("app/.env.custom");
await globs("block", ["*.custom", "app/**", "**/*custom"]);
remove();
remove = present("docs/secrets/notes.md");
await globs("block", ["**/*.md", "*.md", "docs/**"]);
await globs("allow", ["*.go", "src/**"]);
remove();
await globs("allow", ["**/*.md", "*.custom"]);

// The extension mirrors the protected names of the repository policy; a change there must reach it.
const policy = JSON.parse(readFileSync(join(root, ".agents/agent-policy.json"), "utf8"));
const mirrored = ["**/.env*", "**/secrets/**", "**/credentials/**"];
if (JSON.stringify(policy.protected_paths) !== JSON.stringify(mirrored)) {
  console.error("FAIL: the protected paths changed; update the Pi extension's glob guard and this test");
  failures += 1;
}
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
if (failures) process.exit(1);
console.log("pi policy extension: all cases pass");
JS
