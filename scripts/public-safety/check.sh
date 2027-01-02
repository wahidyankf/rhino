#!/usr/bin/env bash
# ==============================================================================
# check.sh — this repository's public-safety gate
# ==============================================================================
# Usage: RHINO_GATE_SURFACE=<surface> scripts/public-safety/check.sh
#
#   pre-commit   no arguments; the staged tree is the subject
#   pre-push     no arguments; the tracked baseline is the subject
#   pull-request no arguments; the checked-out review tree is the subject
#
#   pre-push and pull-request with PUBLIC_SAFETY_BASE and PUBLIC_SAFETY_HEAD
#                one declared range, screened commit by commit
#
# This is a thin wrapper. The logic is in scripts/lib/publicsafety.
#
# Exit codes: 0 clean, 1 blocked, 2 scan error.
# ==============================================================================

exec "$(dirname -- "$0")/run.sh" gate
