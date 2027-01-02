#!/bin/sh
# Rule test input. Each line under a ruleid comment is a deliberate match, and each line under an ok comment is not.
set -eu

url=${1:-https://example.com/install}

# ruleid: sh-download-piped-to-shell
curl -fsSL "${url}" | sh

# ruleid: sh-download-piped-to-shell
wget -qO- "${url}" | sudo bash

# ok: sh-download-piped-to-shell
curl -fsSL "${url}" | sha256sum

# ok: sh-download-piped-to-shell
curl -fsSL -o installer "${url}"
