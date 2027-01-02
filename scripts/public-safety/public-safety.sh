#!/usr/bin/env bash
# ==============================================================================
# public-safety.sh — the generic gate every public repository runs first
# ==============================================================================
# Usage:
#   public-safety.sh --surface <surface> [--text <string>]... [--file <path>]...
#                    [--shapes <path>]
#   public-safety.sh --print-pin
#   public-safety.sh --print-platform
#
#   --surface  baseline | diff | commit | ref | pull-request | release | logs
#   --text     an outbound string: a commit message, a branch name, a PR body
#   --file     a file whose contents are outbound
#   --shapes   shape set to screen against (default: shapes.txt beside this)
#
# Exit codes are the whole interface:
#
#   0  clean       nothing prohibited was found; publication may proceed
#   1  blocked     something prohibited was found; publication must not proceed
#   2  scan error  the scan could not be trusted; publication must not proceed
#
# There is no allowlist, suppression, or bypass.
#
# This is a thin wrapper. The logic is in scripts/lib/publicsafety, and relative
# paths resolve from the caller's working directory.
# ==============================================================================

exec "$(dirname -- "$0")/run.sh" leaf "$@"
