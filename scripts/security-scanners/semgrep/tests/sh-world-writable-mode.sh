#!/bin/sh
# Rule test input. Each line under a ruleid comment is a deliberate match, and each line under an ok comment is not.
set -eu

target=${1:-file}

# ruleid: sh-world-writable-mode
chmod 777 "${target}"

# ruleid: sh-world-writable-mode
chmod -R 0666 "${target}"

# ruleid: sh-world-writable-mode
chmod a+w "${target}"

# ruleid: sh-world-writable-mode
chmod u+x,o+w "${target}"

# ruleid: sh-world-writable-mode
mkdir -m 777 "${target}.d"

# ok: sh-world-writable-mode
chmod 0755 "${target}"

# ok: sh-world-writable-mode
chmod u+w "${target}"

# ok: sh-world-writable-mode
chmod +x "${target}"
