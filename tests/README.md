# Tests

The suites that sit beside no one package. The package tests live with their code in [internal/](../internal/README.md).
The [gate registry](../repo-config.yml) names the commands that run each suite.

## Directory Map

- [bdd/](bdd/) — runs the Gherkin corpus in [specs/behaviours/](../specs/behaviours/README.md) against a temporary Git
  repository and a built `rhino`.
- [e2e/](e2e/) — journeys that run the built `rhino` as a child process, and the corpus against that binary.
