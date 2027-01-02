# How to cut a release

Use this guide to publish a RHINO release and write its notes. Each step names the command to run and the result it must
show.

Published releases are permanent: never replace tags; pinned consumers must receive identical bytes forever.

Run this from the **primary checkout on local `main`**, never from a `worktrees/` checkout.

## Preconditions

- Release authorization comes from either a merged defect fix that leaves the public contract unchanged, or explicit
  owner approval for a compatible feature release.
- The commit to release is already on `origin/main`, reached through a pull request.
- Local `main` equals `origin/main`, reconciled after the last merge rather than assumed.
- The working tree is clean.
- `./scripts/test.sh` passes on that exact commit, and the Main Test run for it has passed on both operating systems.
  The release workflow refuses a tag without that run.
- `CHANGELOG.md` describes this version, and the documentation has been checked against the built binary before the
  release-prep pull request. A documented contract the binary breaks is fixed in code before the tag.

## Size Rehearsal

When a candidate exceeds a platform size ceiling, collect all four native measurements before changing any budget.
Dispatch the manual `Release Size Rehearsal` workflow on the branch that holds the candidate, merged or not:

```sh
gh workflow run release-size-rehearsal.yml --ref <branch>
```

The run measures the head of that branch at the time of the dispatch, so dispatch it again after a new head. It builds
each archive with the release archiver and cannot publish a tag or asset. Download its aggregate artifact and record the
byte counts with the toolchain and commit. A partial matrix is evidence of nothing: do not change a ceiling until the
aggregate names all four release targets and a review explains the material change. Rehearsal never replaces the normal
release artifact suite.

## Procedure

1. **Verify the commit is reachable from the default branch.**

   ```sh
   git fetch origin && git merge-base --is-ancestor HEAD origin/main
   ```

2. **Confirm the tag does not exist**, locally or on the remote. If it does, stop: choose a new patch version. Never
   delete or move a tag.

   ```sh
   git tag -l "v<version>" && git ls-remote --tags origin "v<version>"
   ```

3. **Confirm the Main Test run passed for this commit.** The count must be at least `1`.

   ```sh
   gh api "repos/{owner}/{repo}/actions/workflows/main-test.yml/runs?head_sha=$(git rev-parse HEAD)&status=success" \
     --jq .total_count
   ```

4. **Build the archives and verify the set.** The release tool refuses a dirty checkout or a commit that is not HEAD.
   Use the version without any prerelease suffix: the tool refuses `v0.5.0-rc.1` with exit `1`. It writes four archives
   and `checksums.txt`.

   ```sh
   ./hippo run --class ephemeral --resource-tier standard --disk-path . -- \
     go run ./scripts/build-release "v<version>" "$(git rev-parse HEAD)" dist
   (cd dist && sha256sum -c checksums.txt)
   ```

   On macOS, use `shasum -a 256 -c checksums.txt`.

5. **Verify embedded identity.** Unpack the archive for this host and ask the executable for its version. A mismatch
   means the archive was not built from the tagged commit.

   ```sh
   tar -xzf dist/rhino-x86_64-unknown-linux-gnu.tar.gz -C dist &&
     test "$(dist/rhino version)" = "v<version>"
   ```

6. **Write the release notes** following the [release notes](#release-notes) standard below. Screen the final text
   before the tag exists. Exit `0` is required.

   ```sh
   scripts/public-safety/public-safety.sh --surface release --text "v<version>" --text "$(cat <notes-file>)"
   ```

   Keep `<notes-file>` outside the repository.

7. **Tag and push the tag.** Only after step 6 exits `0`. The release workflow checks the tag's commit against `main`
   and the Main Test run, builds and verifies the four archives, the grouped v2 schema, and `checksums.txt`, and
   publishes them with GitHub's generated notes.

   ```sh
   git tag -a "v<version>" -m "v<version>" && git push origin "v<version>"
   ```

8. **Replace the generated notes.** Right after the workflow publishes, replace the body with the notes from step 6. The
   generated body is a placeholder until this step runs.

   ```sh
   gh release edit "v<version>" --notes-file <notes-file>
   ```

9. **Verify the published release** before telling anyone it exists: download the four archives and `checksums.txt`, run
   `sha256sum -c checksums.txt`, and compare the grouped schema with the tagged commit, as the release notes say.

## If Something Is Wrong

A defect becomes a **new patch version and a new pin**. Never replace a tag, never re-upload an asset, and never weaken
checksum verification to accommodate a bad artifact. A consumer bootstrap that fails closed on a mismatch is behaving
correctly; the fix is upstream of it.

## Release notes

Every published release carries notes a stranger can act on. A list of pull request titles says that something changed.
It does not say what the change means for a reader, who must act, or whether to pin the release. The standard below
applies to every tag, stable or prerelease, and to the notes a maintainer writes after this procedure publishes the
release.

Notes are public. They must not name a private repository, a machine, a LAN address, or a local path. Step 6 of this
procedure screens the final text before the tag exists.

### Sections

Write these five sections, in this order, with these headings.

#### 1. Summary

Two or three plain sentences. Say what this release is, and whether to pin it. For example, say that it is a fix release
for users of the previous version, and that they should move to it.

#### 2. What changed

Group the items under four headings: `### Fixes`, `### Features`, `### Breaking`, and `### Docs and CI`. Write `None.`
under a heading with no items. Each item is one sentence about a user-visible effect, followed by its pull request link:

```markdown
- `gate run --output json` reports the surface and completed gates.
  ([#123](https://github.com/wahidyankf/rhino/pull/123))
```

Leave out changes a consumer cannot observe, unless the Docs and CI group needs them to explain a required action.

#### 3. Who is affected and what to do

Say who must act and what they do. Cover upgrade or pin advice, known limitations, and any version to avoid, with the
reason. If nobody needs to act, say so in one sentence.

#### 4. Verification

Name the assets and show how to check them:

- the four archives: `rhino-aarch64-apple-darwin.tar.gz`, `rhino-x86_64-apple-darwin.tar.gz`,
  `rhino-aarch64-unknown-linux-gnu.tar.gz`, and `rhino-x86_64-unknown-linux-gnu.tar.gz`;
- `checksums.txt`, which covers the four archives.

Give the check as a command:

```sh
sha256sum -c checksums.txt
```

On macOS, use `shasum -a 256 -c checksums.txt`. Every line must end in `OK`. If you downloaded only some archives, add
`--ignore-missing`. The grouped schema asset `rhino-repo-config-v2.schema.json` is not in `checksums.txt`; say how to
compare it with the tagged commit:
`git show vX.Y.Z:schemas/repo-config/v2.schema.json | cmp - rhino-repo-config-v2.schema.json`.

#### 5. Full Changelog

End with one link to the comparison against the previous release, using the version before this one:

```markdown
**Full Changelog**: https://github.com/wahidyankf/rhino/compare/vPREVIOUS...vTHIS
```

### Rules

- Write plain English. Name the user-visible effect, not the internal change.
- Keep every line within 120 columns.
- Use the release tag exactly, and the previous stable tag for a stable release.
- Do not paste generated notes into the body. The generated list is a source for the items, not the notes.

### Template

```markdown
# rhino vX.Y.Z

## Summary

<what this release is, and whether to pin it>

## What changed

### Fixes

- <one sentence of user-visible effect>. (#N)

### Features

None.

### Breaking

None.

### Docs and CI

- <one sentence>. (#N)

## Who is affected and what to do

<who must act, what they do, known limitations, versions to avoid>

## Verification

Download the four archives, `checksums.txt`, and `rhino-repo-config-v2.schema.json` from this release, then run
`sha256sum -c checksums.txt`. On macOS, use `shasum -a 256 -c checksums.txt`. Every line must end in `OK`. If you
downloaded only some archives, add `--ignore-missing`. Compare the grouped schema with the tagged commit:
`git show vX.Y.Z:schemas/repo-config/v2.schema.json | cmp - rhino-repo-config-v2.schema.json`.

**Full Changelog**: https://github.com/wahidyankf/rhino/compare/vPREVIOUS...vX.Y.Z
```
