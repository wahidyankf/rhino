# Semgrep Rule Files

One YAML file per rule, named after the rule's id. Each file holds a single rule, so that `semgrep --test` can pair it
with the test file named after the same id in [`../tests/`](../tests/README.md).
