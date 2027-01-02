# Tests

The suites that sit beside no one package. The package tests live with their code in [internal/](../internal/README.md).
The [gate registry](../repo-config.yml) names the commands that run each suite.

## Directory Map

- [bdd/](bdd/) — runs the Gherkin corpus in [specs/behaviours/](../specs/behaviours/README.md) against a temporary Git
  repository and a built `rhino`. [bdd/publicsafety/](bdd/publicsafety/) holds the public-safety gate's step registry
  and runs it over real files and real Git.
- [e2e/](e2e/) — journeys that run the built `rhino` as a child process, and the corpus against that binary.
  [e2e/publicsafety/](e2e/publicsafety/) runs the built gate and its shell wrappers.
