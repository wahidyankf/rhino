# shellcheck shell=bash
# Scenario: A listing failure blocks.
#
# A surface that derives its own inputs asks Git for them. A Git that cannot answer must not read as an answer of
# "nothing": that would report the surface clean without screening a byte of it.
run() {
	: "${CASE_TMP:?set by run.sh before it sources this case}"
	: "${PUBLIC_SAFETY_ROOT:?set by run.sh before it sources this case}"
	: "${WRAPPER:?set by run.sh before it sources this case}"
	local surface out rc broken="${CASE_TMP}/broken-index"
	printf 'not a Git index\n' >"${broken}"

	for surface in baseline diff; do
		out=$(cd "${PUBLIC_SAFETY_ROOT}" && GIT_INDEX_FILE="${broken}" "${WRAPPER}" --surface "${surface}" 2>&1)
		rc=$?
		assert_exit 2 "${rc}" "exit code when the ${surface} listing fails" || return 1
		assert_contains "cannot list" "${out}" "refusal of a failed ${surface} listing" || return 1
	done
}
