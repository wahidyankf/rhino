#!/usr/bin/env bash
# Format only paths the gate selected from the index or immutable review range.
set -euo pipefail

for file in "$@"; do
	# A selected path can be a deletion. It has no working-tree bytes to format,
	# and asking either formatter to read it turns a valid removal into a false
	# pre-commit failure.
	[[ -e "${file}" || -L "${file}" ]] || continue
	case "${file}" in
	.claude/skills/catalog.json | .claude/skills/provenance.json)
		# These manifests are byte-for-byte output of `harness adapters generate`.
		# Reformatting them would make a generated adapter stale immediately.
		continue
		;;
	*.md | *.json | *.yml | *.yaml | *.js | *.mjs | *.cjs | *.ts | *.tsx | *.jsx)
		# Paths under the .oxfmtrc.json ignorePatterns are skipped by oxfmt itself,
		# so the generated adapter bytes, the byte-identical fixtures, and the lock
		# file stay untouched. A staged path the ignore list names is a valid
		# change, so the formatter must not fail the commit for it.
		oxfmt --write --no-error-on-unmatched-pattern "${file}"
		;;
	*) ;;
	esac
done
