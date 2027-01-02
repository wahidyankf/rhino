# Scripts

Shell, Node, and Go helpers for RHINO's gates, hooks, workflows, and release build. The
[gate registry](../repo-config.yml) and the [workflows](../.github/workflows/) run them. A file that ends in `.test.mjs`
tests the script of the same name. Each Node entry here reads its arguments and environment and calls the module of the
same name in [lib/](lib/), where the logic and its tests are. A shell file stays only when it is a thin wrapper;
[Shell files](../docs/reference/shell-files.md) gives the disposition of each one.

## Directory Map

- [build-release/](build-release/) — a Go program that builds the release archives and their checksums for one pinned
  commit.
- [check-commit-message.sh](check-commit-message.sh) — passes one commit message, as Rhino projects it, to commitlint.
- [check-commit-range.sh](check-commit-range.sh) — runs commitlint over each commit of a pull-request range.
- [check-hippo-consumer.mjs](check-hippo-consumer.mjs) — checks the HIPPO consumer, tier, and worktree contracts.
- [check-hippo-consumer.test.mjs](check-hippo-consumer.test.mjs) — tests the HIPPO consumer check.
- [check-js-toolchain.mjs](check-js-toolchain.mjs) — checks the mechanical rules of the JavaScript toolchain.
- [check-js-toolchain.test.mjs](check-js-toolchain.test.mjs) — tests the status and output of the toolchain checker.
- [check-markdown-line-length.sh](check-markdown-line-length.sh) — enforces the 120-column Markdown line limit.
- [check-tool-versions.mjs](check-tool-versions.mjs) — checks that `python3`, `jq`, and `uv` report the versions that
  `.mise.toml` pins.
- [check-tool-versions.test.mjs](check-tool-versions.test.mjs) — tests the status and output of the tool-versions
  checker.
- [check-tracked-paths.mjs](check-tracked-paths.mjs) — refuses a forbidden path anywhere in the Git index.
- [check-tracked-paths.test.mjs](check-tracked-paths.test.mjs) — tests the tracked-path guard against the declared
  policy.
- [format-check.mjs](format-check.mjs) — refuses unformatted shell, Markdown, JSON, YAML, and JavaScript, and rewrites
  nothing.
- [format-check.test.mjs](format-check.test.mjs) — tests the format check.
- [format-staged.mjs](format-staged.mjs) — formats exactly the paths that Rhino selects.
- [format-staged.test.mjs](format-staged.test.mjs) — tests staged formatting.
- [hippo-wrapper.test.mjs](hippo-wrapper.test.mjs) — drives the pinned `./hippo` wrapper offline with a stand-in
  release.
- [pip-audit.sh](pip-audit.sh) — audits the locked Python tools for known advisories.
- [lib/](lib/) — the Go and JavaScript logic behind the thin entry points here.
- [public-safety/](public-safety/) — the outbound screen for published text, names, and content: its shell wrappers,
  shape set, and Go entry.
- [release-archive/](release-archive/) — a Go program that writes one reproducible release archive.
- [retire-ci-node-npm.mjs](retire-ci-node-npm.mjs) — removes the bundled npm from the CI Node.js before the install.
- [retire-ci-node-npm.test.mjs](retire-ci-node-npm.test.mjs) — tests the status and output of the npm retirement.
- [security-scanners/](security-scanners/) — the local Semgrep rules of the static scan, with their tests.
- [shell-files.sh](shell-files.sh) — prints the one list of shell files that the formatter and the analyser share.
- [shell-lint.mjs](shell-lint.mjs) — runs the pinned ShellCheck with every optional check enabled.
- [shell-lint.test.mjs](shell-lint.test.mjs) — tests the shell-lint gate.
- [shellcheck.mjs](shellcheck.mjs) — the pinned ShellCheck wrapper that every analysis goes through.
- [shellcheck.test.mjs](shellcheck.test.mjs) — tests the ShellCheck pin.
- [test.sh](test.sh) — the full gate: the quick gate, the behaviour and end-to-end suites, and a vulnerability scan.
- [test-integration.mjs](test-integration.mjs) — the integration target: the tagged suites with the race detector.
- [test-integration.test.mjs](test-integration.test.mjs) — tests the status, output, and root of the integration entry.
- [test-quick.sh](test-quick.sh) — the quick gate: formatting, typecheck, lint, unit tests and coverage, and behaviour
  coverage.
