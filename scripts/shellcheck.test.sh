#!/bin/sh
# Prove two things about the shell gate, offline, in a scratch copy of the scripts, so the repository's own pin and
# cache are never read or written. The pinned ShellCheck wrapper refuses, with exit 125 and before any analyser runs,
# the two pins it cannot verify: a cached archive whose digest is not the pinned one, and a pin that names no archive
# for this platform. The shell-lint gate hands every listed file to that wrapper with every optional check enabled at
# style severity.
set -eu

repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)

work=$(mktemp -d "${TMPDIR:-/tmp}/rhino-shellcheck-pin.XXXXXX")
trap 'rm -rf -- "${work}"' EXIT HUP INT TERM

mkdir -p "${work}/tree/scripts" "${work}/fake/shellcheck-v0.11.0"
cp "${repo_root}/scripts/shellcheck.sh" "${work}/tree/scripts/shellcheck.sh"
chmod 0755 "${work}/tree/scripts/shellcheck.sh"

# A stand-in analyser that records being executed. If the wrapper ever runs it, the marker exists and the refusal came
# too late.
marker="${work}/executed"
printf '#!/bin/sh\ntouch "%s"\n' "${marker}" >"${work}/fake/shellcheck-v0.11.0/shellcheck"
chmod 0755 "${work}/fake/shellcheck-v0.11.0/shellcheck"
(cd "${work}/fake" && tar -czf "${work}/fake.tar.gz" shellcheck-v0.11.0)

# expect_refusal <case> <expected stderr fragment>
expect_refusal() {
	status=0
	SHELLCHECK_INSTALL_CACHE="${work}/cache" "${work}/tree/scripts/shellcheck.sh" --version \
		>"${work}/stdout" 2>"${work}/stderr" || status=$?
	if [ "${status}" -ne 125 ]; then
		echo "shellcheck pin, $1: expected exit 125, got ${status}" >&2
		cat "${work}/stderr" >&2
		exit 1
	fi
	if ! grep -q -- "$2" "${work}/stderr"; then
		echo "shellcheck pin, $1: expected a refusal naming \"$2\"" >&2
		cat "${work}/stderr" >&2
		exit 1
	fi
	if [ -e "${marker}" ]; then
		echo "shellcheck pin, $1: the analyser ran before the refusal" >&2
		exit 1
	fi
}

# Case 1: every supported platform is pinned to a digest the cached archive does not have, and that archive is already
# in the cache.
pinned=0000000000000000000000000000000000000000000000000000000000000000
{
	printf 'version=v0.11.0\n'
	for target in darwin.aarch64 darwin.x86_64 linux.aarch64 linux.x86_64; do
		printf '%s=%s\n' "${target}" "${pinned}"
		mkdir -p "${work}/cache/v0.11.0/${target}"
		cp "${work}/fake.tar.gz" "${work}/cache/v0.11.0/${target}/shellcheck-v0.11.0.${target}.tar.gz"
	done
} >"${work}/tree/shellcheck.lock"
expect_refusal "cached digest mismatch" "does not match the pinned digest"

# A digest tool that fails says so on stderr. The wrapper's refusal is its own message and nothing else, through either
# tool: the second PATH holds no sha256sum, so the shasum branch runs.
mkdir -p "${work}/failing" "${work}/bare"
for tool in sha256sum shasum; do
	printf '#!/bin/sh\necho "stand-in digest tool failed" >&2\nexit 1\n' >"${work}/failing/${tool}"
	chmod 0755 "${work}/failing/${tool}"
done
# rm is there for the cleanup trap, which runs under this PATH when a check below fails.
for tool in awk bash cat dirname grep rm uname; do
	tool_path=$(command -v "${tool}")
	ln -s "${tool_path}" "${work}/bare/${tool}"
done
cp "${work}/failing/shasum" "${work}/bare/shasum"
full_path=${PATH}
for search_path in "${work}/failing:${full_path}" "${work}/bare"; do
	PATH=${search_path}
	expect_refusal "failing digest tool" "does not match the pinned digest"
	if grep -v '^\[shellcheck\] ' "${work}/stderr" >/dev/null; then
		echo "shellcheck pin, failing digest tool: stderr carries more than the wrapper's own message" >&2
		cat "${work}/stderr" >&2
		exit 1
	fi
	PATH=${full_path}
done

# Case 2: the pin names a version and no platform archive at all, so whatever platform runs this has none.
printf 'version=v0.11.0\n' >"${work}/tree/shellcheck.lock"
expect_refusal "unpinned platform" "the pin declares no"

# Case 3: the gate passes the strict flags and the whole file list to the wrapper, and fails when the wrapper fails.
cp "${repo_root}/scripts/shell-lint.sh" "${work}/tree/scripts/shell-lint.sh"
printf '#!/bin/sh\nprintf "%%s\\n" first.sh second.sh\n' >"${work}/tree/scripts/shell-files.sh"
printf '#!/bin/sh\nprintf "%%s\\n" "$@" >"%s"\nexit 1\n' "${work}/arguments" >"${work}/tree/scripts/shellcheck.sh"
chmod 0755 "${work}/tree/scripts/shell-files.sh" "${work}/tree/scripts/shellcheck.sh"
status=0
sh "${work}/tree/scripts/shell-lint.sh" || status=$?
if [ "${status}" -ne 1 ]; then
	echo "shell-lint: expected the analyser's exit 1, got ${status}" >&2
	exit 1
fi
expected=$(printf '%s\n' --enable=all --severity=style --format=gcc -- first.sh second.sh)
actual=$(cat "${work}/arguments")
if [ "${actual}" != "${expected}" ]; then
	printf 'shell-lint: unexpected analyser arguments:\n%s\n' "${actual}" >&2
	exit 1
fi

echo "ok: the shell gate refuses an unverifiable pin and runs every check at style severity"
