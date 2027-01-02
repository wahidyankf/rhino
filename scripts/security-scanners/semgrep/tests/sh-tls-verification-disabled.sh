#!/bin/sh
# Rule test input. Each line under a ruleid comment is a deliberate match, and each line under an ok comment is not.
set -eu

url=${1:-https://example.com/file}

# ruleid: sh-tls-verification-disabled
curl --insecure -o file "${url}"

# ruleid: sh-tls-verification-disabled
curl -fsSLk -o file "${url}"

# ruleid: sh-tls-verification-disabled
wget --no-check-certificate "${url}"

# ruleid: sh-tls-verification-disabled
GIT_SSL_NO_VERIFY=1 git ls-remote "${url}"

# ruleid: sh-tls-verification-disabled
git -c http.sslVerify=false ls-remote "${url}"

# ok: sh-tls-verification-disabled
curl -fsSL -o file "${url}"

# ok: sh-tls-verification-disabled
wget -q "${url}"
