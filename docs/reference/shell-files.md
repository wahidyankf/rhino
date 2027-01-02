# Shell Files

A shell file stays only when it is a thin wrapper: it prepares an environment or passes arguments to one program, with
no loop, branch logic, or text parsing that is worth a test. A file with logic moves, test-first, to Node, or to Go
where it is a command-line tool. Download launchers that must run before any toolchain exists and Git hook shims stay
shell. Lint-rule fixtures are test data.

A Node port has a thin entry in `scripts/`, its logic in `scripts/lib/`, and `node:test` files beside both, inside a
pull-request coverage gate. A ported test suite is one `node:test` file. A Go port is a program in its own directory of
`scripts/`, and the quick gate holds its coverage. Batches 1 and 2 are done, so their shell files are gone from the
tree. Each `Node` row of a batch names the `.mjs` file that replaced the shell script or test of the same name, each
`Go` row names the program directory that replaced the script of that name, and the reason says why that one was ported.
A file name without a directory is in `scripts/`, apart from `hippo` at the root.

| File                                    | Disposition   | Reason                                                    |
| --------------------------------------- | ------------- | --------------------------------------------------------- |
| `.husky/commit-msg`                     | Stays         | Git hook shim: passes the message file to one program.    |
| `.husky/pre-commit`                     | Stays         | Git hook shim: runs one program.                          |
| `.husky/pre-push`                       | Stays         | Git hook shim: runs one program with the ref updates.     |
| `hippo`                                 | Stays         | Download launcher that runs before any toolchain exists.  |
| `check-commit-message.sh`               | Stays         | Thin wrapper: pipes one variable to commitlint.           |
| `check-commit-range.sh`                 | Stays         | Thin wrapper: checks two arguments and runs commitlint.   |
| `check-markdown-line-length.sh`         | Stays         | Thin wrapper: runs markdownlint from the root.            |
| `pip-audit.sh`                          | Stays         | Thin wrapper: exports the pins that uv audits.            |
| `shell-files.sh`                        | Stays         | One Git query and fixed names, sorted: no loop or branch. |
| `test.sh`                               | Stays         | A straight list of suite commands: no loop or branch.     |
| `public-safety/check.sh`                | Stays         | Thin wrapper: runs the gate through `run.sh`.             |
| `public-safety/check-commit-message.sh` | Stays         | Thin wrapper: passes one variable to the screen.          |
| `public-safety/public-safety.sh`        | Stays         | Thin wrapper: passes its arguments to `run.sh`.           |
| `public-safety/run.sh`                  | Stays         | Launcher: builds one Go program and runs it in its place. |
| `sh-download-piped-to-shell.sh` (1)     | Stays         | Lint-rule fixture: test data.                             |
| `sh-eval.sh` (1)                        | Stays         | Lint-rule fixture: test data.                             |
| `sh-tls-verification-disabled.sh` (1)   | Stays         | Lint-rule fixture: test data.                             |
| `sh-umask-zero.sh` (1)                  | Stays         | Lint-rule fixture: test data.                             |
| `sh-world-writable-mode.sh` (1)         | Stays         | Lint-rule fixture: test data.                             |
| `check-hippo-consumer.mjs`              | Node, batch 1 | Policy rules and text matching.                           |
| `check-hippo-consumer.test.mjs`         | Node, batch 1 | Test suite with fixtures and assertions.                  |
| `check-tracked-paths.mjs`               | Node, batch 1 | Index handling, signal clean-up, and report parsing.      |
| `check-tracked-paths.test.mjs`          | Node, batch 1 | Test suite with fixtures and assertions.                  |
| `format-check.mjs`                      | Node, batch 1 | Loops over the file list and chains two formatters.       |
| `format-staged.mjs`                     | Node, batch 1 | Loops over paths and chooses which to format.             |
| `format-staged.test.mjs`                | Node, batch 1 | Test suite with assertions.                               |
| `shell-lint.mjs`                        | Node, batch 1 | Loops over the file list.                                 |
| `shellcheck.mjs`                        | Node, batch 1 | Pin parsing, digests, and refusals.                       |
| `shellcheck.test.mjs`                   | Node, batch 1 | Test suite with fixtures and assertions.                  |
| `build-release/`                        | Go, batch 2   | Release tool: validates inputs, builds a platform matrix. |
| `hippo-wrapper.test.mjs`                | Node, batch 2 | Test suite with fixtures and assertions.                  |
| `test-integration.mjs`                  | Node, batch 2 | Branches on whether the host can deny the network.        |
| `test-quick.sh`                         | Node, later   | Step logic, coverage merging, and a smoke test.           |

(1) The fixture is in `scripts/security-scanners/semgrep/tests/`.
