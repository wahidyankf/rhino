#!/usr/bin/env bash
# Behaviour of the adapter generation hooks: the script never fails its caller, holds one HIPPO boundary, and every
# declared Git, install, and session-start binding reaches it. Each case runs in a fixture it creates and removes, with
# stub `hippo` and `go` programs, so nothing is built and the checkout is never written.
set -euo pipefail

# Git hooks export selectors; drop them before any fixture Git operation.
while IFS= read -r name; do
	unset "$name"
done < <(git rev-parse --local-env-vars)

repo=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
work=$(mktemp -d "${TMPDIR:-/tmp}/generate-adapters.XXXXXX")
work=$(CDPATH='' cd -- "$work" && pwd -P)
trap 'rm -rf -- "$work"' EXIT HUP INT TERM
unset CI HIPPO_SESSION
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1
failures=0
fail() {
	printf 'FAIL: %s\n' "$1" >&2
	failures=$((failures + 1))
}

root="$work/checkout"
mkdir -p "$root/scripts" "$work/bin" "$work/elsewhere"
git init -q "$root"
cp "$repo/scripts/generate-local-adapters.sh" "$root/scripts/"
cat >"$root/hippo" <<'STUB'
#!/usr/bin/env bash
printf 'hippo %s\n' "$*" >>"$STUB_LOG"
printf 'cwd %s\ngitdir %s\n' "$(pwd -P)" "${GIT_DIR:-unset}" >>"$STUB_LOG"
echo "stub noise on stdout"
echo "stub noise on stderr" >&2
exit "${STUB_STATUS:-0}"
STUB
cat >"$work/bin/go" <<'STUB'
#!/usr/bin/env bash
printf 'go %s\n' "$*" >>"$STUB_LOG"
exit "${STUB_STATUS:-0}"
STUB
chmod +x "$root/hippo" "$work/bin/go"
export PATH="$work/bin:$PATH" STUB_LOG="$work/log"

command_line='run ./cmd/rhino harness adapters generate --local'
boundary="hippo run --class ephemeral --resource-tier standard --disk-path . -- go $command_line"
status=0
# run_script [env-assignment...]: run the script from outside the checkout and keep its status and streams.
run_script() {
	: >"$STUB_LOG"
	status=0
	(cd "$work/elsewhere" && env "$@" bash "$root/scripts/generate-local-adapters.sh") \
		>"$work/stdout" 2>"$work/stderr" || status=$?
}
silent_success() {
	[[ $status == 0 ]] || fail "$1: exit $status, want 0"
	[[ ! -s "$work/stdout" ]] || fail "$1: wrote to stdout"
	[[ ! -s "$work/stderr" ]] || fail "$1: wrote to stderr"
}
one_warning() {
	[[ $status == 0 ]] || fail "$1: exit $status, want 0"
	[[ ! -s "$work/stdout" ]] || fail "$1: wrote to stdout"
	[[ $(wc -l <"$work/stderr" | tr -d ' ') == 1 ]] || fail "$1: want exactly one stderr line"
	grep -q '^warning: ' "$work/stderr" || fail "$1: stderr is not a warning"
}

run_script
silent_success 'success'
grep -Fxq -- "$boundary" "$STUB_LOG" || fail 'success: generation did not run under one HIPPO boundary'
grep -Fxq -- "cwd $root" "$STUB_LOG" || fail 'success: generation did not run at the checkout root'

run_script STUB_STATUS=124
one_warning 'deferred or failed generation'

run_script GIT_DIR="$work/elsewhere" GIT_INDEX_FILE="$work/elsewhere/index"
silent_success 'inside a Git hook'
grep -Fxq 'gitdir unset' "$STUB_LOG" || fail 'inside a Git hook: Git selectors reached generation'

run_script HIPPO_SESSION=outer
silent_success 'inside a boundary'
grep -Fxq -- "go $command_line" "$STUB_LOG" || fail 'inside a boundary: generation did not run'
! grep -q '^hippo ' "$STUB_LOG" || fail 'inside a boundary: a second HIPPO boundary was opened'

run_script CI=true
silent_success 'in CI'
[[ ! -s "$STUB_LOG" ]] || fail 'in CI: generation ran'

mv "$root/hippo" "$work/hippo.saved"
run_script
one_warning 'missing wrapper'
mv "$work/hippo.saved" "$root/hippo"

# Every binding runs the script. Replace it with a recorder in a second fixture checkout.
bound="$work/bound"
mkdir -p "$bound/scripts" "$bound/.husky" "$bound/.claude" "$bound/.codex" "$bound/.commandcode" "$bound/.muse" \
	"$bound/.pi/extensions"
git init -q "$bound"
# The recorder expands STUB_LOG when it runs, not here.
# shellcheck disable=SC2016
printf '#!/usr/bin/env bash\nprintf "ran\\n" >>"$STUB_LOG"\n' >"$bound/scripts/generate-local-adapters.sh"
ran() {
	grep -c '^ran$' "$STUB_LOG" || true
}
# hook NAME ARG...: run a Husky hook the way its wrapper does.
hook() {
	local name=$1
	shift
	: >"$STUB_LOG"
	cp "$repo/.husky/$name" "$bound/.husky/$name"
	(cd "$bound" && sh -e ".husky/$name" "$@") >/dev/null 2>&1 || fail "$name $*: the hook failed"
}
if [[ -f "$repo/.husky/post-merge" && -f "$repo/.husky/post-checkout" ]]; then
	hook post-merge 0
	[[ $(ran) == 1 ]] || fail 'post-merge does not generate'
	hook post-checkout old new 1
	[[ $(ran) == 1 ]] || fail 'a branch checkout does not generate'
	hook post-checkout old new 0
	[[ $(ran) == 0 ]] || fail 'a file checkout generates'
else
	fail 'post-merge and post-checkout hooks are missing'
fi

grep -Eq '"prepare": "husky && bash scripts/generate-local-adapters.sh"' "$repo/package.json" ||
	fail 'dependency install does not generate'

# session_commands FILE: print each command the file registers for SessionStart.
session_commands() {
	node -e '
const settings = JSON.parse(require("node:fs").readFileSync(process.argv[1], "utf8"));
for (const entry of settings.hooks?.SessionStart ?? []) for (const hook of entry.hooks) console.log(hook.command);
' "$1"
}
for settings in .claude/settings.json .codex/hooks.json .commandcode/settings.json .muse/hooks.json; do
	registered=$(session_commands "$repo/$settings")
	if [[ -z $registered ]]; then
		fail "$settings registers no SessionStart command"
		continue
	fi
	: >"$STUB_LOG"
	(cd "$bound" && CLAUDE_PROJECT_DIR="$bound" bash -c "$registered") </dev/null >/dev/null 2>&1 ||
		fail "$settings: the SessionStart command failed"
	[[ $(ran) == 1 ]] || fail "$settings: the SessionStart command does not generate"
done

extension="$repo/.pi/extensions/generate-adapters.js"
if [[ -f $extension ]]; then
	cp "$extension" "$bound/.pi/extensions/"
	printf '{"type":"module"}\n' >"$bound/.pi/package.json"
	: >"$STUB_LOG"
	(cd "$work/elsewhere" && node --input-type=module -e '
const { default: register } = await import(process.argv[1]);
const handlers = new Map();
register({ on: (event, handler) => handlers.set(event, handler) });
await handlers.get("session_start")({ type: "session_start" }, { cwd: process.argv[2] });
' "$bound/.pi/extensions/generate-adapters.js" "$bound") >/dev/null 2>&1 || fail 'Pi session start failed'
	[[ $(ran) == 1 ]] || fail 'Pi session start does not generate'
else
	fail 'Pi session-start extension is missing'
fi

if ((failures > 0)); then
	printf 'generate-local-adapters: %s failure(s)\n' "$failures" >&2
	exit 1
fi
printf 'generate-local-adapters: all cases pass\n'
