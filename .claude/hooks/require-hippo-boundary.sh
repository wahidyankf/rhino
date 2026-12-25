#!/usr/bin/env bash
# PreToolUse guard: resource-aware-development — refuse a compute-bearing Bash command that does
# not pass through an outer HIPPO boundary. Arms the existing rule in
# `repo-governance/development/practice/resource-aware-development/guarded-admission-and-parallelism.md`
# ("Run each independent compute-bearing DAG node through one outer HIPPO boundary"), which was
# previously prose-only and therefore silently bypassable.
#
# Why a guard and not a reminder: an unadmitted node is invisible to HIPPO, so HIPPO cannot defer
# or shed it. The host reaches critical pressure with the scheduler still reporting `normal`,
# because the scheduler was never told the work exists. The failure is therefore not recoverable
# after the fact by anything on the HIPPO side — it has to be refused before the process spawns.
#
# Scope note: this decides only WHETHER a boundary is present, never WHICH class is correct. Class
# choice stays unenforced by decision (it requires intent) per
# `resource-aware-development/enforcement-and-judgment-boundaries.md`; this guard does not touch
# that boundary.
#
# Placement: one byte-identical file is deployed at two levels — inside each consuming repository,
# and again at the machine level under the user's harness configuration. The two layers do different
# jobs. The repository copy is the durable, reviewable source of truth: version-controlled,
# travelling to other machines and to contributors, keeping the rule and its enforcement together.
# The machine-level copy covers what repository copies structurally cannot — a repository that does
# not carry one yet, a fresh clone, a scratch directory.
#
# Neither layer is redundant. A machine-level-only placement is fragile in a way already observed in
# practice: a user-level `settings.json` maintained as a symlink to a version-controlled source was
# silently replaced with a regular file by the harness the next time it wrote a setting, after which
# the version-controlled copy was no longer live and nothing detected the drift. A
# repository-only placement protects only the repositories that happen to carry a copy.
#
# The file stays byte-identical across both layers on purpose. Two variants of one guard is how
# drift hides: a hardening fix lands in whichever copy was being edited and is never ported, while
# both copies still appear to work. So it names the union of every local ecosystem (npm/npx/nx,
# dotnet, cargo, mix) and lets the inapplicable arms sit inert, which keeps parity checkable by
# checksum instead of by reading several divergent copies.
set -euo pipefail

input="$(cat)"
tool_name="$(printf '%s' "$input" | jq -r '.tool_name // empty')"
[ "$tool_name" != "Bash" ] && exit 0

cmd="$(printf '%s' "$input" | jq -r '.tool_input.command // empty')"
[ -z "$cmd" ] && exit 0

# --- Consumer check ---------------------------------------------------------------------------
# Only a repository shipping the pinned `./hippo` consumer can satisfy this guard. Anywhere else the
# correction would name a tool that is not present, and a rule nobody can comply with is a rule that
# gets switched off — after which it protects nothing anywhere. So coverage deliberately follows the
# consumer rather than the filesystem.
#
# This check is what lets the same file serve both layers. Inside a consuming repository it passes
# trivially, so the repository copies need no variant of their own; in the machine-wide copy it is
# the whole reason a scratch directory or a non-consuming repository is left alone.
#
# A consumer's `./hippo` is checksum-pinned by a tracked `hippo.lock`. HIPPO's own source checkout
# also ships an executable `./hippo`, but it is a bootstrap that builds the tool under test and has
# no lock. HIPPO cannot guard HIPPO, so that repository runs its gates directly by its own rule, and
# requiring the lock is what leaves it alone instead of denying its documented setup.
repo_root="$(git rev-parse --show-toplevel 2>/dev/null || true)"
[ -n "$repo_root" ] && [ -x "$repo_root/hippo" ] && [ -f "$repo_root/hippo.lock" ] || exit 0

deny() {
	# `permissionDecisionReason` is the only text the model reliably sees, so it carries the
	# correction inline rather than pointing at a document the model then has to go read.
	# jq writes the JSON, so a quote or backslash in the command text cannot break the payload.
	local what="$1" hint="${2:-}" reason
	reason="Repo policy (resource-aware-development): $what must run inside one outer HIPPO boundary. Re-run it as: rtk ./hippo run --class <ephemeral|service|transactional> --resource-tier <light|standard|heavy> --disk-path . -- <command>. Pick ephemeral for restartable work, service for attached long-running work, and transactional only for authorized mutations that must not be interrupted. Use light for narrow checks, standard for ordinary work, and heavy only for full builds or suites. $hint Do NOT wrap 'npm run <script>' in a second boundary when the script already runs ./hippo run itself: double-guarding stalls the run at near-zero CPU while hippo status still reports normal. Prefer sequential per-project runs over a run-many fan-out: each target is itself a nested chain, so one fan-out expands into dozens of concurrent processes."
	jq -nc --arg reason "$reason" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $reason}}'
	exit 0
}

launcher_hint="Run the program itself inside the boundary, not behind xargs or find -exec, which this guard cannot classify. Only echo, or oxfmt or markdownlint-cli2 named directly or in an allowed no-install or pnpm exec spelling, may run behind them."
wrapper_hint="Run the program itself inside the boundary, without the wrapper or its options, because they hide the program from this guard."

# Only these two tools run without HIPPO admission, and only through a no-install spelling that fails closed when the
# tool is missing: `npx --no-install <tool>`, or `npm exec --no -- <tool>` where the `--` is optional. Verified with
# npm 11: `npx --no` exits 0 without running a missing tool, and `npm exec --no-install` only warns and still
# installs, so neither spelling is accepted. `pnpm exec <tool>` is admitted too: it runs only a binary that the lock
# file installed and never fetches one. A version suffix, a path, any other flag, or any other tool stays guarded.
# File arguments are never inspected.
unadmitted_tool() {
	# $1 is the no-install flag, $2 is `yes` when `--` may follow it, and the rest are the words after the launcher.
	local flag="$1" separator="$2" seen=0
	shift 2
	while [ "${1:-}" = "$flag" ]; do
		shift
		seen=1
	done
	[ "$seen" -eq 1 ] || return 1
	if [ "$separator" = yes ] && [ "${1:-}" = "--" ]; then shift; fi
	case "${1:-}" in
	oxfmt | markdownlint-cli2) return 0 ;;
	esac
	return 1
}

# The verb of a launcher is the first word after its options. A word that takes a value consumes the next
# word, so `pnpm -C apps install` and `npm --prefix sub install` are judged by the verb they really run. Each list
# names only options the tool's own parser reads as taking a value: listing a boolean option would hide the verb.
# Option arity. A listed value option consumes the next word and a listed boolean option consumes none. An option on
# neither list may or may not take a value, so the words are read both ways and the launcher is denied when either
# reading reaches a denied verb. The value lists are origin/main's own: a listed value option drops the boolean reading,
# so an entry added here could relax the guard, and the lists are not grown.
npm_value_options="--cache --cafile --globalconfig --userconfig --prefix -C --registry --loglevel --omit --include --location --script-shell --otp --tag --scope --node-options --depth --before -w --workspace"
npm_bool_options="-g --global -s --silent -q --quiet --json --no-color --verbose --dry-run --ignore-scripts"
pnpm_value_options="-C --dir -F --filter --filter-prod --reporter --loglevel --workspace-concurrency --store-dir --state-dir --cache-dir --lockfile-dir --modules-dir --virtual-store-dir --registry --env-file --npmrc-auth-file --userconfig --workspace-packages --test-pattern --changed-files-ignore-pattern --https-proxy --http-proxy --no-proxy"
pnpm_bool_options="-r --recursive -w --workspace-root -y --yes --ignore-workspace --no-progress --stream --aggregate-output --use-stderr --parallel --fail-if-no-match --no-fail-if-no-match --include-workspace-root --no-include-workspace-root --sort --no-sort --reverse -h --help -v --version --silent -s --if-present"
dotnet_value_options="--additionalprobingpath --additional-deps --depsfile --runtimeconfig --fx-version --roll-forward"
dotnet_bool_options="-d --diagnostics -h --help"
cargo_value_options="--color --config -C -Z --explain"
cargo_bool_options="-q --quiet -v --verbose --frozen --locked --offline -h --help -V --version --list"
nx_value_options="--output-style"
nx_bool_options="--verbose --skip-nx-cache"
mix_bool_options="--no-color"
opaque_hint="Write its options and its verb as plain words. This guard cannot read what the shell makes of quotes, variables, braces, or globs."
pnpm_package_verbs="install i install-test it add dlx x create update up upgrade fetch rebuild rb remove rm uninstall un uni ci clean-install ic install-clean pipeline recursive multi m deploy with store approve-builds approve permissions dedupe link ln unlink dislink patch patch-commit patch-remove edit pack pack-app publish stage version prune doctor init shim setup env runtime rt self-update"
pnpm_command_verbs="adduser audit bin bugs c cache cat-file cat-index catalog change clean completion config deprecate dist-tag dist-tags docs find find-hash fund get help home ignored-builds import info issues la lane licences licenses list ll login logout ls outdated owner owners peers ping pkg prefix profile purge repo restart root run run-script s sbom se search set set-script show ss star stars start stop t tasks team test token tst undeprecate unpublish unstar v view whoami why"

# A quoted word balances when each quote opens and closes in its own context, so an apostrophe inside double quotes
# does not count as an open single quote.
balanced_word() {
	printf '%s' "$1" | LC_ALL=C awk '
	BEGIN { sq = 0; dq = 0 }
	{
		n = split($0, ch, "")
		for (i = 1; i <= n; i++) {
			c = ch[i]
			if (sq) {
				if (c == "\047") sq = 0
			} else if (c == "\\") {
				i++
			} else if (c == "\047" && !dq) {
				sq = 1
			} else if (c == "\"") {
				dq = !dq
			}
		}
	}
	END { exit (sq || dq) }
	'
}

# The text a word has outside its quotes: what the shell splits, globs, or brace-expands.
unquoted_text() {
	printf '%s' "$1" | sed -E "s/\"[^\"]*\"//g; s/'[^']*'//g"
}

# A verb or an option is opaque when its quotes do not balance, when the shell could split or expand it outside
# quotes, or when a variable or backtick inside it makes its text unknown.
word_opaque() {
	balanced_word "$1" || return 0
	case "$1" in
	*\\*) return 0 ;;
	esac
	case "$(unquoted_text "$1")" in
	*[\$\`{}*?\[]*) return 0 ;;
	esac
	case "$1" in
	*\$* | *\`*) return 0 ;;
	esac
	return 1
}

# A value is opaque when the shell could split it into several words. A quoted value is one word, so it is skipped.
value_opaque() {
	balanced_word "$1" || return 0
	case "$1" in
	*\\*) return 0 ;;
	esac
	case "$(unquoted_text "$1")" in
	*[\$\`{}*?\[]*) return 0 ;;
	esac
	case "$1" in
	*'$@'* | *'[@]'*) return 0 ;;
	esac
	return 1
}

# An option is opaque when the shell could split it outside quotes. A quoted expansion inside a glued option cannot
# change which word is the option, so it is not refused.
option_opaque() {
	balanced_word "$1" || return 0
	case "$1" in
	*\\*) return 0 ;;
	esac
	case "$(unquoted_text "$1")" in
	*[\$\`{}*?\[]*) return 0 ;;
	esac
	return 1
}

# Whether a word holds a byte outside ASCII. The shell can read such a byte as whitespace that this guard does not.
non_ascii() {
	LC_ALL=C grep -q $'[\x80-\xff]' <<<"$1"
}

# A word with its quotes and backslashes removed, which is the text the shell passes to the program.
bare_word() {
	printf '%s' "${1//[\"\'\\]/}"
}

# Reads the words after the launcher and records each word that could be the verb, under every reading of the
# options. $1 value options, $2 boolean options, $3 yes when + is an option, $4 yes to refuse quoted options, $5 strictness.
# Sets verb_cands to the verb positions and verb_noverb to yes when a reading ends with no verb. Returns 2 when a word
# is opaque to the guard.
verb_index() {
	local value_options="$1" bool_options="$2" plus_is_option="$3" quoted_refuse="$4" strict="$5"
	shift 5
	local -a all=("$@")
	local n="${#all[@]}" p raw bare dash seen=" "
	local -a queue=(1)
	verb_cands=()
	verb_noverb=no
	while [ "${#queue[@]}" -gt 0 ]; do
		p="${queue[0]}"
		queue=("${queue[@]:1}")
		case "$seen" in *" $p "*) continue ;; esac
		seen="$seen$p "
		if [ "$p" -ge "$n" ]; then
			verb_noverb=yes
			continue
		fi
		raw="${all[$p]}"
		bare="${raw//[\"\'\\]/}"
		dash=no
		case "$bare" in
		-*) dash=yes ;;
		+*) if [ "$plus_is_option" = yes ]; then dash=yes; fi ;;
		esac
		if [ "$strict" = yes ] && non_ascii "$raw"; then return 2; fi
		if [ "$dash" = yes ] && [[ " $value_options " == *" $bare "* ]]; then
			if [ "$quoted_refuse" = yes ] && [[ $raw == *[\"\']* ]]; then return 2; fi
			if [ "$strict" = yes ] && option_opaque "$raw"; then return 2; fi
			if [ $((p + 1)) -lt "$n" ] && [ "$strict" = yes ] && value_opaque "${all[$((p + 1))]}"; then return 2; fi
			queue+=($((p + 2)))
		elif [ "$dash" = yes ]; then
			if [ "$quoted_refuse" = yes ] && [[ $raw == [\"\']* ]]; then return 2; fi
			if [ "$strict" = yes ] && option_opaque "$raw"; then return 2; fi
			queue+=($((p + 1)))
			if [[ $bare == *=* ]] || [[ " $bool_options " == *" $bare "* ]]; then
				:
			else
				if [ $((p + 1)) -lt "$n" ] && [ "$strict" = yes ] && value_opaque "${all[$((p + 1))]}"; then return 2; fi
				queue+=($((p + 2)))
			fi
		else
			if [ "$strict" = yes ] && word_opaque "$raw"; then return 2; fi
			verb_cands+=("$p")
		fi
	done
	return 0
}

# Judges the launcher's words under every reading. An opaque word is denied; otherwise the candidates are left in
# verb_cands for the launcher's arm.
find_verb() {
	local rc=0
	verb_index "$1" "$2" "$3" "$4" "$segment_strict" "${words[@]}" || rc=$?
	if [ "$rc" -ne 0 ]; then deny "'$first' with an option or verb the shell rewrites" "$opaque_hint"; fi
	return 0
}

# Whether the launcher's words ask for help or a version, which prints and runs nothing.
has_help_word() {
	local w
	for w in "${words[@]}"; do
		case "$(bare_word "$w")" in
		-h | --help | -V | --version | -v) return 0 ;;
		esac
	done
	return 1
}

# A help flag after the verb exempts it only when the verb is that launcher's own built-in. A script or a binary named
# after the launcher runs with the flag, so it gets no exemption.
help_restricted() {
	case "$1" in
	npm | pnpm | nx | dotnet | cargo | mix) return 0 ;;
	esac
	return 1
}
builtin_verb() {
	case "$1" in
	npm) case "$2" in install | ci | exec) return 0 ;; esac ;;
	pnpm)
		case "$2" in exec) return 0 ;; esac
		if [[ " $pnpm_package_verbs " == *" $2 "* ]]; then return 0; fi
		;;
	nx) case "$2" in run | run-many | affected | watch | release) return 0 ;; esac ;;
	dotnet) case "$2" in build | publish | test | run | restore | format | watch | msbuild | pack) return 0 ;; esac ;;
	cargo) case "$2" in build | test | run | check | bench | doc | install | clippy | fmt) return 0 ;; esac ;;
	mix) case "$2" in compile | test | run | deps.get | deps.compile | format | release) return 0 ;; esac ;;
	esac
	return 1
}

# `pnpm exec` takes the same two admitted tools, by name, with no other program before them.
pnpm_exec_admitted() {
	case "${1:-}" in
	oxfmt | markdownlint-cli2) return 0 ;;
	esac
	return 1
}

# An intermediary that runs a program of its own is judged by that program. The words it appends come from stdin
# or from find, so only the fixed words before them may decide. Harmless: `echo`, or one of the two tools in an
# allowed spelling. Anything else, including no program at all, is refused.
launched_safe() {
	case "${1:-}" in
	echo | oxfmt | markdownlint-cli2) return 0 ;;
	npx) unadmitted_tool --no-install no "${@:2}" ;;
	npm) [ "${2:-}" = exec ] && unadmitted_tool --no yes "${@:3}" ;;
	pnpm) [ "${2:-}" = exec ] && pnpm_exec_admitted "${@:3}" ;;
	*) return 1 ;;
	esac
}

# xargs runs the words after its options, and appends the words it reads from stdin. `-I` and `-i` can take the
# program itself from stdin, and an option this list does not know may hide it, so both are refused.
xargs_safe() {
	local -a argv=("$@")
	local i=0 word letters extra letter position
	while [ "$i" -lt "${#argv[@]}" ]; do
		word="${argv[$i]}"
		case "$word" in
		--)
			i=$((i + 1))
			break
			;;
		--replace*) return 1 ;;
		--null | --no-run-if-empty | --verbose | --interactive | --exit | --show-limits | --help | --version | --open-tty)
			i=$((i + 1))
			;;
		--eof | --eof=* | --max-lines | --max-lines=*) i=$((i + 1)) ;;
		--arg-file | --delimiter | --max-args | --max-procs | --max-chars | --process-slot-var) i=$((i + 2)) ;;
		--arg-file=* | --delimiter=* | --max-args=* | --max-procs=* | --max-chars=* | --process-slot-var=*) i=$((i + 1)) ;;
		--*) return 1 ;;
		-?*)
			letters="${word#-}"
			extra=0
			for ((position = 0; position < ${#letters}; position++)); do
				letter="${letters:position:1}"
				case "$letter" in
				0 | p | r | t | x) ;;
				e | l) break ;;
				a | d | E | L | n | P | s)
					if [ "$position" -eq $((${#letters} - 1)) ]; then extra=1; fi
					break
					;;
				*) return 1 ;;
				esac
			done
			i=$((i + 1 + extra))
			;;
		*) break ;;
		esac
	done
	# No program at all means xargs runs echo.
	if [ "$i" -ge "${#argv[@]}" ]; then return 0; fi
	launched_safe "${argv[@]:$i}"
}

# find runs one command for each -exec, -execdir, -ok or -okdir, up to a `;` or a `+`. Quotes and backslashes are
# removed before the comparison, so a quoted "-exec" is still seen as -exec.
find_exec_safe() {
	local -a exec_words=()
	local word bare collecting=0
	for word in "$@"; do
		bare="${word//[\"\'\\]/}"
		if [ "$collecting" -eq 1 ] && { [ "$bare" = ";" ] || [ "$bare" = "+" ]; }; then
			launched_safe "${exec_words[@]}" || return 1
			collecting=0
		elif [ "$collecting" -eq 1 ]; then
			exec_words+=("$word")
		else
			case "$bare" in
			-exec | -execdir | -ok | -okdir)
				collecting=1
				exec_words=()
				;;
			esac
		fi
	done
	if [ "$collecting" -eq 1 ]; then launched_safe "${exec_words[@]}" || return 1; fi
	return 0
}

# The boundary may legitimately appear anywhere in the line, including behind `rtk` and after a
# `cd ... &&`. Its presence anywhere is treated as covering the line: the realistic failure this
# guard exists to stop is a line with NO boundary at all, and a stricter per-segment parse would
# reject ordinary composed commands that are already admitted.
if printf '%s' "$cmd" | grep -qE '(^|[^[:alnum:]_-])\.?/?hippo[[:space:]]+run([^[:alnum:]_.-]|$)'; then
	exit 0
fi

# --- Command-position matching ------------------------------------------------------------------
# A verb counts only when it is what the shell will actually execute, never when it is an argument
# or a quoted string. Matching a verb anywhere in the line looks stricter but is strictly worse: it
# refuses `grep -rn "npm install" docs/`, `rg "dotnet build"`, and every command whose text merely
# discusses a build. A guard that blocks ordinary searching is a guard that gets switched off, and a
# switched-off guard protects nothing anywhere — the same reasoning as the consumer check above.
#
# So the line is split at the points where a shell starts a new command — `|`, `&&`, `||`, `;`,
# newline, and subshell or substitution boundaries — and only the first word of each resulting
# segment is considered.
#
# Residual, stated rather than hidden: a verb handed to an interpreter as data (`sh -c "npm ci"`,
# `bash -lc ...`, a Makefile target, an alias) is not in command position here and passes. That is
# the same intermediary gap the enforcement disposition already records; text matching cannot close
# it in principle, and closing it by matching argument text would reintroduce the false positives
# above. The launchers xargs and find -exec are the exception: they are judged by the program they run.
pnpm_verb_index() {
	local index=1 word
	local -a all=("$@")
	while [ "$index" -lt "${#all[@]}" ]; do
		word="${all[$index]}"
		case "$word" in
		-C | --dir | -F | --filter | --filter-prod | --reporter | --loglevel | --workspace-concurrency | --store-dir | \
			--state-dir | --cache-dir | --lockfile-dir | --modules-dir | --virtual-store-dir | --registry | --env-file | \
			--npmrc-auth-file | --userconfig | --workspace-packages | --test-pattern | --changed-files-ignore-pattern | \
			--https-proxy | --http-proxy | --no-proxy)
			index=$((index + 2))
			;;
		-*) index=$((index + 1)) ;;
		*)
			printf '%s\n' "$index"
			return 0
			;;
		esac
	done
	return 1
}

split_quote_aware() {
	LC_ALL=C awk '
	BEGIN { sq = 0; dq = 0; m = 0 }
	{
		n = split($0, ch, "")
		joined = 0
		for (i = 1; i <= n; i++) {
			c = ch[i]
			if (sq) {
				if (c == "\047") sq = 0
				buf[++m] = c
			} else if (c == "\\") {
				if (i == n) {
					joined = 1
					continue
				}
				buf[++m] = c
				buf[++m] = ch[i + 1]
				i++
			} else if (c == "\047" && !dq) {
				sq = 1
				buf[++m] = c
			} else if (c == "\"") {
				dq = !dq
				buf[++m] = c
			} else if (c == "`" || (c == "$" && ch[i + 1] == "(")) {
				buf[++m] = "\n"
				i += (c == "$")
			} else if (!dq && (c == "|" || c == ";" || c == "&" || c == "(" || c == ")")) {
				buf[++m] = "\n"
			} else {
				buf[++m] = c
			}
		}
		if (!joined) buf[++m] = "\n"
	}
	END { for (k = 1; k <= m; k++) printf "%s", buf[k] }
	'
}

segments="$(printf '%s' "$cmd" | sed -E 's/\$\(/\n/g; s/[|;&()`]/\n/g')"

# Judged on origin/main's own split, with quotes ignored, and origin/main's own decisions, kept verbatim. A
# denial here is one origin/main gives, so nothing it denies can become allowed. Launchers inside quoted text are
# judged here too, which is why this view is only one of the two.
while IFS= read -r seg; do
	# Strip leading whitespace.
	seg="${seg#"${seg%%[![:space:]]*}"}"
	[ -z "$seg" ] && continue

	# Strip prefixes that wrap a command without being one: environment assignments, the shell keywords that
	# introduce a command, and the pass-through launchers. `rtk` matters most here — every command in these
	# repositories is typed through it, so without this the first word is always `rtk` and nothing ever matches.
	# A launcher followed by an option hides the program behind that option (`env -i`, `nice -n 5`), so it is
	# refused rather than guessed at.
	wrapper=""
	while [[ "$seg" =~ ^([A-Za-z_][A-Za-z0-9_]*=[^[:space:]]*|([^[:space:]]*/)?(rtk|sudo|time|env|nice|command|exec|builtin)|if|then|else|elif|do|while|until|!|\{)[[:space:]]+ ]]; do
		prefix="${BASH_REMATCH[1]}"
		seg="${seg#"${BASH_REMATCH[0]}"}"
		seg="${seg#"${seg%%[![:space:]]*}"}"
		case "${prefix##*/}" in
		rtk | sudo | time | env | nice | command | exec | builtin)
			if [[ "$seg" == -* ]]; then wrapper="${prefix##*/}"; fi
			;;
		esac
	done
	if [ -n "$wrapper" ]; then deny "'$wrapper' with an option" "$wrapper_hint"; fi
	[ -z "$seg" ] && continue

	# Quotes and backslashes do not change the program the shell runs, so they are removed before the match.
	first_raw="${seg%%[[:space:]]*}"
	first_bare="${first_raw//[\"\'\\]/}"
	first="${first_bare##*/}" # a PATH-qualified call is the same program
	rest="${seg#"$first_raw"}"
	rest="${rest#"${rest%%[![:space:]]*}"}"
	second_raw="${rest%%[[:space:]]*}"
	second="${second_raw//[\"\'\\]/}"

	# The words of this command, for the exemptions that read their arguments and for the launchers.
	read -ra words <<<"$seg"

	# Launchers are judged before the trivial-invocation carve-out below. A metadata-looking tail can still be the
	# argument list that a launcher hands to a program it runs.
	if [ "$first" = xargs ]; then
		xargs_safe "${words[@]:1}" || deny "'xargs' (its program cannot be classified)" "$launcher_hint"
	fi
	find_exec_safe "${words[@]}" || deny "'find -exec' (its program cannot be classified)" "$launcher_hint"

	# Trivial-invocation carve-out, per segment. A metadata query spawns no build graph, no
	# server and no test host. `-v` is excluded deliberately: it means verbosity, not version,
	# in most of these tools.
	case "$second" in
	--version | --help | -h | -V) continue ;;
	esac
	# ...and the same for `<tool> <subcommand> --help`, but only when the flag is the last word,
	# so `nx run app:build --help-ish-arg extra` is still a real invocation.
	third="${rest#"$second_raw"}"
	third="${third#"${third%%[![:space:]]*}"}"
	case "$third" in
	--version | --help | -h | -V) continue ;;
	esac

	case "$first" in
	npm)
		# Named explicitly by the rule: "npm install and npm exec are not scripts and do
		# take the outer boundary".
		#
		# `npm run <script>` is deliberately absent: every compute-bearing package.json
		# script in these repositories already invokes ./hippo run itself or delegates to
		# one that does, so an outer boundary makes the inner call wait on its own
		# ancestor's lease. The run then stalls at near-zero CPU while `hippo status` still
		# reports `normal` — a failure that reads as a hang, not as a policy error, which is
		# why this carve-out is load-bearing rather than a convenience.
		case "$second" in
		exec)
			# `npm exec --no -- <tool>` is the admitted spelling; every other exec takes the boundary.
			unadmitted_tool --no yes "${words[@]:2}" || deny "'npm exec'"
			;;
		install | ci) deny "'npm $second'" ;;
		esac
		;;
	npx)
		# npm exec under another name; takes the boundary identically, except the no-install spelling above.
		unadmitted_tool --no-install no "${words[@]:1}" || deny "'npx'"
		;;
	pnpm)
		# The verb is the first word after pnpm's global flags. `pnpm exec <tool>` takes the boundary unless it names an
		# admitted tool. Verbs that add, fetch, install, change dependencies, or run package code or lifecycle scripts take
		# it too, as `npm install` does. A word that is no pnpm command runs the package script of that name if one exists,
		# else a binary from node_modules/.bin, so it is judged as an exec and denied unless it names an admitted tool.
		# The built-in script runners, such as `run` and `test`, run package.json entries that carry their own boundary.
		verb_index="$(pnpm_verb_index "${words[@]}")" || verb_index=""
		verb=""
		if [ -n "$verb_index" ]; then verb="${words[$verb_index]}"; fi
		case "$verb" in
		"") ;;
		exec) pnpm_exec_admitted "${words[@]:$((verb_index + 1))}" || deny "'pnpm exec'" ;;
		install | i | install-test | it | add | dlx | x | create | update | up | upgrade | fetch | rebuild | rb | remove | rm | uninstall | un | uni | ci | clean-install | ic | install-clean | pipeline | recursive | multi | m | deploy | with | store | approve-builds | approve | permissions | dedupe | link | ln | unlink | dislink | patch | patch-commit | patch-remove | edit | pack | pack-app | publish | stage | version | prune | doctor | init | shim | setup | env | runtime | rt | self-update)
			deny "'pnpm $verb'"
			;;
		access | adduser | audit | bin | bugs | c | cache | cat-file | cat-index | catalog | change | clean | completion | config | deprecate | dist-tag | dist-tags | docs | find | find-hash | fund | get | help | home | ignored-builds | import | info | issues | la | lane | licences | licenses | list | ll | login | logout | ls | outdated | owner | owners | peers | ping | pkg | prefix | profile | purge | repo | restart | root | run | run-script | s | sbom | se | search | set | set-script | show | ss | star | stars | start | stop | t | tasks | team | test | token | tst | undeprecate | unpublish | unstar | v | view | whoami | why) ;;
		*)
			pnpm_exec_admitted "${words[@]:$verb_index}" || deny "'pnpm $verb', a binary rather than a pnpm command" "Use 'pnpm run $verb' for a package script, or 'pnpm exec $verb' for an admitted tool."
			;;
		esac
		;;
	nx)
		# A bare `nx` through a PATH shim expands into the same task graph as `npm exec nx`,
		# so it takes the boundary on its own name.
		case "$second" in
		run | run-many | affected | build | test | lint | watch | release | e2e) deny "'nx $second'" ;;
		esac
		;;
	dotnet)
		# Only verbs that spawn a build graph, a test host, or a long-lived process. Metadata
		# verbs (--list-sdks, --info, nuget locals --list) spawn none. This arm also covers
		# the residue case: build/test/publish leave MSBuild node-reuse workers and Roslyn
		# VBCSCompiler servers resident after the command returns, so an unadmitted run
		# dirties the host for every admission that follows it.
		case "$second" in
		build | publish | test | run | restore | format | watch | msbuild | pack) deny "'dotnet $second'" ;;
		esac
		;;
	cargo)
		# `xtask` is included because it is the entry point rhino actually uses; it delegates
		# to a full workspace build. `metadata` and `tree` spawn nothing and are absent.
		case "$second" in
		build | test | run | check | clippy | bench | doc | install | xtask | fmt | nextest) deny "'cargo $second'" ;;
		esac
		;;
	mix)
		# `phx.server` and `run --no-halt` leave a server resident, which is why the service
		# class exists; the rest spawn a compile graph or a test host.
		case "$second" in
		deps.get | deps.compile | compile | test | run | release | phx.server | dialyzer | credo | format) deny "'mix $second'" ;;
		ecto.*) deny "'mix $second'" ;;
		esac
		;;
	esac
done <<<"$segments"

# The same command split the way the shell splits it: quoted text is not split, and a backslash-newline joins
# two lines. This view carries the defect checks for real commands.
quote_segments="$(printf '%s' "$cmd" | split_quote_aware)"
while IFS= read -r seg; do
	# Strip leading whitespace.
	seg="${seg#"${seg%%[![:space:]]*}"}"
	[ -z "$seg" ] && continue

	# Strip prefixes that wrap a command without being one: environment assignments, the shell keywords that
	# introduce a command, and the pass-through launchers. `rtk` matters most here — every command in these
	# repositories is typed through it, so without this the first word is always `rtk` and nothing ever matches.
	# A launcher followed by an option hides the program behind that option (`env -i`, `nice -n 5`), so it is
	# refused rather than guessed at.
	wrapper=""
	while [[ "$seg" =~ ^([A-Za-z_][A-Za-z0-9_]*=[^[:space:]]*|([^[:space:]]*/)?(rtk|sudo|time|env|nice|command|exec|builtin)|if|then|else|elif|do|while|until|!|\{)[[:space:]]+ ]]; do
		prefix="${BASH_REMATCH[1]}"
		seg="${seg#"${BASH_REMATCH[0]}"}"
		seg="${seg#"${seg%%[![:space:]]*}"}"
		case "${prefix##*/}" in
		rtk | sudo | time | env | nice | command | exec | builtin)
			if [[ "$seg" == -* ]]; then wrapper="${prefix##*/}"; fi
			;;
		esac
	done
	if [ -n "$wrapper" ]; then deny "'$wrapper' with an option" "$wrapper_hint"; fi
	[ -z "$seg" ] && continue

	# Quotes and backslashes do not change the program the shell runs, so they are removed before the match.
	first_raw="${seg%%[[:space:]]*}"
	first_bare="${first_raw//[\"\'\\]/}"
	first="${first_bare##*/}" # a PATH-qualified call is the same program
	rest="${seg#"$first_raw"}"
	rest="${rest#"${rest%%[![:space:]]*}"}"
	second_raw="${rest%%[[:space:]]*}"
	second="${second_raw//[\"\'\\]/}"
	# A segment whose quotes do not balance starts or ends inside quoted text, so only its plain verb is judged.
	segment_strict=yes
	case "$first" in
	npm | npx | pnpm | nx | dotnet | cargo | mix)
		if ! balanced_word "$seg"; then segment_strict=no; fi
		;;
	esac

	# A control character is read by the shell differently from the word split below, so a launcher segment that
	# carries one is refused rather than guessed at.
	case "$seg" in
	*$'\r'* | *$'\v'* | *$'\f'*)
		case "$first" in
		npm | npx | pnpm | nx | dotnet | cargo | mix | xargs | find)
			deny "'$first' with a control character in its words" "$opaque_hint"
			;;
		esac
		;;
	esac
	# The words of this command, for the exemptions that read their arguments and for the launchers.
	read -ra words <<<"$seg"

	# Launchers are judged before the trivial-invocation carve-out below. A metadata-looking tail can still be the
	# argument list that a launcher hands to a program it runs.
	if [ "$first" = xargs ]; then
		xargs_safe "${words[@]:1}" || deny "'xargs' (its program cannot be classified)" "$launcher_hint"
	fi
	find_exec_safe "${words[@]}" || deny "'find -exec' (its program cannot be classified)" "$launcher_hint"

	# Trivial-invocation carve-out, per segment. A metadata query spawns no build graph, no
	# server and no test host. `-v` is excluded deliberately: it means verbosity, not version,
	# in most of these tools.
	case "$second" in
	--version | --help | -h | -V) continue ;;
	esac
	# ...and the same for `<tool> <subcommand> --help`, but only when the flag is the last word,
	# so `nx run app:build --help-ish-arg extra` is still a real invocation.
	third="${rest#"$second_raw"}"
	third="${third#"${third%%[![:space:]]*}"}"
	case "$third" in
	--version | --help | -h | -V)
		# A package manager's own help is exempt only for its built-in verbs; see builtin_verb.
		if ! help_restricted "$first" || builtin_verb "$first" "$second"; then continue; fi
		;;
	esac

	case "$first" in
	npm)
		# Named explicitly by the rule: "npm install and npm exec are not scripts and do
		# take the outer boundary".
		#
		# `npm run <script>` is deliberately absent: every compute-bearing package.json
		# script in these repositories already invokes ./hippo run itself or delegates to
		# one that does, so an outer boundary makes the inner call wait on its own
		# ancestor's lease. The run then stalls at near-zero CPU while `hippo status` still
		# reports `normal` — a failure that reads as a hang, not as a policy error, which is
		# why this carve-out is load-bearing rather than a convenience.
		find_verb "$npm_value_options" "$npm_bool_options" no no
		for verb_at in ${verb_cands[@]+"${verb_cands[@]}"}; do
			verb="$(bare_word "${words[$verb_at]}")"
			case "$verb" in
			exec | x)
				# `npm exec --no -- <tool>` is the admitted spelling; every other exec takes the boundary.
				unadmitted_tool --no yes "${words[@]:$((verb_at + 1))}" || deny "'npm exec'"
				;;
			add | i | in | ins | inst | insta | instal | isnt | isnta | isntal | isntall | install | install-test | it | install-ci-test | cit | ci | clean-install | clean-install-test | ic | install-clean | isntall-clean)
				deny "'npm $verb'"
				;;
			esac
		done
		;;
	npx)
		# npm exec under another name; takes the boundary identically, except the no-install spelling above.
		unadmitted_tool --no-install no "${words[@]:1}" || deny "'npx'"
		;;
	pnpm)
		# The verb is the first word after pnpm's global flags, read under every reading of the options it does not list.
		# `pnpm exec <tool>` takes the boundary unless it names an admitted tool. Verbs that add, fetch, install, change
		# dependencies, or run package code or lifecycle scripts take it too, as `npm install` does. A word that is no pnpm
		# command runs the package script of that name if one exists, else a binary from node_modules/.bin, so it is judged
		# as an exec and denied unless it names an admitted tool. The built-in script runners, such as `run` and `test`, run
		# package.json entries that carry their own boundary. A bare pnpm, with no verb, installs the project.
		find_verb "$pnpm_value_options" "$pnpm_bool_options" no yes
		if [ "$verb_noverb" = yes ] && ! has_help_word; then
			deny "'pnpm' with no verb (its default is install)"
		fi
		for verb_at in ${verb_cands[@]+"${verb_cands[@]}"}; do
			verb="$(bare_word "${words[$verb_at]}")"
			case "${words[$verb_at]}" in
			*[\"\'\\]*) deny "'pnpm $verb'" "$opaque_hint" ;;
			esac
			case "$verb" in
			exec) pnpm_exec_admitted "${words[@]:$((verb_at + 1))}" || deny "'pnpm exec'" ;;
			*)
				if [[ " $pnpm_package_verbs " == *" $verb "* ]]; then deny "'pnpm $verb'"; fi
				if [[ " $pnpm_command_verbs " != *" $verb "* ]]; then
					pnpm_exec_admitted "${words[@]:$verb_at}" || deny "'pnpm $verb', a binary rather than a pnpm command" "Use 'pnpm run $verb' for a package script, or 'pnpm exec $verb' for an admitted tool."
				fi
				;;
			esac
		done
		;;
	nx)
		# A bare `nx` through a PATH shim expands into the same task graph as `npm exec nx`,
		# so it takes the boundary on its own name.
		find_verb "$nx_value_options" "$nx_bool_options" no no
		for verb_at in ${verb_cands[@]+"${verb_cands[@]}"}; do
			verb="$(bare_word "${words[$verb_at]}")"
			case "$verb" in
			run | run-many | affected | build | test | lint | watch | release | e2e) deny "'nx $verb'" ;;
			esac
		done
		;;
	dotnet)
		# Only verbs that spawn a build graph, a test host, or a long-lived process. Metadata verbs (--list-sdks, --info,
		# nuget locals --list) spawn none. MSBuild node-reuse workers and Roslyn servers stay resident after build, test and
		# publish, so an unadmitted run dirties the host for every admission that follows it.
		find_verb "$dotnet_value_options" "$dotnet_bool_options" no no
		for verb_at in ${verb_cands[@]+"${verb_cands[@]}"}; do
			verb="$(bare_word "${words[$verb_at]}")"
			case "$verb" in
			build | publish | test | run | restore | format | watch | msbuild | pack) deny "'dotnet $verb'" ;;
			esac
		done
		;;
	cargo)
		# `xtask` is included because it is the entry point rhino actually uses; it delegates to a full workspace build.
		# `metadata` and `tree` spawn nothing and are absent. The one-letter aliases are cargo's own spellings of the same verbs.
		find_verb "$cargo_value_options" "$cargo_bool_options" yes no
		for verb_at in ${verb_cands[@]+"${verb_cands[@]}"}; do
			verb="$(bare_word "${words[$verb_at]}")"
			case "$verb" in
			build | b | test | t | run | r | check | c | clippy | bench | doc | d | install | xtask | fmt | nextest) deny "'cargo $verb'" ;;
			esac
		done
		;;
	mix)
		# `phx.server` and `run --no-halt` leave a server resident, which is why the service class exists; the rest spawn a
		# compile graph or a test host.
		find_verb "" "$mix_bool_options" no no
		for verb_at in ${verb_cands[@]+"${verb_cands[@]}"}; do
			verb="$(bare_word "${words[$verb_at]}")"
			case "$verb" in
			deps.get | deps.compile | compile | test | run | release | phx.server | dialyzer | credo | format) deny "'mix $verb'" ;;
			ecto.*) deny "'mix $verb'" ;;
			esac
		done
		;;
	esac
done <<<"$quote_segments"
exit 0
