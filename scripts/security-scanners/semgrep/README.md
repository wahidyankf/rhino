# Semgrep Rules

Local rules for the static scan of the languages that `gosec` does not cover: JavaScript, shell, and GitHub workflows.
The scan runs offline: it loads no registry rules, sends no metrics, and skips the version check, and it fails on any
finding.

Each rule is one YAML file in [`rules/`](rules/README.md), named after its id. Its test is one file in
[`tests/`](tests/README.md) named after the same id, where `ruleid` marks the next line as a match and `ok` marks it as
no match. The `semgrep-rule-tests` gate runs the tests, and the `semgrep` gate scans the repository with the rules.

## JavaScript Rules

| Rule                                  | Catches                                                            |
| ------------------------------------- | ------------------------------------------------------------------ |
| `js-eval-nonliteral`                  | `eval` of a value that is not a string literal                     |
| `js-new-function-nonliteral`          | `new Function` with an argument that is not a string literal       |
| `js-vm-nonliteral`                    | `vm` run functions with code that is not a string literal          |
| `js-child-process-nonliteral-command` | `exec` and `execSync` with a command that is not a string literal  |
| `js-shell-true`                       | spawn options with `shell: true`                                   |
| `js-unsafe-deserialization`           | `node-serialize` unserialize, or YAML loaded with an unsafe schema |
| `js-world-writable-mode`              | an octal chmod, mkdir, or mode whose other-write bit is set        |
| `js-umask-zero`                       | `process.umask` with zero, which masks no permission bits          |
| `js-hardcoded-secret-assignment`      | a credential-named variable given a literal of 8+ characters       |
| `js-hardcoded-secret-token`           | the shape of an AWS key, a GitHub token, or a private key block    |

## Shell Rules

These read every `*.sh` file, `hippo`, the hooks in `.husky/`, and the workflow files. A comment line never matches.
They read text, not syntax, so a match inside a quoted string is reported too.

| Rule                           | Catches                                                   |
| ------------------------------ | --------------------------------------------------------- |
| `sh-eval`                      | `eval`, which runs its arguments as shell text            |
| `sh-download-piped-to-shell`   | `curl` or `wget` output piped to a shell                  |
| `sh-tls-verification-disabled` | `curl -k`, `wget` or Git with certificate checks off      |
| `sh-world-writable-mode`       | a chmod, mkdir, or install mode that every user can write |
| `sh-umask-zero`                | `umask 0`, which masks no permission bits                 |

## Workflow Rules

| Rule                           | Catches                                                         |
| ------------------------------ | --------------------------------------------------------------- |
| `gha-unpinned-action`          | an action that is not named by a full commit SHA                |
| `gha-run-expression-injection` | event data or inputs written into a `run` script as expressions |
| `gha-pull-request-target`      | the `pull_request_target` trigger                               |
| `gha-write-all-permissions`    | `permissions: write-all`                                        |

Secrets in every file type are the job of the public-safety scan, not of these rules.

## Narrowed Rule Scope

The scan skips only the rule test inputs, which the `.semgrepignore` file at the repository root names. Those inputs are
intentionally insecure.

- `js-hardcoded-secret-assignment` skips `*.test.*` files. Tests hold synthetic credential literals on purpose.
- `js-hardcoded-secret-assignment` reads a value only when it is not one of these: a path (a leading `/`, `./`, or
  `../`, or a trailing `/` for a key prefix), prose (letters in words separated by single spaces), an UPPER_CASE
  environment variable name, or the literal `password`. A base64 value with `/` inside it is still reported. A base64
  value that starts with `/` is not reported; that is the cost of the leading-slash exclusion.
- `js-world-writable-mode` reads only octal forms: a leading `0` (the legacy `0NNN` form) or the `0o` prefix. A bare
  decimal is not octal in JavaScript, so `mode: 256` (which is `0o400`) is not read.
