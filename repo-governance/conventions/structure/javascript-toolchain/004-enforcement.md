---
description: >-
  Ordered continuation of JavaScript Toolchain Convention, covering how each rule is enforced.
when_to_use: >-
  Use after the parent entrypoint routes to this ordered module.
---

# JavaScript Toolchain — Enforcement

[Back to JavaScript Toolchain Convention](../javascript-toolchain.md)

| Rules         | Disposition    | Enforced by                                                                        |
| ------------- | -------------- | ---------------------------------------------------------------------------------- |
| 1-3, 6, 8, 14 | gated          | a `js-toolchain` check on the pull-request surface                                 |
| 4             | partly covered | `js-toolchain` checks installs and retirement order; review checks coverage        |
| 13            | partly covered | `js-toolchain` checks headings and reasons; fit and autofix are reviewed           |
| 5             | gated          | the `js-audit` check on the pull-request surface                                   |
| 7             | gated          | `js-lint` checks the strict run; `js-toolchain` checks categories and flags        |
| 9, 10         | gated          | `format-staged` and `format-check` run oxfmt; `js-toolchain` bans rival formatters |
| 11            | partly covered | `shellcheck`, `tsc`, and the Go gates; review checks the rest                      |
| 12            | unenforced     | by decision: a reviewer judges the document's subject                              |
| 15            | gated          | `js-toolchain` for the pin and options, `js-typecheck` for the `tsc` run           |

A gated rule is enforced once its check exists. Until then, review holds it, and the declaration names the check.
