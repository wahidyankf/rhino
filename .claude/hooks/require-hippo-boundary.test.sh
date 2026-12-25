#!/usr/bin/env bash
# Tests for require-hippo-boundary.sh. The guard always exits 0; what varies is whether a `deny`
# payload is emitted. Both directions are asserted — a guard verified only on its denying cases
# would pass while denying everything, which in a PreToolUse hook means the session cannot run any
# command at all.
#
# The firing assertion checks the payload SHAPE, not merely that output exists. PreToolUse discards
# plain-text stdout to the debug log, so a guard printing prose is silently inert while still
# looking "non-empty" to a length check — the exact way a hook can pass its own suite and still let
# the host run out of memory.
set -uo pipefail
# Git hooks export selectors; discover every native name before any fixture Git operation.
git_local_env_vars=$(git rev-parse --local-env-vars) || exit 1
while IFS= read -r git_local_env_var; do
	unset "$git_local_env_var"
done <<<"$git_local_env_vars"
while IFS= read -r git_config_env_var; do
	case "$git_config_env_var" in GIT_CONFIG_KEY_* | GIT_CONFIG_VALUE_*) unset "$git_config_env_var" ;; esac
done < <(compgen -e)
unset GIT_TEMPLATE_DIR

# Absolute, because the consumer cases below run from another directory: a relative path would
# miss the hook there, and the resulting silence would pass as a correct allow.
HOOK="$(cd "$(dirname "$0")" && pwd)/require-hippo-boundary.sh"
pass=0
fail=0

bash_payload() { jq -nc --arg c "$1" '{tool_name:"Bash",tool_input:{command:$c}}'; }

expect() {
	local label="$1" payload="$2" want="$3" out code
	out="$(printf '%s' "$payload" | "$HOOK" 2>/dev/null)"
	code=$?
	if [ "$code" -ne 0 ]; then
		echo "FAIL: $label — exited $code, guard must always exit 0"
		fail=$((fail + 1))
		return
	fi
	if [ "$want" = "denies" ]; then
		if ! printf '%s' "$out" | jq -e '
			.hookSpecificOutput.hookEventName == "PreToolUse"
			and .hookSpecificOutput.permissionDecision == "deny"
			and (.hookSpecificOutput.permissionDecisionReason | type == "string" and length > 80)
		' >/dev/null 2>&1; then
			echo "FAIL: $label — expected a deny payload, got: ${out:-<empty>}"
			fail=$((fail + 1))
			return
		fi
	fi
	if [ "$want" = "allows" ] && [ -n "$out" ]; then
		echo "FAIL: $label — expected silence, got: $out"
		fail=$((fail + 1))
		return
	fi
	pass=$((pass + 1))
}

cmd_denies() { expect "$1" "$(bash_payload "$2")" denies; }
cmd_allows() { expect "$1" "$(bash_payload "$2")" allows; }

# --- Non-Bash and malformed input: never decide -----------------------------------------------
expect "Edit tool is not matched" '{"tool_name":"Edit","tool_input":{"file_path":"AGENTS.md"}}' allows
expect "Read tool is not matched" '{"tool_name":"Read","tool_input":{"file_path":"package.json"}}' allows
expect "missing command" '{"tool_name":"Bash","tool_input":{}}' allows
expect "empty payload" '{}' allows
cmd_allows "empty command string" ""

# --- The boundary itself, in each form it legitimately appears in ------------------------------
cmd_allows "canonical guarded form" "rtk ./hippo run --class transactional --resource-tier standard --disk-path . -- npm install"
cmd_allows "guarded without rtk" "./hippo run --class ephemeral --resource-tier heavy --disk-path . -- npm exec nx -- run app:build"
cmd_allows "guarded after a cd" "cd apps/ose-id-be && ../../hippo run --class ephemeral --resource-tier heavy --disk-path . -- dotnet build"
cmd_allows "guarded fan-out" "rtk ./hippo run --class ephemeral --resource-tier heavy --disk-path . -- npm exec nx -- affected -t build"
cmd_allows "hippo on PATH" "hippo run --class ephemeral --resource-tier standard --disk-path . -- cargo test"
cmd_allows "hippo status is not compute" "rtk ./hippo status"

# --- The carve-out that must NOT be wrapped ----------------------------------------------------
# Every compute-bearing package.json script already carries its own boundary. Denying these would
# push the model into double-guarding, where the inner call waits on its own ancestor's lease.
cmd_allows "npm run script" "rtk npm run build"
cmd_allows "npm run with args" "rtk npm run test -- --watch=false"
cmd_allows "npm test alias" "rtk npm test"

# --- Ordinary non-compute commands -------------------------------------------------------------
cmd_allows "git status" "rtk git status"
cmd_allows "reading a file" "rtk cat package.json"
cmd_allows "listing" "rtk ls apps/"

# --- Trivial metadata invocations ---------------------------------------------------------------
cmd_allows "tool version" "rtk dotnet --version"
cmd_allows "npx tool version" "rtk npx playwright --version"
cmd_allows "cargo version" "cargo --version"
cmd_allows "npm help" "npm --help"
cmd_allows "tool subcommand help" "rtk nx run --help"
cmd_allows "dotnet metadata verb" "rtk dotnet --list-sdks"
cmd_allows "cargo metadata is not compute" "rtk cargo metadata --format-version 1"
cmd_allows "mix help is not compute" "rtk mix --help"

# --- npm exec / install / ci ---------------------------------------------------------------------
cmd_denies "unguarded npm install" "rtk npm install"
cmd_denies "unguarded npm ci" "npm ci"
cmd_denies "unguarded npm exec" "rtk npm exec nx -- run ose-id-be:test:quick"
cmd_denies "the exact fan-out that exhausted the host" "rtk npm exec nx -- run-many -t typecheck,lint,test:quick -p ose-id-be,ose-id-web"

# --- npx -------------------------------------------------------------------------------------------
cmd_denies "unguarded npx" "rtk npx nx run ose-id-web:build"
cmd_denies "unguarded npx playwright" "npx playwright test"

# --- oxfmt and markdownlint-cli2 without HIPPO admission ------------------------------------------
# Only these two tools, and only through a spelling that refuses to install a missing tool. Verified
# with npm 11: `npx --no-install` and `npm exec --no` cancel the fetch, but `npm exec --no-install` only
# warns and still installs, so it does not qualify. File arguments are never inspected.
cmd_allows "npx no-install oxfmt check" "npx --no-install oxfmt --check x.md"
cmd_allows "rtk npx no-install markdownlint-cli2" "rtk npx --no-install markdownlint-cli2 '**/*.md'"
cmd_allows "npm exec no separator markdownlint-cli2" 'npm exec --no -- markdownlint-cli2 "**/*.md"'
cmd_allows "npm exec no-flag oxfmt without separator" "npm exec --no oxfmt -- --help"
cmd_allows "rtk npm exec no-flag oxfmt with separator" "rtk npm exec --no -- oxfmt --check ."
cmd_allows "env assignment before an admitted tool" "CI=1 npx --no-install oxfmt --check ."
cmd_allows "path-qualified npx before an admitted tool" "/usr/bin/npx --no-install oxfmt --check ."
cmd_allows "admitted oxfmt with an output redirect" "npx --no-install oxfmt --check . >/tmp/oxfmt.log"
# `npx --no` exits 0 without running the tool when the tool is missing, so it is not an accepted spelling.
cmd_denies "npx --no oxfmt write" "npx --no oxfmt --write ."
cmd_denies "rtk npx --no markdownlint-cli2" "rtk npx --no markdownlint-cli2 '**/*.md'"
cmd_denies "npx oxfmt without a no-install flag" "npx oxfmt --check x.md"
cmd_denies "npm exec oxfmt without a no-install flag" "npm exec -- oxfmt --check ."
cmd_denies "npm exec no-install spelling still installs" "npm exec --no-install -- oxfmt --check ."
cmd_denies "npx no-install other tool" "npx --no-install eslint ."
cmd_allows "pnpm exec admitted oxfmt check" "pnpm exec oxfmt --check ."
cmd_allows "rtk pnpm exec admitted markdownlint-cli2" "rtk pnpm exec markdownlint-cli2 '**/*.md'"
cmd_denies "pnpm exec other tool" "pnpm exec eslint ."
cmd_denies "pnpm exec oxfmt with a version suffix" "pnpm exec oxfmt@0.82.0 --check ."
cmd_denies "pnpm install" "pnpm install"
cmd_denies "pnpm i" "pnpm i"
cmd_denies "pnpm add" "pnpm add left-pad"
cmd_denies "pnpm dlx" "pnpm dlx create-foo"
cmd_denies "rtk pnpm install frozen lockfile" "rtk pnpm install --frozen-lockfile"
cmd_denies "pnpm -C flag before install" "pnpm -C apps install"
cmd_denies "pnpm dir flag before add" "pnpm --dir apps add left-pad"
cmd_denies "pnpm filter flag before dlx" "pnpm --filter ./apps dlx create-foo"
cmd_denies "pnpm recursive flag before install" "pnpm -r install"
cmd_denies "pnpm reporter value before i" "pnpm --reporter append-only i"
cmd_denies "pnpm update" "pnpm update"
cmd_denies "pnpm up" "pnpm up left-pad"
cmd_denies "pnpm upgrade" "pnpm upgrade"
cmd_denies "pnpm fetch" "pnpm fetch"
cmd_denies "pnpm rebuild" "pnpm rebuild"
cmd_denies "pnpm rb" "pnpm rb"
cmd_denies "pnpm create" "pnpm create vite app"
cmd_denies "pnpm x" "pnpm x create-foo"
cmd_denies "pnpm install-test" "pnpm install-test"
cmd_denies "pnpm it" "pnpm it"
cmd_denies "pnpm remove" "pnpm remove left-pad"
cmd_denies "pnpm rm" "pnpm rm left-pad"
cmd_denies "pnpm uninstall" "pnpm uninstall left-pad"
cmd_denies "pnpm un" "pnpm un left-pad"
cmd_denies "pnpm -C apps exec eslint" "pnpm -C apps exec eslint ."
cmd_denies "pnpm recursive exec other tool" "pnpm -r exec eslint ."
cmd_allows "pnpm -C apps exec admitted oxfmt" "pnpm -C apps exec oxfmt --check ."
cmd_allows "pnpm -r exec admitted markdownlint-cli2" "pnpm -r exec markdownlint-cli2 '**/*.md'"
cmd_allows "pnpm -C apps run script" "pnpm -C apps run build"
cmd_allows "pnpm recursive test script" "pnpm -r test"
cmd_allows "rtk pnpm -C apps run script" "rtk pnpm -C apps run build"
cmd_denies "pnpm with runs another pnpm version" "pnpm with 11 install"
cmd_denies "pnpm store add fetches packages" "pnpm store add left-pad"
cmd_denies "pnpm store status is denied with the whole store verb" "pnpm store status"
cmd_denies "pnpm approve-builds grants build scripts" "pnpm approve-builds"
cmd_denies "pnpm approve grants build scripts" "pnpm approve left-pad"
cmd_denies "pnpm permissions approve grants build scripts" "pnpm permissions approve left-pad"
cmd_denies "pnpm pm namespace reaches approve-builds" "pnpm pm approve-builds"
cmd_denies "pnpm uni is an alias of uninstall" "pnpm uni left-pad"
cmd_denies "pnpm ln is an alias of link" "pnpm ln ../dep"
cmd_denies "pnpm link installs" "pnpm link ../dep"
cmd_denies "pnpm unlink reinstalls" "pnpm unlink left-pad"
cmd_denies "pnpm dedupe installs" "pnpm dedupe"
cmd_denies "pnpm patch prepares a dependency change" "pnpm patch left-pad"
cmd_denies "pnpm patch-commit writes a dependency change" "pnpm patch-commit ./patch"
cmd_denies "pnpm patch-remove" "pnpm patch-remove left-pad"
cmd_denies "pnpm pack runs lifecycle scripts" "pnpm pack"
cmd_denies "pnpm pack-app compiles an executable" "pnpm pack-app ./main.cjs"
cmd_denies "pnpm publish runs lifecycle scripts" "pnpm publish"
cmd_denies "pnpm stage publishes" "pnpm stage"
cmd_denies "pnpm version runs version scripts" "pnpm version patch"
cmd_denies "pnpm prune runs scripts" "pnpm prune"
cmd_denies "pnpm doctor may benchmark installs" "pnpm doctor --benchmark"
cmd_denies "pnpm init may fetch pnpm" "pnpm init --init-package-manager"
cmd_denies "pnpm shim writes launchers" "pnpm shim"
cmd_denies "pnpm setup fetches pnpm" "pnpm setup"
cmd_denies "pnpm env fetches node" "pnpm env use --global 24"
cmd_denies "pnpm runtime fetches a runtime" "pnpm runtime set node 22 -g"
cmd_denies "pnpm rt alias of runtime" "pnpm rt set node 22 -g"
cmd_denies "pnpm self-update replaces pnpm" "pnpm self-update 9"
cmd_denies "pnpm edit changes a dependency" "pnpm edit left-pad"
cmd_allows "pnpm ignored-builds only lists" "pnpm ignored-builds"
cmd_allows "pnpm outdated reads the registry" "pnpm outdated"
cmd_allows "pnpm v is view, a registry read" "pnpm v left-pad"
cmd_denies "pnpm unknown verb runs a bin" "pnpm fakebin hello"
cmd_denies "pnpm script shorthand is not a pnpm command" "pnpm lint"
cmd_allows "pnpm admitted tool by shorthand" "pnpm oxfmt --check ."
cmd_allows "pnpm admitted markdown tool by shorthand" "pnpm markdownlint-cli2 '**/*.md'"
cmd_allows "pnpm run script" "pnpm run lint"
cmd_allows "pnpm test verb" "pnpm test"
cmd_allows "pnpm version flag" "pnpm --version"
cmd_allows "pnpm help verb" "pnpm help"
cmd_denies "pnpm ci" "pnpm ci"
cmd_denies "pnpm clean-install" "pnpm clean-install"
cmd_denies "pnpm ic" "pnpm ic"
cmd_denies "pnpm pipeline" "pnpm pipeline"
cmd_denies "pnpm multi exec" "pnpm multi exec eslint ."
cmd_denies "pnpm m exec" "pnpm m exec eslint ."
cmd_denies "pnpm deploy" "pnpm deploy out"
cmd_denies "pnpm store-dir value before install" "pnpm --store-dir /x install"
cmd_denies "pnpm lockfile-dir value before add" "pnpm --lockfile-dir /x add left-pad"
cmd_denies "pnpm modules-dir value before dlx" "pnpm --modules-dir /x dlx create-foo"
cmd_denies "pnpm virtual-store-dir value before install" "pnpm --virtual-store-dir /x install"
cmd_denies "pnpm cache-dir value before install" "pnpm --cache-dir /x install"
cmd_denies "pnpm registry value before install" "pnpm --registry https://registry.example.test install"
cmd_denies "pnpm userconfig value before install" "pnpm --userconfig /x install"
cmd_allows "pnpm store-dir value before run" "pnpm --store-dir /x run lint"
cmd_denies "npx no-install markdownlint without cli2" "npx --no-install markdownlint --check ."
cmd_denies "npx no-install versioned oxfmt" "npx --no-install oxfmt@3 --check ."
cmd_denies "npx no-install tool by path" "npx --no-install ./node_modules/.bin/oxfmt --check ."
cmd_denies "npx no-install separator is not accepted" "npx --no-install -- oxfmt --check ."
cmd_denies "npx no-install with no tool" "npx --no-install"
cmd_denies "bare npx" "npx"
cmd_denies "npm exec no-flag other tool" "npm exec --no -- some-other-tool"
cmd_denies "npx no-install extra flag before the tool" "npx --no-install --package=evil oxfmt --check ."
cmd_denies "npm exec no-flag extra flag before the tool" 'npm exec --no --call="npm ci" -- oxfmt'
cmd_denies "allowed oxfmt chained with unguarded npx" "npx --no-install oxfmt --check . && npx eslint ."
cmd_denies "allowed oxfmt chained with unguarded npm exec" "npm exec --no -- oxfmt --check . ; npm exec nx -- run app:build"
cmd_denies "allowed oxfmt then unguarded npm ci by or" "npx --no-install oxfmt --check . || npm ci"
cmd_denies "allowed oxfmt piped to unguarded exec" "npx --no-install oxfmt --check . | npm exec nx -- run app:build"
cmd_denies "allowed oxfmt with an unguarded substitution" "npx --no-install oxfmt --check . \$(npm ci)"
cmd_denies "allowed oxfmt with an unguarded backtick" "npx --no-install oxfmt --check . \`npm ci\`"
cmd_denies "allowed oxfmt then unguarded command on a new line" "npx --no-install oxfmt --check .
npm ci"
# Direct calls were never guarded, and stay unaffected by the no-install exemption.
cmd_allows "direct oxfmt is not guarded" "oxfmt --check ."
cmd_allows "direct markdownlint-cli2 is not guarded" 'markdownlint-cli2 "**/*.md"'
cmd_allows "node_modules oxfmt is not guarded" "./node_modules/.bin/oxfmt --check ."

# --- bare nx through a PATH shim -------------------------------------------------------------------
cmd_denies "bare nx run" "rtk nx run ose-id-web:build"
cmd_denies "bare nx affected" "nx affected -t test:quick"
cmd_allows "nx substring is not nx" "rtk ls linux-nxdomain"

# --- dotnet ----------------------------------------------------------------------------------------
cmd_denies "unguarded dotnet build" "rtk dotnet build apps/ose-id-be/src/OseId.Host/OseId.Host.csproj"
cmd_denies "unguarded dotnet test" "dotnet test"
cmd_denies "unguarded dotnet publish" "rtk dotnet publish -c Release"
cmd_denies "unguarded dotnet format" "rtk dotnet format --verify-no-changes"

# --- cargo -----------------------------------------------------------------------------------------
cmd_denies "unguarded cargo test" "rtk cargo test --workspace"
cmd_denies "unguarded cargo xtask" "cargo xtask ci"
cmd_denies "unguarded cargo clippy" "rtk cargo clippy --all-targets"

# --- mix -------------------------------------------------------------------------------------------
cmd_denies "unguarded mix deps.get" "rtk mix deps.get"
cmd_denies "unguarded mix test" "mix test"
cmd_denies "unguarded mix phx.server" "rtk mix phx.server"

# --- Command position: a verb is only a verb when the shell would execute it ------------------------
# REGRESSION, observed live during authoring: the guard once matched these verbs anywhere in the
# line, so an ordinary search for the string was refused — including the command that was running
# this very suite. A guard that blocks everyday searching is one that gets switched off, and a
# switched-off guard protects nothing at all.
cmd_allows "grep for a guarded verb" "rtk grep -rn 'npm install' docs/"
cmd_allows "ripgrep for a guarded verb" "rg 'dotnet build' --glob '*.md'"
cmd_allows "grep piped to head" "rtk grep -rn 'npm exec' . | head -30"
cmd_allows "prose in an echo" "echo 'run npm install first'"
cmd_allows "prose in an echo with a pipe" "echo 'run npm install first' | tee /tmp/note"
cmd_allows "a filename containing a verb" "rtk cat docs/npm-install-notes.md"
cmd_allows "a flag value containing a verb" "rtk git log --grep 'cargo build' --oneline"

# The flip side: command position still catches every real invocation, including composed ones.
cmd_denies "verb after cd and &&" "cd apps/ose-id-web && npm install"
cmd_denies "verb after a semicolon" "rtk git status; npm ci"
cmd_denies "verb as the second stage of a pipe" "rtk echo hi | npm exec nx -- run app:build"
cmd_denies "verb behind an env assignment" "CI=1 npm install"
cmd_denies "verb behind rtk and an env assignment" "rtk NODE_ENV=test npm exec nx -- run app:test"
cmd_denies "PATH-qualified invocation" "/usr/local/bin/npm install"
cmd_denies "verb inside a subshell" "(cd apps/x && dotnet build)"
cmd_denies "verb inside a command substitution" "echo \$(npm exec nx -- show projects)"

# --- REGRESSION: the trailing-flag hole --------------------------------------------------------------
# An earlier draft allowed any command ending in a help-shaped token, so a real build ending in one
# was waved through. The carve-out is now positional: only the token right after the tool, or right
# after its subcommand, qualifies.
cmd_denies "build with a trailing help-shaped arg" "rtk npm exec nx -- run app:build --help"
cmd_denies "dotnet test with trailing -v" "rtk dotnet test -v"
cmd_denies "subcommand help flag that is not last" "rtk nx run app:build --help extra"
cmd_allows "verb plus a bare help flag prints help only" "cargo test -h"
cmd_denies "verb plus an argument and a help flag" "cargo test --workspace -h"

# --- REGRESSION: the verb's trailing boundary ---------------------------------------------------------
# Once `([[:space:]]|$)`, so any non-space character immediately after the verb — a semicolon, a
# redirect, an ampersand — ended the match and let the command through.
cmd_denies "trailing semicolon" "rtk npm install; echo done"
cmd_denies "trailing redirect" "rtk dotnet build >/tmp/out.log"
cmd_denies "trailing ampersand backgrounding" "npx playwright test &"

# --- REGRESSION: composition must not launder an unguarded node ----------------------------------------
# A guarded segment covers the line by design, but a line with NO boundary anywhere must be denied
# however it is composed.
cmd_denies "unguarded command chained after a read" "rtk git status && npm exec nx -- run app:build"
cmd_denies "unguarded command in a semicolon chain" "cd apps/ose-id-web; npx next build"

# --- Consumer check: coverage follows the ./hippo consumer, not the filesystem --------------------------
# These run the guard from a directory that is not a HIPPO-consuming repository. The command is one
# the guard denies everywhere else, so a silent result here proves the check fired rather than that
# the pattern simply missed.
consumer_case() {
	local label="$1" dir="$2" out
	out="$(cd "$dir" && printf '%s' "$(bash_payload "rtk npm install")" | "$HOOK" 2>/dev/null)"
	if [ -n "$out" ]; then
		echo "FAIL: $label — expected silence outside a consuming repo, got a deny"
		fail=$((fail + 1))
		return
	fi
	pass=$((pass + 1))
}

scratch="$(mktemp -d)"
scratch=$(cd "$scratch" && pwd -P) || exit 1
trap 'rm -rf "$scratch"' EXIT
consumer_case "outside any git repository" "$scratch"

[[ -d $scratch && ! -e $scratch/.git ]] || exit 1
mkdir "$scratch/git-template" || exit 1
GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1 \
	GIT_CEILING_DIRECTORIES="$scratch" GIT_TEMPLATE_DIR="$scratch/git-template" \
	git --git-dir="$scratch/.git" --work-tree="$scratch" -C "$scratch" init -q 2>/dev/null || exit 1
fixture_root=$(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null \
	GIT_CEILING_DIRECTORIES="$scratch" git --git-dir="$scratch/.git" -C "$scratch" rev-parse --show-toplevel) || exit 1
[[ $fixture_root == "$scratch" ]] || exit 1
consumer_case "git repository with no ./hippo consumer" "$scratch"

# HIPPO's own source checkout: an executable `./hippo` bootstrap with no `hippo.lock`. HIPPO cannot
# guard HIPPO, so its documented direct setup must pass.
printf '#!/bin/sh\n' >"$scratch/hippo"
chmod +x "$scratch/hippo"
consumer_case "HIPPO source checkout with no hippo.lock" "$scratch"

# The same tree with the lock is a consumer again, which proves the lock is the deciding difference.
: >"$scratch/hippo.lock"
out="$(cd "$scratch" && printf '%s' "$(bash_payload "rtk npm install")" | "$HOOK" 2>/dev/null)"
if printf '%s' "$out" | jq -e '.hookSpecificOutput.permissionDecision == "deny"' >/dev/null 2>&1; then
	pass=$((pass + 1))
else
	echo "FAIL: locked ./hippo consumer — expected a deny, got: ${out:-<empty>}"
	fail=$((fail + 1))
fi

# Positive control: the same command inside a repository that DOES ship ./hippo must still be
# denied. Without this, the consumer cases above would pass against a guard that never fires at all.
cmd_denies "consuming repository still denies" "rtk npm install"

# --- Launchers judged by the program they run: xargs and find -exec ----------------------------------
# REGRESSION (known gap A): an exempt tool piped into xargs made the guarded program invisible to the
# first-word check. A launcher is now judged by the program it runs, and any other program is refused.
cmd_denies "xargs npm ci after a no-install oxfmt pipe (gap A)" "npx --no-install oxfmt --check . | xargs npm ci"
cmd_denies "xargs npm ci" "xargs npm ci"
cmd_denies "xargs npm exec nx" "git ls-files | xargs npm exec nx -- run app:build"
cmd_denies "xargs npm with the verb supplied by stdin" "echo ci | xargs npm"
cmd_denies "xargs replace-string program" "echo ci | xargs -I{} npm {} ci"
cmd_denies "xargs -i replace option" "echo ci | xargs -i npm ci"
cmd_denies "xargs long replace option" "echo ci | xargs --replace=X npm ci"
cmd_denies "xargs unknown option may hide the program" "xargs --bogus npm ci"
cmd_denies "xargs with a numeric value before the program" "xargs -n 1 npm ci"
cmd_denies "xargs runs sh" "xargs sh -c 'npm ci'"
cmd_denies "xargs runs a non-exempt tool by decision" "git status | xargs rm"
cmd_denies "xargs runs grep, refused by decision" "git ls-files | xargs grep -l foo"
cmd_denies "xargs quoted program name" 'xargs "npm" ci'
cmd_denies "xargs exempt tool by path" "xargs /usr/bin/oxfmt --check"
cmd_denies "xargs npx without a no-install flag" "xargs npx oxfmt --check"
cmd_denies "xargs npx with the no-install flag refused" "xargs npx --no oxfmt --check"
cmd_denies "xargs npx tool supplied only by stdin" "echo oxfmt | xargs npx --no-install"
cmd_denies "xargs npm exec tool supplied only by stdin" "echo oxfmt | xargs npm exec --no --"
cmd_denies "xargs npm exec with a non-exempt tool" "git ls-files | xargs npm exec --no -- eslint"
cmd_denies "xargs running find with an exec" "xargs find . -exec npm ci {} ;"
cmd_denies "xargs behind rtk" "rtk xargs npm ci"
cmd_denies "xargs by path" "/usr/bin/xargs npm ci"
cmd_denies "xargs after a conjunction" "true && xargs npm ci"
cmd_denies "xargs inside a command substitution" "echo \$(xargs npm ci)"
cmd_denies "xargs running env" "git ls-files -z | xargs -0 -n1 env npm ci"
cmd_denies "find -exec a guarded tool" "find . -name x -exec npm ci \\;"
cmd_denies "find -exec with a plus terminator" "find . -name '*.md' -exec npm ci {} +"
cmd_denies "find -execdir a guarded tool" "find . -execdir npm ci {} \\;"
cmd_denies "find -ok a guarded tool" "find . -ok npm ci \\;"
cmd_denies "find -okdir a guarded tool" "find . -okdir npm ci {} \\;"
cmd_denies "find -exec a shell" "find . -exec sh -c 'npm ci' \\;"
cmd_denies "find -exec with a placeholder program" "find . -exec {} \\;"
cmd_denies "find -exec with no command" "find . -exec \\;"
cmd_denies "find -exec inside an escaped group" "find . \\( -name x -exec npm ci \\; \\)"
cmd_denies "find -exec with a quoted keyword" 'find . "-exec" npm ci \;'
cmd_denies "find -exec npx without a no-install flag" "find . -exec npx oxfmt {} +"
cmd_denies "find -exec npx whose tool is a placeholder" "find . -exec npx --no-install {} \\;"
cmd_denies "find -exec npm exec with a non-exempt tool" "find . -exec npm exec --no -- eslint {} +"
cmd_denies "find -exec after an exempt one" "find . -exec oxfmt --check {} \\; -exec npm ci \\;"
cmd_denies "find running find with an exec" "xargs find . -exec npm ci \\;"
cmd_allows "xargs with no program runs echo" "git ls-files | xargs"
cmd_allows "xargs echo" "echo npm ci | xargs echo"
cmd_allows "xargs echo with harmless options" "git ls-files | xargs -r -0 echo"
cmd_allows "xargs --version" "xargs --version"
cmd_allows "xargs exempt oxfmt" "git ls-files '*.md' | xargs oxfmt --check"
cmd_allows "xargs exempt oxfmt with separate and attached values" "git ls-files -z | xargs -0 -n 1 -P 4 oxfmt --check"
cmd_allows "xargs exempt oxfmt with a separate delimiter value" "git ls-files | xargs -d , oxfmt --check"
cmd_allows "xargs no-install oxfmt" "xargs npx --no-install oxfmt --check"
cmd_allows "xargs npm exec no-install markdownlint-cli2" "git ls-files '*.md' | xargs npm exec --no -- markdownlint-cli2"
cmd_allows "find -exec exempt oxfmt" "find . -name '*.md' -exec oxfmt --check {} +"
cmd_allows "find -exec no-install markdownlint-cli2" "find . -name '*.md' -exec npx --no-install markdownlint-cli2 {} +"
cmd_allows "find -exec echo" "find . -exec echo {} \\;"
cmd_allows "find without an exec action is not a launcher" "find . -name '*.md' -print"
cmd_allows "grep text naming a launcher is prose" "grep -rn 'xargs npm ci' docs/"

# --- Shell keywords and PATH-qualified prefixes do not hide a command --------------------------------
cmd_denies "guarded command in a then branch" "if true; then npm ci; fi"
cmd_denies "guarded command in a while body" "while false; do npm ci; done"
cmd_denies "guarded command after a negation" "! npm ci"
cmd_denies "guarded command in a brace group" "{ npm ci; }"
cmd_denies "path-qualified env hides nothing" "/usr/bin/env npm ci"
cmd_denies "path-qualified nice hides nothing" "/usr/bin/nice npm ci"
cmd_allows "exempt tool in a then branch" "if true; then oxfmt --check .; fi"
cmd_allows "harmless command in a then branch" "if true; then echo ok; fi"

# --- A launcher with an option hides its program; the guard refuses rather than guesses ------------
cmd_denies "nice with an option" "nice -n 5 npm ci"
cmd_denies "env with an option" "env -i npm ci"
cmd_denies "sudo with an option" "sudo -u root npm ci"
cmd_denies "time with an option" "time -p npm ci"

# --- Quoting and escaping do not change the program the shell runs -------------------------------------
cmd_denies "quoted guarded program" '"npm" ci'
cmd_denies "quoted guarded verb" 'npm "ci"'
cmd_denies "quoted program behind rtk" 'rtk "npm" ci'
cmd_denies "backslash-escaped program" '\npm ci'
cmd_denies "quoted cargo program" '"cargo" test'

# --- Leading options hide nothing: the verb is the first word that is neither an option nor its value ----
cmd_denies "npm long flag before install" "npm --silent install"
cmd_denies "npm short workspace flag before install" "npm -w app install"
cmd_denies "npm prefix flag before install" "npm --prefix sub install"
cmd_denies "npm global flag before install" "npm -g install lodash"
cmd_denies "npm flag before exec without the no-install spelling" "npm --silent exec -- vitest"
cmd_denies "npm loglevel value before ci" "npm --loglevel silent ci"
cmd_denies "npm equals-form workspace before install" "npm --workspace=app install"
cmd_denies "rtk npm flag before install" "rtk npm --silent install"
cmd_denies "npm double dash before install" "npm -- install"
cmd_denies "npm quoted option before install" 'npm "--silent" install'
cmd_denies "npm option value with a space" 'npm --prefix "a b" install'
cmd_denies "npm verb from a variable" "npm \$cmd"
cmd_denies "npm verb from brace expansion" 'npm {install,x}'
cmd_denies "npm verb from a glob" 'npm inst?ll'
cmd_denies "cargo quiet flag before build" "cargo -q build"
cmd_denies "cargo toolchain selector before build" "cargo +stable build"
cmd_denies "cargo color value before test" "cargo --color never test"
cmd_denies "cargo directory value before build" "cargo -C dir build"
cmd_denies "mix color flag before test" "mix --no-color test"
cmd_denies "mix quiet flag before compile" "mix -q compile"
cmd_denies "nx skip-cache flag before run" "nx --skip-nx-cache run app:build"
cmd_denies "nx verbose flag before run" "nx --verbose run app:build"
cmd_denies "dotnet diagnostics flag before build" "dotnet -d build"
cmd_denies "pnpm double dash before install" "pnpm -- install"
cmd_denies "pnpm quoted verb" 'pnpm "install"'
cmd_denies "pnpm option value with a space" 'pnpm --reporter "a b" install'
cmd_allows "npm silent test" "npm --silent test"
cmd_allows "npm workspace run script" "npm -w app run build"
cmd_allows "npm silent view" "npm --silent view lodash"
cmd_allows "npm prefix before a version flag" "npm --prefix sub --version"
cmd_denies "npm workspace install with help still installs" "npm -w app install --help"
cmd_denies "pnpm workspace-root script with help runs the script" "pnpm -w build --help"
cmd_denies "pnpm workspace app with help runs a binary" "pnpm -w app --help"
cmd_denies "pnpm short help after a flag runs the script" "pnpm --silent build -h"
cmd_denies "npm exec help without the no-install spelling" "npm exec --help oxfmt"
cmd_denies "pnpm script name with help runs the script" "pnpm build --help"
cmd_allows "pnpm install help is pnpm's own help" "pnpm install --help"
cmd_allows "npm prefix value that reads like a verb" "npm --prefix install run build"
cmd_allows "npm silent exec with the no-install spelling" "npm --silent exec --no -- oxfmt --check ."
cmd_allows "cargo quiet metadata is not compute" "cargo -q metadata --format-version 1"
cmd_allows "cargo toolchain selector before version" "cargo +stable --version"
cmd_allows "mix color flag before deps is not compute" "mix --no-color deps"
cmd_allows "nx verbose graph is not compute" "nx --verbose graph"
cmd_allows "dotnet diagnostics before metadata" "dotnet -d --list-sdks"
cmd_allows "pnpm silent run script" "pnpm --silent run build"
cmd_allows "npm run with a quoted script name" "npm run \"build\""

cmd_allows "pnpm quoted directory value before test" "pnpm -C \"\$dir\" test"
cmd_allows "pnpm quoted glob filter value before run" "pnpm --filter \"./apps/*\" run build"
cmd_allows "pnpm quoted bracket filter value before test" "pnpm --filter \"...[origin/main]\" test"
cmd_allows "npm quoted prefix value before run" "npm --prefix \"\$dir\" run build"
cmd_allows "grep with a launcher inside a quoted alternation" "grep -rnE \"npm|cargo\" \"\$REPO\""
cmd_allows "rg with a launcher inside a quoted alternation" "rg -n \"npm|mix\" --glob \"*.md\""
cmd_allows "rg with pnpm and cargo in a quoted alternation" "rg -n \"pnpm|cargo\" \"src\""
cmd_denies "npm short prefix before install" "npm -C sub install"
cmd_denies "npm depth value before install" "npm --depth 0 install"
cmd_denies "npm before value before install" "npm --before 2020-01-01 install"
cmd_denies "nx output style before run-many" "nx --output-style stream run-many -t build"
cmd_denies "npm unbalanced quoted value before install" "npm -C \"a b\" install"
cmd_denies "npm install with a carriage return" $'npm install\r'
cmd_denies "npm ci with a carriage return and a newline" $'npm ci\r\n'
cmd_denies "cargo build with a carriage return" $'cargo build\r'
cmd_denies "dotnet build with a form feed" $'dotnet build\f'
cmd_denies "nx build with help runs the target" "nx build --help"
cmd_denies "cargo nextest with help runs a binary" "cargo nextest --help"

cmd_denies "pnpm quoted option before test" "pnpm \"--silent\" test"
cmd_denies "pnpm quoted value option name before test" "pnpm \"-C\" sub test"
cmd_denies "pnpm quoted test verb" "pnpm \"test\""
cmd_denies "pnpm test verb with a carriage return" $'pnpm test\r'
cmd_denies "pnpm short flag then test with a carriage return" $'pnpm -r test\r'
cmd_denies "npm exec admitted tool with a carriage return" $'npm exec --no -- oxfmt\r'
cmd_denies "npx admitted tool with a carriage return" $'npx --no-install oxfmt\r'
cmd_denies "cargo verb with a form feed" $'cargo\fbuild'
cmd_allows "grep with a carriage return inside a quoted pattern" $'grep -rn "npm\r" src'

cmd_allows "pnpm glued quoted glob filter before run" "pnpm --filter=\"./apps/*\" run build"
cmd_allows "pnpm glued quoted expansion filter before test" "pnpm --filter=\"\$X\" test"
cmd_allows "npm glued quoted workspace before test" "npm --workspace=\"\$WS\" test"
cmd_allows "npm quoted option name is not pnpm" "npm \"--silent\" test"
cmd_denies "npm quoted option before install" "npm \"--silent\" install"
cmd_denies "npm quoted value option name before install" "npm \"-C\" \"\$dir\" install"
cmd_denies "npm value option with quoted expansion before install" "npm -C \"\$dir\" install"

cmd_denies "npm proxy value option is unknown to the list" "npm --proxy http://127.0.0.1:8080 ci"
cmd_denies "npm maxsockets value option is unknown to the list" "npm --maxsockets 5 install"
cmd_denies "pnpm global dir value option is unknown to the list" "pnpm --global-dir run install"
cmd_denies "dotnet short verbosity value before build" "dotnet -v q build"
cmd_denies "dotnet long verbosity value before test" "dotnet --verbosity quiet test"
cmd_denies "npm escaped space hides the verb in a value" "npm --prefix a\\ b install"
cmd_denies "cargo escaped space hides the verb in a value" "cargo --color a\\ b test"
cmd_denies "pnpm escaped space in a value before run" "pnpm -C a\\ run install"
cmd_denies "npm backslash-newline continuation before install" $'npm \\
install'
cmd_denies "npm backslash-newline continuation after an option" $'npm --silent \\
 ci'
cmd_denies "npm i is the install alias" "npm i lodash"
cmd_denies "npm in is an install alias" "npm in left-pad"
cmd_denies "npm isntall is an install alias" "npm isntall x"
cmd_denies "npm x runs exec without the no-install spelling" "npm x oxfmt"
cmd_denies "cargo b is the build alias" "cargo b"
cmd_denies "cargo t is the test alias" "cargo t"
cmd_denies "cargo r is the run alias" "cargo r"
cmd_denies "bare pnpm installs the project" "pnpm"
cmd_denies "pnpm with a directory and no verb installs" "pnpm -C apps"
cmd_denies "npm short unknown option takes a value before install" "npm -L global install x"
cmd_denies "npm combined short cluster ends in a value letter" "npm -gw run install"
cmd_denies "pnpm quoted option name before test" "pnpm -\"C\" sub test"
cmd_denies "pnpm backslash before the verb" "pnpm \\test"
cmd_denies "pnpm backslash before run" "pnpm \\run build"
cmd_denies "pnpm backslash before exec" "pnpm \\exec oxfmt"
cmd_denies "pnpm backslash before a short option" "pnpm \\-C sub test"
cmd_denies "pnpm test verb with a non-breaking space" $'pnpm test\xc2\xa0'
cmd_denies "npm install verb with an ideographic space" $'npm install\xe3\x80\x80'
cmd_allows "pnpm recursive run script" "pnpm -r run build"
cmd_allows "pnpm apostrophe inside a double-quoted value" "pnpm -C \"don't\" run build"
cmd_allows "prose fragment after a quoted semicolon" "echo 'x;npm \$x'"
cmd_allows "pnpm exec help is pnpm's own help" "pnpm exec --help"
cmd_allows "cargo clippy help is cargo's own help" "cargo clippy --help"

cmd_allows "rg search naming two launchers in quotes" "rg -n \"npm|pnpm\""
cmd_allows "grep -E search naming three launchers in quotes" "grep -E \"npm|pnpm|yarn\" README.md"
cmd_allows "git log grep naming two launchers in quotes" "git log --grep \"npm|pnpm\""
cmd_allows "git commit message naming pnpm in a scope" "git commit -m \"chore(pnpm): bump\""
cmd_allows "grep with escaped alternation in quotes" "grep -rn \"foo\\|npm\\|bar\" docs"
cmd_allows "grep with a launcher in a quoted alternation over a quoted path" "grep -E \"npm|cargo\" \"\$REPO\""
cmd_allows "grep with a parenthesised launcher in quotes" "grep -E \"a(npm)b\" x"
cmd_allows "printf with a parenthesised pnpm in quotes" "printf \"%s\" \"(pnpm)\""
cmd_allows "echo with npm and i in quotes" "echo \"npm i\""
cmd_allows "git commit message naming npm in a scope" "git commit -m \"fix(npm): x\""
cmd_denies "echo quoting a launcher after a pipe still runs the launcher text" "echo \"x|npm install\""
cmd_denies "npm with an escaped space is one word that starts with npm" "npm\\ install"
cmd_allows "pnpm version flag" "pnpm -v"
cmd_allows "pnpm silent flag before run" "pnpm -s run build"
cmd_allows "pnpm silent flag before test" "pnpm -s test"
cmd_allows "pnpm recursive if-present flag before run" "pnpm -r --if-present run build"
cmd_allows "pnpm run with a continued line" $'pnpm run test \\\n-- -t x'
cmd_allows "npm view with a continued line" $'npm view lodash \\\nversion'
cmd_allows "npm run with an escaped dot in an argument" "npm run test -- -t \"a\\.b\""

# --- The deny text tells the agent what to do, and no longer repeats the retired claim -----------------
stale_out="$(printf '%s' "$(bash_payload "npm ci")" | "$HOOK" 2>/dev/null)"
if printf '%s' "$stale_out" | jq -e '.hookSpecificOutput.permissionDecisionReason | (contains("already carry their own guard") | not) and contains("in a second boundary")' >/dev/null 2>&1; then
	pass=$((pass + 1))
else
	echo "FAIL: deny text still carries the retired claim or lacks the second-boundary correction: ${stale_out:-<empty>}"
	fail=$((fail + 1))
fi
launcher_out="$(printf '%s' "$(bash_payload "git ls-files | xargs npm ci")" | "$HOOK" 2>/dev/null)"
if printf '%s' "$launcher_out" | jq -e '.hookSpecificOutput.permissionDecisionReason | contains("xargs") and contains("Run the program itself inside the boundary")' >/dev/null 2>&1; then
	pass=$((pass + 1))
else
	echo "FAIL: launcher deny text does not tell the agent to run the program itself: ${launcher_out:-<empty>}"
	fail=$((fail + 1))
fi

echo "passed=$pass failed=$fail"
[ "$fail" -eq 0 ]
