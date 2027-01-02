# Scripts

Shell, Node, and Go helpers for RHINO's gates, hooks, workflows, and release build. The
[gate registry](../repo-config.yml) and the [workflows](../.github/workflows/) run them. A file that ends in `.test.sh`
or `.test.mjs` tests the script of the same name. Each Node entry here reads its arguments and environment and calls the
module of the same name in [lib/](lib/), where the logic and its tests are.

## Directory Map

- [build-release.sh](build-release.sh) — builds the release archives and their checksums for one pinned commit.
- [check-commit-message.sh](check-commit-message.sh) — passes one commit message, as Rhino projects it, to commitlint.
- [check-commit-range.sh](check-commit-range.sh) — runs commitlint over each commit of a pull-request range.
- [check-hippo-consumer.sh](check-hippo-consumer.sh) — checks the HIPPO consumer, tier, and worktree contracts.
- [check-hippo-consumer.test.sh](check-hippo-consumer.test.sh) — tests the HIPPO consumer check.
- [check-js-toolchain.mjs](check-js-toolchain.mjs) — checks the mechanical rules of the JavaScript toolchain.
- [check-js-toolchain.test.mjs](check-js-toolchain.test.mjs) — tests the status and output of the toolchain checker.
- [check-markdown-line-length.sh](check-markdown-line-length.sh) — enforces the 120-column Markdown line limit.
- [check-tool-versions.mjs](check-tool-versions.mjs) — checks that `python3`, `jq`, and `uv` report the versions that
  `.mise.toml` pins.
- [check-tool-versions.test.mjs](check-tool-versions.test.mjs) — tests the status and output of the tool-versions
  checker.
- [check-tracked-paths.sh](check-tracked-paths.sh) — refuses a forbidden path anywhere in the Git index.
- [check-tracked-paths.test.sh](check-tracked-paths.test.sh) — tests the tracked-path guard against the declared policy.
- [format-check.sh](format-check.sh) — refuses unformatted shell, Markdown, JSON, YAML, and JavaScript, and rewrites
  nothing.
- [format-staged.sh](format-staged.sh) — formats exactly the paths that Rhino selects.
- [format-staged.test.sh](format-staged.test.sh) — tests staged formatting.
- [hippo-wrapper.test.sh](hippo-wrapper.test.sh) — drives the pinned `./hippo` wrapper offline with a stand-in release.
- [pip-audit.sh](pip-audit.sh) — audits the locked Python tools for known advisories.
- [lib/](lib/) — the Go and JavaScript logic behind the thin entry points here.
- [public-safety/](public-safety/) — the outbound screen for published text, names, and content: its shell wrappers,
  shape set, and Go entry.
- [release-archive/](release-archive/) — a Go program that writes one reproducible release archive.
- [retire-ci-node-npm.mjs](retire-ci-node-npm.mjs) — removes the bundled npm from the CI Node.js before the install.
- [retire-ci-node-npm.test.mjs](retire-ci-node-npm.test.mjs) — tests the status and output of the npm retirement.
- [security-scanners/](security-scanners/) — the local Semgrep rules of the static scan, with their tests.
- [shell-files.sh](shell-files.sh) — prints the one list of shell files that the formatter and the analyser share.
- [shell-lint.sh](shell-lint.sh) — runs the pinned ShellCheck with every optional check enabled.
- [shellcheck.sh](shellcheck.sh) — the pinned ShellCheck wrapper that every analysis goes through.
- [shellcheck.test.sh](shellcheck.test.sh) — tests the ShellCheck pin and the shell-lint gate.
- [test.sh](test.sh) — the full gate: the quick gate, the behaviour and end-to-end suites, and a vulnerability scan.
- [test-integration.sh](test-integration.sh) — the integration target: the tagged suites with the race detector.
- [test-quick.sh](test-quick.sh) — the quick gate: formatting, typecheck, lint, unit tests and coverage, and behaviour
  coverage.
