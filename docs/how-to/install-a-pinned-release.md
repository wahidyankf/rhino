# How to install a pinned release

You want a specific RHINO build on PATH, and you want to know it is the build you asked for.

Pin a version. A hygiene tool that changes what it enforces between two runs of the same gate turns a clean repository
red without anyone editing it.

## Download and verify

The download and checksum sequence below was not exercised during this documentation pass.

Source validation evidence does not establish the identity of a downloaded artifact.

Releases are published from the [repository releases page](https://github.com/wahidyankf/rhino/releases) with a checksum
file. Fetch the archive for your platform and the checksum, then verify **before** extracting:

```sh
VERSION=REPLACE_WITH_RELEASE_TAG
TARGET=aarch64-apple-darwin   # or x86_64-apple-darwin, x86_64-unknown-linux-gnu, aarch64-unknown-linux-gnu
BASE=https://github.com/wahidyankf/rhino/releases/download/$VERSION

curl -fsSLO "$BASE/rhino-$TARGET.tar.gz"
curl -fsSLO "$BASE/checksums.txt"

# One file records every platform's digest, so `--ignore-missing` checks the
# archive you fetched instead of failing over the files it lists that you did
# not fetch.
# shasum on macOS, sha256sum on Linux. Run the line for your platform.
shasum -a 256 --ignore-missing -c checksums.txt   # macOS
sha256sum --ignore-missing -c checksums.txt       # Linux
```

Replace `REPLACE_WITH_RELEASE_TAG` with a tag the releases page does not mark `Pre-release`; the one marked `Latest` is
the newest. A pre-release is a candidate, not a build to pin. A grouped `rhino/repo-config/v2` configuration needs
`v0.4.0` or later, and a key added later needs the release that added it: `policies.governance.quality-gates` needs
`v0.9.0` or later, because an earlier binary refuses the unknown key.

Verifying afterwards tells you what you already ran. Verify first.

## Put it on PATH

The extraction and PATH installation sequence below was not exercised during this documentation pass.

Checks of an existing binary do not establish a fresh installation.

```sh
tar -xzf "rhino-$TARGET.tar.gz"
mkdir -p "$HOME/.local/bin"
install -m 0755 rhino "$HOME/.local/bin/rhino"
```

`$HOME/.local/bin` has to be on your `PATH` for the next command to find `rhino`. If `command -v rhino` prints nothing,
add `export PATH="$HOME/.local/bin:$PATH"` to your shell's startup file and open a new shell.

Confirm the build is the one you pinned:

```console
$ rhino version
```

`rhino version --json` reports the same version alongside the forty-character commit embedded at build time, as
`{"schemaVersion":1,"version":"v0.1.1","commit":"…"}`. The commit is not written out here on purpose: it is a property
of _your_ binary rather than of this page, and a hash printed beside a version is one a reader will compare against
theirs and find different. Compare it against your lock file instead. An unstamped build, from any plain `go build` in
the clone or outside it, reports `v0.0.0-dev` and forty zeros, so those values mark a build that no release stamped.

## Build from source instead

The clone and release-build sequence below was not exercised during this documentation pass.

Separate source-gate evidence does not demonstrate this installation sequence.

RHINO is a single Go binary. Its checked-in configuration schema is maintained by hand; no test or CI step compares it
with the Go configuration reader. A release archive never fetches it while running.

```sh
git clone https://github.com/wahidyankf/rhino
cd rhino
go build -o rhino ./cmd/rhino
./rhino version
```

Pinned release archives come from `go run ./scripts/build-release`, which refuses a dirty checkout or a commit that is
not HEAD. The toolchain is pinned in `go.mod`, so the Go command fetches the right compiler rather than fail on
whichever one you happen to have.

## Keep the pin visible

Record the version and its checksum somewhere the repository can see — a lock file, a variable at the top of the gate
script, a comment beside the CI step. An unpinned tool is a policy that changes without a commit.

## Related

- [How to wire RHINO into your gates](./wire-rhino-into-your-gates.md)
- [Command line](../reference/cli.md)
