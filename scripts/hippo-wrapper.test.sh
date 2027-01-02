#!/bin/sh
# Drive the pinned HIPPO wrapper offline, in a scratch tree, with a stand-in release served from a local directory. The
# real cache, the real pin, and the network are never used.
set -eu

repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
wrapper=${HIPPO_WRAPPER_UNDER_TEST:-"${repo_root}/hippo"}

# The caller may itself run under the wrapper, which exports these.
unset HIPPO_DEFAULT_CONFIG HIPPO_DEFAULT_IDENTITY HIPPO_INSTALL_CACHE HIPPO_DOWNLOAD_BASE_URL

work=$(mktemp -d "${TMPDIR:-/tmp}/rhino-hippo-wrapper.XXXXXX")
trap 'rm -rf -- "${work}"' EXIT HUP INT TERM

version=v9.9.9
commit=0123456789012345678901234567890123456789
case "$(uname -s)" in
Darwin) goos=darwin ;;
*) goos=linux ;;
esac
case "$(uname -m)" in
x86_64 | amd64) goarch=amd64 ;;
*) goarch=arm64 ;;
esac
asset="hippo_${version}_${goos}_${goarch}.tar.gz"
tree="${work}/tree"
release="${work}/release"
cache="${work}/cache"
binary_dir="${cache}/${version}/${goos}-${goarch}"
binary="${binary_dir}/hippo"
mkdir -p "${tree}" "${release}" "${work}/build"
cp "${wrapper}" "${tree}/hippo"
chmod 0755 "${tree}/hippo"

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{ print $1 }'
	else
		shasum -a 256 "$1" | awk '{ print $1 }'
	fi
}

# publish <reported commit> [<archive member name>]: build the stand-in release and pin its digest.
publish() {
	member=${2:-hippo}
	sed "s/@VERSION@/${version}/; s/@COMMIT@/$1/" >"${work}/build/${member}" <<'STAND_IN'
#!/bin/sh
if [ "$1" = version ]; then
	printf '%s\n' '{"schemaVersion":1,"version":"@VERSION@","commit":"@COMMIT@"}'
	exit 0
fi
printf '%s\n' "$@"
printf 'identity=%s\n' "${HIPPO_DEFAULT_IDENTITY}"
STAND_IN
	chmod 0755 "${work}/build/${member}"
	tar -czf "${release}/${asset}" -C "${work}/build" "${member}"
	archive_digest=$(sha256_of "${release}/${asset}")
	pin "${archive_digest}"
}

# pin <digest>
pin() {
	printf 'version=%s\ncommit=%s\n%s-%s=%s\n' "${version}" "${commit}" "${goos}" "${goarch}" "$1" >"${tree}/hippo.lock"
}

# run_wrapper <arguments>: runs the copy and records its status and output.
run_wrapper() {
	status=0
	HIPPO_INSTALL_CACHE="${cache}" HIPPO_DOWNLOAD_BASE_URL="file://${release}" \
		timeout 60 "${tree}/hippo" "$@" >"${work}/stdout" 2>"${work}/stderr" || status=$?
}

fail() {
	printf 'hippo wrapper, %s\n' "$1" >&2
	cat "${work}/stderr" >&2
	exit 1
}

# expect <case> <status> [<stderr fragment>]
expect() {
	[ "${status}" -eq "$2" ] || fail "$1: expected exit $2, got ${status}"
	if [ "$#" -gt 2 ]; then
		grep -q -- "$3" "${work}/stderr" || fail "$1: expected stderr to name \"$3\""
	fi
}

# no_install_residue <case>: no lock, owner record, staging directory, or temporary file is left behind.
no_install_residue() {
	residue=$(find "${cache}" -name '.install-owner.*' -o -name '.install.*' -o -name '*.tmp.*' -o -name '*.lock' \
		! -name '.install-guard.lock')
	[ -z "${residue}" ] || fail "$1: left behind ${residue}"
}

# dead_pid: the number of a process that has already exited.
dead_pid() {
	sh -c 'echo $$'
}

publish "${commit}"
run_wrapper run -- true
expect "a fresh install" 0
expected=$(printf '%s\n' run --concurrency-env CARGO_BUILD_JOBS --concurrency-env RUST_TEST_THREADS -- true \
	"identity=${tree}/hippo.identity.json")
actual=$(cat "${work}/stdout")
[ "${actual}" = "${expected}" ] || fail "a fresh install: unexpected output ${actual}"
[ -x "${binary}" ] || fail "a fresh install: no cached binary"
no_install_residue "a fresh install"

mv "${release}" "${release}.away"
run_wrapper status
expect "a cached run with no release server" 0
mv "${release}.away" "${release}"

printf '#!/bin/sh\nexit 3\n' >"${binary}"
run_wrapper status
expect "a tampered cached binary is installed again" 0

rm -rf -- "${cache}"
pin 0000000000000000000000000000000000000000000000000000000000000000
run_wrapper status
expect "a wrong digest" 125 "checksum mismatch"
[ ! -e "${binary}" ] || fail "a wrong digest: the binary was published"

publish "${commit}" other
run_wrapper status
expect "an archive without hippo" 125 "invalid inventory"

publish 9999999999999999999999999999999999999999
run_wrapper status
expect "a wrong identity" 125 "identity does not match"

publish "${commit}"
owner=$(dead_pid)
zeros=0000000000000000000000000000000000000000000000000000000000000000
printf '%s\n%s\n' "${owner}" "${zeros}" >"${binary_dir}.lock"
run_wrapper status
expect "a dead owner's install lock is reclaimed" 0
no_install_residue "a dead owner's install lock"

rm -rf -- "${cache}"
mkdir -p "${binary_dir}.lock"
owner=$(dead_pid)
printf '%s\n' "${owner}" >"${binary_dir}.lock/pid"
printf '%s\n' "${zeros}" >"${binary_dir}.lock/identity"
run_wrapper status
expect "a dead owner's legacy directory lock is reclaimed" 0
[ ! -e "${binary_dir}.lock" ] || fail "the legacy directory lock is still there"

rm -rf -- "${cache}"
mkdir -p "${binary_dir}.lock"
run_wrapper status
expect "an empty legacy directory lock is reclaimed" 0

owner=$(dead_pid)
stale_claim="${cache}/${version}/.release-claim.${owner}.${zeros}.abcdef"
orphan="${cache}/${version}/.install-owner.${owner}.${zeros}.abcdef"
: >"${stale_claim}"
: >"${orphan}"
touch -t 202001010000 "${orphan}"
run_wrapper status
expect "a cached run clears abandoned records" 0
[ ! -e "${stale_claim}" ] || fail "the dead owner's release claim is still there"
rm -f -- "${binary}"
: >"${orphan}"
touch -t 202001010000 "${orphan}"
run_wrapper status
expect "an install clears abandoned records" 0
[ ! -e "${orphan}" ] || fail "the abandoned owner record is still there"

# Retention runs after an install: the pinned release and the two newest idle releases stay, and so does a release a
# live process has claimed.
for idle in v1.0.0:202001010000 v1.0.1:202002010000 v1.0.2:202003010000 v1.0.3:202004010000; do
	mkdir -p "${cache}/${idle%%:*}"
done
sleep 300 &
live=$!
live_start=$(LC_ALL=C ps -o lstart= -p "${live}" | awk '{ $1 = $1; print; exit }')
printf '%s\n' "${live_start}" >"${work}/live-start"
live_identity=$(sha256_of "${work}/live-start")
: >"${cache}/v1.0.0/.release-claim.${live}.${live_identity}.abcdef"
for idle in v1.0.0:202001010000 v1.0.1:202002010000 v1.0.2:202003010000 v1.0.3:202004010000; do
	touch -t "${idle##*:}" "${cache}/${idle%%:*}"
done
rm -f -- "${binary}"
run_wrapper status
kill "${live}" 2>/dev/null || true
expect "retention after an install" 0
[ -d "${cache}/v1.0.0" ] || fail "retention removed a claimed release"
[ ! -e "${cache}/v1.0.1" ] || fail "retention kept the third idle release"
[ -d "${cache}/v1.0.2" ] || fail "retention removed a recent idle release"
[ -d "${cache}/v1.0.3" ] || fail "retention removed the newest idle release"

printf 'version=%s\n' "${version}" >"${tree}/hippo.lock"
run_wrapper status
expect "a pin without a commit" 125 "missing or duplicate commit"
rm -f -- "${tree}/hippo.lock"
run_wrapper status
expect "a missing pin" 125 "no pin"

echo "ok: the HIPPO wrapper installs, verifies, reclaims, and retains as pinned"
