#!/usr/bin/env bash
# Generate this machine's agent adapters. Git hooks, the npm prepare step, and harness session starts call this, so it
# never fails its caller: on failure it prints one warning to stderr and exits 0.
set -uo pipefail

# CI runs no harness, so it needs no adapters.
[[ -z ${CI:-} ]] || exit 0

# Git hooks export selectors that would point Git queries away from this checkout.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES \
	GIT_COMMON_DIR GIT_NAMESPACE GIT_PREFIX

root=$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
generate=(go run ./cmd/rhino harness adapters generate --local)
# A caller already inside a HIPPO boundary holds the one this run needs; a second would stall.
if [[ -z ${HIPPO_SESSION:-} ]]; then
	generate=(./hippo run --class ephemeral --resource-tier standard --disk-path . -- "${generate[@]}")
fi

if ! (cd "$root" && "${generate[@]}") >/dev/null 2>&1 </dev/null; then
	printf 'warning: local agent adapters were not generated; to see why, run: go run ./cmd/rhino %s under ./hippo\n' \
		'harness adapters generate --local' >&2
fi
exit 0
