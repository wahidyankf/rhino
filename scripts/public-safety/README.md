# Public Safety

The generic gate. It runs first on every surface that can publish, and a finding ends the sequence before anything else
produces output.

This is the layer every public repository owns a copy of. It screens credential patterns with a pinned scanner and
generic private-metadata shapes with a tracked regular-expression set, and it holds no identifier of its own: it ships
in a public repository, so a literal private term written here would be the disclosure it exists to stop. The
confidential layer that does hold identifiers lives in the command center and never enters a public checkout.

## Contract

```bash
scripts/public-safety/public-safety.sh --surface <surface> \
  [--text <string>]... [--file <path>]... [--shapes <path>]
scripts/public-safety/public-safety.sh --print-pin
scripts/public-safety/public-safety.sh --print-platform
```

| Exit | Meaning    | What it means for publication  |
| ---: | ---------- | ------------------------------ |
|    0 | clean      | may proceed                    |
|    1 | blocked    | must not proceed; a finding    |
|    2 | scan error | must not proceed; not screened |

`1` and `2` are both refusals. They differ only in whether we know what is wrong, and a scan that could not run is not a
scan that passed. There is no allowlist, inline suppression, known-test-value, or bypass. Replace a safe example with a
semantic placeholder; if replacement destroys the artifact's meaning, keep the artifact private.

## Surfaces

| Surface        | Inputs                                                   |
| -------------- | -------------------------------------------------------- |
| `baseline`     | every tracked file and its name                          |
| `diff`         | what the index holds for every staged file, and its name |
| `commit`       | a commit message                                         |
| `ref`          | a branch or tag name                                     |
| `pull-request` | a title, a body, an automated comment                    |
| `release`      | a tag annotation, release notes, a changelog excerpt     |
| `logs`         | an output template or an emitted record about to be kept |

`baseline` and `diff` find their own inputs from Git when none are named, so a hook can state the surface and nothing
else. `baseline` reads the working tree. `diff` reads the index, so a value that is staged and then edited out of the
working tree, or deleted from it, is still screened, and a staged symbolic link is screened as its target path. Staged
means added, copied, modified, renamed, or type changed. A listed file that cannot be read is a scan error: for
`baseline`, one deleted from the working tree but still listed, and for `diff`, one whose staged content Git cannot
give. Every other surface must be handed what is outbound: a wrapper that answered "clean" for a surface nobody gave
anything to would pass by default.

## Where it runs here

| Surface      | Screened                                                          |
| ------------ | ----------------------------------------------------------------- |
| `pre-commit` | nothing; this surface holds formatting and the staged-path guard  |
| `commit-msg` | nothing; this surface holds the commit-message format lint        |
| `pre-push`   | the pushed range, commit by commit                                |
| pull request | the tree, the range, the messages, the branch, the title and body |

A range is screened commit by commit, never as its final files: a value one commit adds and the next deletes is still in
every clone. `check.sh` reads it from `PUBLIC_SAFETY_BASE` and `PUBLIC_SAFETY_HEAD`, which `repo-config.yml` binds to
Git's pushed ref updates at `pre-push` and to the review range on a pull request. Each commit contributes its message
and only the lines it added, at the line numbers they occupy, labelled `<commit>/<path>:<line>`; a merge contributes
what it resolved beyond the automatic merge. Content the range did not add is not screened again. The screen matches
shapes; the leak review reads context, and neither replaces the other.

The tracked tree is screened in the pull-request gate, not at `pre-push`. A full-tree credential scan costs about twenty
seconds. Paying it before every push buys nothing, because the pushed range already holds every line the push adds, and
a gate that slow on each push teaches people to skip it.

## The pinned scanner

TruffleHog `3.97.1`, resolved for a closed platform matrix, downloaded only when that exact version is absent from a
cache outside the repository, verified against an approved SHA-256 before extraction, and stamped with the digest of
what was extracted. A later run re-checks the binary against that stamp: a cached scanner that drifted from it drifted
after it was approved, and the wrapper refuses rather than re-downloading, because a hook may have no network and a gate
that reaches for one is least available when it is most needed. Delete the cache directory to bootstrap again.

Extraction happens in a staging directory beside the cache entry, and the scanner is published with its stamp by one
atomic rename, so no run sees a scanner without its stamp. A staging directory left behind by an interrupted run is
never read as a cache entry.

Run `--print-pin` to see the version and every approved digest. The scan itself is offline:

```text
trufflehog <source> --json --no-verification --no-update --fail --fail-on-scan-errors
```

## The canary

Before any repository material is read, the wrapper assembles an inert, unissued token-shaped marker in a temporary
directory outside the repository and scans it with verification disabled. A real detection is required, and none of the
marker may appear in sanitized output. Missing detection, scanner errors, or disclosure block as scan errors; temporary
canary data is removed before continuation. It creates and reads no private key.

This is also what makes `PUBLIC_SAFETY_SCANNER` safe to expose: naming a different scanner can make the wrapper refuse,
and cannot make it pass, because a scanner that finds nothing fails the canary.

## The shape set

`shapes.txt` holds one row per shape: a class, the kind `regex`, and a POSIX extended regular expression running to the
end of the line. A `literal` row is refused, as is a pattern carrying a credential prefix or a connection string. An
absent, unreadable, empty, or malformed set makes publication ineligible; the refusal names what could not be trusted
and never quotes the row.

Every search is `grep -aE` in the C locale, so no content counts as binary: a file that holds NUL bytes or invalid UTF-8
is screened like any other. A class such as `[[:space:]]` therefore matches ASCII characters only.

## Diagnostics

A finding is `finding <detector> <path>:<line>`. Nothing else survives: not the matched text, not the decoder output,
not the verification error, not the commit author, not the raw JSON, and not a scanner stream. A path that is itself
prohibited is reported as `<blocked-path>`.

## Layout

The shell files are wrappers. `public-safety.sh` screens the inputs it is given, `check.sh` decides what is outbound at
a lifecycle surface, and `check-commit-message.sh` passes one message on. All of them go through `run.sh`, which builds
the Go program from this checkout into the ignored `.cache/public-safety/` directory and replaces itself with it, so the
exit status, the signals, and the caller's working directory reach the program unchanged. Running the gate therefore
needs the Go toolchain that `go.mod` names. A build that fails is a scan error.

`main.go` is the entry, [`scripts/lib/publicsafety`](../lib/publicsafety/) holds the logic, and its
[`host`](../lib/publicsafety/host/) package holds the adapters. Shapes are still matched by `grep`, and the scanner is
still bootstrapped with `curl`, `tar`, and `shasum` or `sha256sum`.

## Tests

```bash
go test ./scripts/public-safety ./scripts/lib/publicsafety/... ./tests/bdd/publicsafety ./tests/e2e/publicsafety
go test -count=1 -tags=online -run RealPinnedScanner ./tests/e2e/publicsafety
```

The contract is [`public-safety.feature`](../../specs/behaviours/public-safety.feature), and every scenario binds three
times through one step registry: over in-memory ports, over real files and real Git with a stub scanner, and against the
built program. No run without the `online` tag reaches the network. The tag adds the test that downloads, verifies, and
canaries the real pinned binary. The `public-safety-tests` gate sets it, so that test runs on every pull request.
