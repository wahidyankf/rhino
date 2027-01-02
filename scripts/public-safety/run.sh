#!/usr/bin/env bash
# run.sh <leaf|gate> [arguments...] -- builds the public-safety program and
# replaces this shell with it. The other scripts here are its only callers.
#
# The program is built, not started with "go run", because "go run" does not
# keep the exit status. It is renamed into place in one step, so a second run
# never starts a half-written program. A build that fails is a scan error.
set -uo pipefail

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd) || exit 2
mode=$1
shift
root="${here}/../.."
cache="${root}/.cache/public-safety"

refuse() {
	printf '[public-safety] blocked scan-error cannot build the public-safety program\n' >&2
	exit 2
}

mkdir -p "${cache}" || refuse
GOWORK=off go build -C "${root}" -buildvcs=false -o "${cache}/build.$$" ./scripts/public-safety || refuse
mv -f -- "${cache}/build.$$" "${cache}/public-safety" || refuse
exec "${cache}/public-safety" "${mode}" "${here}" "$@"
