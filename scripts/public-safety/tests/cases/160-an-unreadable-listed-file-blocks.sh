# shellcheck shell=bash
# Scenario: An unreadable listed file blocks.
#
# A listed file that cannot be read was not screened, so the surface must not read as clean. A file deleted from the
# working tree but still in the index is unreadable for every user; a mode 000 file is unreadable for everyone but root.
run() {
	: "${CASE_TMP:?set by run.sh before it sources this case}"
	: "${SYNTHETIC_NAME:?set by run.sh before it sources this case}"
	: "${WRAPPER:?set by run.sh before it sources this case}"
	local repo="${CASE_TMP}/repo" shapes="${CASE_TMP}/shapes.txt" marker="unread-content-${SYNTHETIC_NAME}"
	write_synthetic_shapes "${shapes}"

	# A scratch repository: nothing inherited from a hook may point Git back at the real one.
	unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR
	git init -q "${repo}" || return 1
	printf '%s\n' "${marker}" >"${repo}/locked.md"
	printf 'nothing private here\n' >"${repo}/readable.md"
	git -C "${repo}" add locked.md readable.md || return 1

	expect_unread() {
		local surface out rc
		for surface in baseline diff; do
			out=$(cd "${repo}" && "${WRAPPER}" --surface "${surface}" --shapes "${shapes}" 2>&1)
			rc=$?
			assert_exit 2 "${rc}" "exit code for $1 on the ${surface} surface" || return 1
			assert_contains "cannot read" "${out}" "refusal of $1 on the ${surface} surface" || return 1
			assert_absent "${marker}" "${out}" "refusal of $1" || return 1
		done
	}

	mv "${repo}/locked.md" "${CASE_TMP}/aside.md" || return 1
	expect_unread "a deleted, still listed file" || return 1
	mv "${CASE_TMP}/aside.md" "${repo}/locked.md" || return 1

	chmod 000 "${repo}/locked.md" || return 1
	if [[ -r "${repo}/locked.md" ]]; then
		chmod 644 "${repo}/locked.md"
		skip_case "this user reads a mode 000 file; only the deleted file was checked"
		return 0
	fi
	local status=0
	expect_unread "a mode 000 file" || status=1
	chmod 644 "${repo}/locked.md"
	return "${status}"
}
