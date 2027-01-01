# Semgrep Rule Tests

One test file per rule, named after the rule's id, with `ruleid` and `ok` annotations. A workflow rule's test ends in
`.test.yml`, the name Semgrep needs for a YAML target. These files are intentionally insecure, so the scan skips this
directory, as the `.semgrepignore` file at the repository root records. The shell inputs still pass ShellCheck and the
formatter. Run the tests with the `semgrep-rule-tests` gate.
