#!/bin/sh
# Rule test input. Each line under a ruleid comment is a deliberate match, and each line under an ok comment is not.
set -eu

command_text=${1:-true}

# ruleid: sh-eval
eval "${command_text}"

# ruleid: sh-eval
if eval "${command_text}"; then :; fi

# ruleid: sh-eval
true && eval "${command_text}"

# ok: sh-eval
"${command_text}"

# ok: sh-eval
printf '%s\n' "evaluate ${command_text}"
