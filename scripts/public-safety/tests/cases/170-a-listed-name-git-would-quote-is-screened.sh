# shellcheck shell=bash
# Scenario: A listed name Git would quote is still screened.
#
# In line output Git quotes a non-ASCII file name, and the quoted form names no file. The surface has to read the name
# as it is, or the file goes unscreened.
run() {
	: "${CASE_TMP:?set by run.sh before it sources this case}"
	: "${SYNTHETIC_NAME:?set by run.sh before it sources this case}"
	: "${WRAPPER:?set by run.sh before it sources this case}"
	local repo="${CASE_TMP}/repo" shapes="${CASE_TMP}/shapes.txt" surface out rc name
	write_synthetic_shapes "${shapes}"
	# Assembled at run time so this file stays ASCII.
	name=$(printf 'r\303\251sum\303\251 notes.md')

	unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR
	git init -q "${repo}" || return 1
	git -C "${repo}" config core.quotePath true || return 1
	printf 'ran from /Users/%s/checkout\n' "${SYNTHETIC_NAME}" >"${repo}/${name}"
	git -C "${repo}" add -- "${name}" || return 1

	for surface in baseline diff; do
		out=$(cd "${repo}" && "${WRAPPER}" --surface "${surface}" --shapes "${shapes}" 2>&1)
		rc=$?
		assert_exit 1 "${rc}" "exit code for a non-ASCII file name on the ${surface} surface" || return 1
		assert_contains "finding maintainer-path ${name}:1" "${out}" "diagnostic on the ${surface} surface" || return 1
	done
}
