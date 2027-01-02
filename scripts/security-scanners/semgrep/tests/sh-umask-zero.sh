#!/bin/sh
# Rule test input. Each line under a ruleid comment is a deliberate match, and each line under an ok comment is not.
set -eu

# ruleid: sh-umask-zero
umask 000

# ruleid: sh-umask-zero
umask 0

# ok: sh-umask-zero
umask 077

# ok: sh-umask-zero
umask 002
