# platform/cli

The command line every command shares:

- `parser.go` holds the closed command table, each leaf with its path, category, accepted flags, and summary, and parses
  an invocation against it;
- `router.go` runs the route of the parsed command, rerooting the tree for `--root`, and holds the `version` route;
- `format.go`, `outcome.go`, `report.go`, and `rule_report.go` render reports and refusals in text or JSON; and
- `app.go` owns standard streams, signals, and the exit status. Standard input is read only when a parsed leaf selects
  it, so an ordinary run never blocks on a terminal; a closed reader maps to `141`, never to a finding.

It knows no command's work. The composition root hands it one route for each category in the table.
