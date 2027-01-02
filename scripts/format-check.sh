#!/bin/sh
# The format-check gate: refuses unformatted shell and unformatted Markdown, JSON, YAML, and JavaScript, without
# rewriting the worktree. Go formatting is checked by the quick gate. Shell files come from the one list the
# shell-lint gate analyses, so the formatter and the analyser cannot drift apart, and generated Husky shims are never
# treated as repository-owned source.
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "${root}"

# Capture the list first, so a failure to produce it stops the gate instead of checking an empty list and passing.
shell_files=$(./scripts/shell-files.sh)
set --
while IFS= read -r file; do
	set -- "$@" "${file}"
done <<EOF
${shell_files}
EOF
go tool shfmt -d -- "$@"
pnpm exec oxfmt --check .
