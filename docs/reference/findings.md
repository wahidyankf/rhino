# Findings

This page records the stable finding kinds for grouped-v2 validation leaves. Command-specific operation status is
defined by [the command reference](./cli.md) and the executable v0.4 corpus.

A finding is one violation of one declared rule. Findings go to stderr, one per line, sorted, in a fixed shape:

```text
[<category>] <path>[:<line>]: <message>[ (<key>=<value>, ...)]
```

The `[<category>]` prefix is atomic rather than assembled from the command path, so `grep '\[word-budget\]'` gets that
validator's output and nothing else, however the command was spelled on the way in.

`metadata validate` reports a second shape, the one it has used since `v0.3.0`:

```text
[<category>] <path>:<line>:<column> <kind>[ <field>] <message>
```

The field is left out when the rule names none, and `1:1` stands for a finding about the file rather than one of its
lines. The two shapes coexist deliberately: a consumer's stored output may not change because a new command arrived.

`harness adapters validate`, `env validate`, and `toolchain validate` report a third, shorter shape, described in
[their own sections](#harness-adapters).

Every finding carries a **kind** — a stable identifier for the rule, not prose. The kind is what a consumer filters on,
so it is never reworded to improve a message. In JSON it is the `kind` field of each violation. In text, the second
shape prints it after the position; the first shape prints only the message, so filter on the kind through
`--output json`.

## Word budget

| Kind                  | Means                                                          |
| --------------------- | -------------------------------------------------------------- |
| `word-limit-exceeded` | A governed file is longer than the limit its surface declares. |

Details: `words` (what was counted) and `limit` (what was declared). The limit is inclusive — a file exactly at the
declared count passes.

## Directory map

| Kind                    | Means                                                                   |
| ----------------------- | ----------------------------------------------------------------------- |
| `missing-readme`        | A directory inside a mapped tree has no `README.md`.                    |
| `missing-directory-map` | A README exists but has no `## Directory Map` section.                  |
| `missing-map-entry`     | A direct sibling is not listed in the map.                              |
| `invalid-map-entry`     | An entry does not name a direct sibling by a relative path that exists. |

A map entry may address a sibling directly, or a subdirectory through that subdirectory's own `README.md`. It may not be
absolute, carry a scheme, use `..`, or reach deeper than one sibling: a map is a claim about _this_ directory.

A section with no entries is an empty map, not a missing one — a directory holding nothing beside its README has a
complete map.

## File naming

| Kind                 | Means                                                                             |
| -------------------- | --------------------------------------------------------------------------------- |
| `invalid-md-name`    | A governed file is not named in the style its surface declares.                   |
| `fragmented-md-name` | A governed file's name ends in `-part-<n>`, `-continuation-<n>`, or `-continued`. |

Detail: `prefix` on a `path-prefixed` surface — the prefix the file's own directory encodes to, which is what its name
has to begin with.

An exempt file is named by no style at all, so it produces no finding and is not counted as inspected.

## Front matter

| Kind                        | Means                                                                |
| --------------------------- | -------------------------------------------------------------------- |
| `unterminated-frontmatter`  | A block opens with `---` and never closes.                           |
| `missing-frontmatter-key`   | A key the surface requires is not present.                           |
| `invalid-frontmatter-value` | A value is outside its declared set, or is not an ISO calendar date. |
| `forbidden-frontmatter-key` | A key the surface forbids is present.                                |

Detail: `value` on `invalid-frontmatter-value` — what was written, quotes removed.

`unterminated-frontmatter` is reported instead of the keys, not alongside them: everything after the opener reads as
front matter to the end of the file, so no key in it can be trusted. A missing key is reported at line 1, because an
absence has no position of its own.

## Heading hierarchy

| Kind                 | Means                                                                           |
| -------------------- | ------------------------------------------------------------------------------- |
| `missing-h1`         | A governed file declares no level-1 heading, where the repository requires one. |
| `multiple-h1`        | A second level-1 heading appears in a file permitted only one.                  |
| `heading-level-jump` | A heading drops further below its predecessor than the repository allows.       |

Detail: `jump` on `heading-level-jump` — how many levels were skipped.

`missing-h1` is reported at line 1; `multiple-h1` at each extra heading, so a file with three reports two. The first
heading in a document is never a jump: it establishes the level the rest are measured from.

## README index

| Kind                          | Means                                                                                |
| ----------------------------- | ------------------------------------------------------------------------------------ |
| `missing-readme-index`        | A declared tree, or under `every-directory` any directory in it, has no `README.md`. |
| `missing-readme-index-child`  | A tree declaring `require-direct-children` has a direct child its README omits.      |
| `missing-readme-index-target` | Under `every-directory`, an index links a relative path the repository lacks.        |
| `missing-readme-annotation`   | A declared annotation file is absent, or does not contain its declared text.         |

Detail: `child` on `missing-readme-index-child` — the child the index does not link. `target` on
`missing-readme-index-target` — the repository-relative path the link resolves to.

Under `every-directory`, each index reports its own omissions, so a nested directory's missing child is reported against
that directory's `README.md`. See [README index completeness](v0-4-configuration.md#readme-index-completeness).

This validator and the directory map are different rules a repository chooses between: the directory-map one also wants
a `## Directory Map` section.

## Emoji convention

| Kind                       | Means                                                  |
| -------------------------- | ------------------------------------------------------ |
| `emoji-in-prohibited-file` | A line of a prohibited file holds an emoji code point. |

Detail: `codePoint` — the first offending code point on the line, as `U+XXXX`.

One finding per line rather than per code point: three emoji on one line are one edit. Only the prohibition is checked,
never the permission.

## Internal links

- `internal-link-missing` — A local link resolves to nothing in the repository.
- `internal-link-outside-repository` — A local link resolves outside the repository root, or passes through a symbolic
  link, which RHINO never follows.
- `internal-link-malformed` — A link's target cannot be interpreted as a path.

Fragment-only links (`#section`) and links carrying a scheme (`https:`, `mailto:`) are skipped rather than reported —
reporting on them is what "internal link" excludes.

## Mermaid

- `mermaid-accessibility` — A colour is undeclared, misplaced, or too low in contrast, or an accessible title or
  description is missing.
- `mermaid-legibility` — A label segment is longer than the declared limit.
- `diagram-authoring-rule` — A repository declaring `authoring-rule: plain-text` carries a Mermaid diagram.

`mermaid-legibility` details: `segment` (`node` or `edge`), `measured`, and `limit`. A label is measured **as it is
seen**: HTML entities are decoded, markup is stripped, and a line break (`<br>`, `<br/>`, `<br />`, or a literal `\n`)
splits a label into segments measured separately, because two short lines are legible where one long line is not.

`mermaid-accessibility` covers colour and description. Colour may be set only inside a `classDef`; a `style`,
`linkStyle`, or inline colour is reported wherever it appears. Every colour a `classDef` sets must be a six-digit hex
value such as `#0173B2`, drawn from the palette declared for its role — `fill-colors`, `edge-colors`, or `text-colors`.
A class that sets a `fill` must also set a `stroke` that differs from the fill, so the shape keeps a visible boundary,
and a text `color`, so its label does not inherit an unknown one. A class that sets only a text colour is reported,
because nothing makes it legible; a `stroke` alone is a valid outline-only class. Text on a fill must meet the
normal-text contrast threshold of 4.5:1. That finding carries two details: `ratio`, the measured contrast to two
decimals, and `threshold`, `4.5`. Contrast is measured only when both the fill and the text colour are declared, so an
undeclared colour is reported once. Under `authoring-rule: rendered`, a diagram that declares no `accTitle` or no
`accDescr` is reported too.

Five optional keys add checks and change none of the above while they are absent:

- `exclude` lists path globs the Mermaid scan leaves out. Declared, it replaces `scan.exclude-directories` for this
  command only, and a `--file` selection naming an excluded path is skipped.
- `require-default-class: true` reports a flowchart, class, entity-relationship, or requirement diagram that declares no
  `classDef default`, or one that omits `fill`, `stroke`, or `color`. A state diagram is never asked for one because the
  renderer ignores it.
- `allowed-types` lists the diagram types the repository renders, by the first word of the declaration. A type outside
  the list is reported as `mermaid-accessibility`, and a listed type RHINO cannot parse still receives the checks that
  need no grammar: accessible title and description, colour outside a class, and a theme override. Declaring the key
  also reads a colour by what it is assigned to, so `fixes PR #123` in a label is not a colour, and it reports a
  sequence-diagram `box` that names a colour.
- `forbid-theme-overrides: true` reports each `%%{init}%%` directive and each front-matter `theme`, `themeVariables`, or
  `themeCSS` line.
- `canvas-colors` lists the canvases, as six-digit hex colours, that a filled class must stay visible against. A class
  whose fill and outline both measure below 3:1 against a canvas is reported with `ratio`, `threshold` (`3.0`), and
  `canvas`. The larger of the fill and outline ratios counts, so a pale fill with a black outline passes on white.

## License

| Kind                          | Means                                                      |
| ----------------------------- | ---------------------------------------------------------- |
| `missing-license`             | A declared license path holds no file.                     |
| `license-identifier-mismatch` | A declared identifier does not appear in the license.      |
| `license-digest-mismatch`     | The license's SHA-256 digest is not the declared `sha256`. |

Detail: `identifier` on `license-identifier-mismatch` — the identifier that is missing.

## Vendor terms

| Kind                    | Means                                                                    |
| ----------------------- | ------------------------------------------------------------------------ |
| `forbidden-vendor-term` | A declared forbidden term appears in a file outside its exact exception. |

Detail: `term` — the forbidden term found.

## Governance layers

| Kind                             | Means                                                  |
| -------------------------------- | ------------------------------------------------------ |
| `missing-governance-layer`       | A layer the declared order names is absent.            |
| `unexpected-governance-layer`    | An entry under the layer root is not a declared layer. |
| `missing-governance-category`    | A category declared for a layer is absent.             |
| `unexpected-governance-category` | A directory inside a layer is not declared for it.     |

## Traceability

| Kind                                | Means                                                            |
| ----------------------------------- | ---------------------------------------------------------------- |
| `missing-traceability-artifact`     | A declared artifact's path holds no file.                        |
| `missing-traceability-relationship` | A declared relationship has no local link from source to target. |

Detail: `target` on `missing-traceability-relationship` — the artifact the source does not link.

## Quality gates

| Kind                                 | Rule | Means                                                             |
| ------------------------------------ | ---- | ----------------------------------------------------------------- |
| `unexpected-workflow-entry`          | QG01 | The workflow root holds more than `README.md` and the groups.     |
| `missing-quality-gate-file`          | QG02 | A declared family has no gate or propagation in the gate group.   |
| `misplaced-quality-gate-file`        | QG03 | A gate or propagation under the root sits outside the gate group. |
| `undeclared-quality-gate-family`     | QG03 | A gate or propagation in the gate group has no declared family.   |
| `missing-gate-heading`               | QG04 | A gate lacks a declared gate heading.                             |
| `gate-heading-out-of-order`          | QG04 | A gate heading appears before one it must follow.                 |
| `missing-propagation-heading`        | QG05 | A propagation lacks a declared propagation heading.               |
| `unbounded-gate-cycles`              | QG06 | A gate has no `max-cycles` row, or one outside 1 to 3.            |
| `retired-gate-input`                 | QG06 | A gate names a declared retired input.                            |
| `unknown-gate-verdict`               | QG07 | The verdict section names an undeclared verdict.                  |
| `missing-gate-agent`                 | QG08 | `agents` lacks a family's judge or repairer agent file.           |
| `unpaired-workflow-module-directory` | QG10 | A directory in a group has no sibling `<name>.md`.                |
| `unexpected-workflow-module-entry`   | QG10 | A module directory holds more than `README.md` and `NNN-*.md`.    |
| `missing-workflow-module-index`      | QG10 | A module directory has no `README.md`.                            |
| `unlisted-workflow-module`           | QG10 | A module directory's `README.md` does not link a module.          |
| `unnecessary-workflow-split`         | QG11 | A workflow and its modules fit its entrypoint's `fail` limit.     |

Details: `rule` on every kind; `family` on the QG02, QG03 undeclared, and QG08 kinds; `heading` on the QG04 and QG05
kinds; `input` on `retired-gate-input`; `verdict` on `unknown-gate-verdict`; `words` and `limit` on
`unnecessary-workflow-split`. QG09, a `defaults.max-cycles` outside 1 to 3, is a configuration error with exit `2`, not
a finding.

## Metadata

Twenty-three kinds, all prefixed `metadata-`. They divide into what the front matter is:

- **Shape** — `metadata-frontmatter-malformed`, `metadata-frontmatter-unterminated`
- **Keys** — `metadata-required-key-missing`, `metadata-unknown-key`, `metadata-duplicate-key`, `metadata-key-order`
- **Values** — `metadata-empty-value`, `metadata-null-value`, `metadata-scalar-required`,
  `metadata-folded-scalar-required`
- **Arrays** — `metadata-array-required`, `metadata-array-empty`, `metadata-array-duplicate`, `metadata-array-order`
- **Identity** — `metadata-name-format`, `metadata-name-path-mismatch`
- **Prose** — `metadata-description-form`, `metadata-description-length`, `metadata-when-to-use-length`,
  `metadata-when-to-use-sentences`, `metadata-routing-not-distinct`
- **Vocabulary** — `metadata-capability-unknown`, `metadata-tier-unknown`

The schema a document is held to is selected by its path, not declared in the document: the path already supplies every
identity the schema omits.

## Harness adapters

`harness adapters validate` compares every declared adapter with the bytes generation would write. It reports one line
per path on stderr, in the shape `[harness-adapters] <path>: <kind>`; under `--output json` the `findings` array on
stdout carries the same `<path>: <kind>` strings.

- `missing-adapter` — An adapter generation would write is absent.
- `divergent-adapter` — An adapter exists and differs from what generation would write.
- `stale-adapter` — A file under a generated family root is not one generation would write.
- `non-text-adapter` — An adapter path holds bytes that are not text.
- `unreadable-adapter` — An adapter path cannot be read; the line ends with the reason after a `: `.
- `stale-marker` — A file `harness.marker-surfaces` declares claims `Rhino generated` output, and no adapter family or
  exact path covers it. The scan never opens a declared machine-local file.

These four apply only when [`harness.machine-local`](v0-4-configuration.md#machine-local-adapters) is declared:

- `tracked-adapter` — Git tracks a file of a machine-local agent-adapter family.
- `tracked-local-file` — Git tracks the file `harness.machine-local.file` or `context.file` names.
- `missing-example` — The tracked example `harness.machine-local.example` or `context.example` names is absent.
- `invalid-example` — That example cannot be used; the line ends with the reason after a `: `, which names keys and no
  value.

With `harness.machine-local`, validation reports the other kinds for committed families only. Untrack a file, rather
than regenerate it, to clear the two tracked kinds.

`harness adapters generate` writes exactly the files that clear every kind but `stale-marker` and the four above.
Generation owns no file a marker surface names, so it still writes its adapters, then refuses with
`rhino.harness.refused` and exits `2`. The refusal names each stale marker: under text output it is one `rhino:` line on
standard error, and under `--output json` it is the error document, with the markers in its message. Validation reports
the same markers as findings and exits `1`. Remove the marker, or the region it labels, by hand.

## Environment

`env validate` reports `[environment-validate] <path>: <kind>` on stderr, followed by ` (<key>)` when the finding is
about one key. Under `--output json` each entry of `findings` carries `rule`, `path`, and `key`. A key is named; a value
never is.

- `declared-but-unread` — A key a contract declares is read by no detected source.
- `read-but-undeclared` — A detected source reads a key no contract declares.
- `declared-source-unread` — A path a detector declares does not exist. One that exists and cannot be read, or lies
  behind a symbolic link, refuses the run with exit `2` and `rhino.file.unreadable`.
- `unsupported-dynamic-access` — A detected source reads a key whose name is computed, reported as `<dynamic>`.
- `staged-environment-file` — A path the Git index adds or changes matches a forbidden staging pattern and no allowed
  one. A staged deletion is never reported.

The vault kinds below report only when `environment.vault` is declared. Each one names a path or a name, never a value.

- `vault-manifest-invalid` — A vault shape rule is broken, among others: an unknown provider, a server that is not
  `https://`, a bad prefix or environment set, a missing `reason` or a missing `by` on a derived or generated entry, a
  `mode` string that is not an octal file mode such as `"rw-r--"`, a duplicate path, an exact path that another entry's
  glob covers, a `templates` row whose `path` or `for` is a glob or whose `for` names no entry, a field its entry's
  class never reads (the fields each class reads are listed in v0-4-configuration.md), a duplicate item name, a `keys`
  item whose `field` is not `password`, a per-key reference (a `keys` item that sets `env`) that names no item another
  entry owns, a `github.workflows` glob that is absolute, climbs with `..`, or leaves a `[` unclosed, or a GitHub secret
  with no name or source. It names the entry by its path, its consumer, or its index in `environment.vault.entries`; the
  template by its path, or its index when the path is not exact; the item name for a duplicate or a refused reference;
  `github.workflows` with the glob; or `github.secrets` for a GitHub secret. `env validate` reports each one as a
  finding with exit `1`, and the vault commands refuse a manifest that has one with exit `2`. An unquoted `mode`, such
  as `mode: 0600`, is not a finding: the configuration is refused when it loads, with exit `2` and
  `rhino.config.unusable`, for `env validate`, `env pull`, `env push`, and `env diff`.
- `vault-name-grammar` — A derived item name has a segment outside the closed environment set or not in kebab-case,
  including the `env` of a per-key reference. It names the entry's path and the item name. A reference whose `env` is
  outside the set also gives `vault-manifest-invalid`, unless another entry owns that item.
- `vault-unclassified-ignored-file` — Git ignores a file that a declared pattern matches, and no entry classifies it.
  The file is named and never opened.
- `vault-unclassified-template` — A tracked `*.example` file is named by no `templates` row and by no entry's exact
  `path`. A glob entry does not name a template, so a broad glob cannot classify one.
- `vault-github-unlisted-reference` — A tracked workflow matching `github.workflows` reads a `secrets` or `vars` name
  that the manifest does not list, or reads one that cannot be resolved to a single name. It names the workflow and the
  reference, which is one of:
  - `secrets.X` or `vars.X`, from the dotted form or the bracket form `secrets['X']` or `secrets["X"]`;
  - `secrets[dynamic]` or `vars[dynamic]`, for an index that is an expression;
  - `secrets (whole context)` or `vars (whole context)`, for a read of the whole context such as `toJSON(secrets)`;
  - `secrets: inherit`, for a job that passes every secret on, written as a block key or as an entry of a flow mapping.

  The rule reads two surfaces of a workflow and nothing else: each `${{ }}` expression, and each bare `if:` value. So a
  `secrets` or `vars` word in a run script, a document, or a path is not a reference. Inside an expression, a quoted
  string literal is not read, and a context word is a read only as a whole word that is not a property of another value:
  `github.secrets` is not a read. A `${{ }}` expression inside a YAML comment is still read.

  Listed names compare case-insensitively, so `x` matches a listed `X`. GitHub documents this for secrets: names are
  "Case insensitive when referenced. GitHub stores secret names as uppercase regardless of how they are entered"
  ([Naming your secrets][github-secrets]). GitHub documents the same rule for configuration variables ([Naming
  conventions for configuration variables][github-variables]). The docs say nothing about the case of the `secrets` and
  `vars` context names, so the rule reads those case-insensitively as well: `SECRETS.X` reads the `secrets` context.
  That is the safe direction, because a case variant of an unlisted name is then reported.

  A reference is listed when the manifest lists its name in `github.secrets` or `github.variables`, or when it is a
  built-in secret.

- `vault-github-source-unknown` — A listed GitHub secret names a source that matches no vault item. It names
  `github.secrets` and the secret.

An allowlist entry can suppress every kind except `staged-environment-file` and the vault kinds. A declared check that
cannot read Git names exits `2` with `rhino.repository.unusable`, and a workflow it cannot read exits `2` with
`rhino.file.unreadable`. A tracked workflow deleted only in the working tree is such a workflow: Git still lists it, so
the check exits `2` rather than report a tree it did not read.

The vault rules have these limits. Two globs that overlap each other are not compared, so an overlap between two globs
is not reported. The rules recognise the `*.example` template suffix only. The workflow scan reads only the surfaces
named above, so a reference written anywhere else in a workflow is not reported. Names compare case-insensitively, as
described in the workflow rule above.

The workflow scanner has these known limits. The first three leave a read unscanned. The last two report more than they
must:

- A single-quoted `if:` scalar, such as `if: 'secrets.X != '''`, is not scanned, because the scanner reads its leading
  quote as the start of a string literal.
- A `}}` inside a string literal ends the `${{ }}` expression early, so a read after it in the same expression is not
  scanned.
- A flow mapping such as `{ if: ... }` is not read as an `if:` value.
- A trailing `# comment` on an `if:` line is part of the value that is scanned, so a `secrets` or `vars` word in that
  comment is reported.
- `secrets [ 'X' ]` with a space before the bracket is reported as a whole-context read. That is the safe direction.

[github-secrets]: https://docs.github.com/en/actions/reference/security/secrets
[github-variables]: https://docs.github.com/en/actions/reference/workflows-and-actions/variables

## Vault transfer

`env pull`, `env push`, and `env diff` report their findings with exit `1`. Each finding is one line on standard error,
`[env-<operation>] <class> <name>`, sorted by class and name. The name is an entry path, a key name, or an item name,
and no finding ever carries a value:

- `item-missing` — The vault holds no item of the exact name for a key, a file entry's secure note, or a resident entry.
  The name is the key for an env entry, the entry's path for a file entry, and the item's name for a resident entry.
- `item-ambiguous` — The vault holds more than one item of the exact name, or the one item it holds is of the other
  kind: a secure note where a login belongs, or a login where a secure note belongs. Matching is exact, so an item whose
  name only contains the expected name is never used.
- `local-missing` — A declared local file, or a key the local file should hold, is absent.
- `local-differs` — `pull` found a local file that differs from the vault, and `--force` was not given.
- `vault-differs` — A vault value differs from the local file. `push` reports it without `--overwrite`; `diff` always
  reports it. A per-key reference is never reported by `push`, because `push` skips it.
- `undeclared-key` — A local env file holds a key the manifest does not declare.
- `attachment-missing` — A file entry's secure note holds no generation of its file.
- `mode-differs` — `diff` found a local file whose permission bits differ from the mode its entry declares, or from
  `0600` when the entry declares none. The name is the path, and no value is compared. `pull` repairs the mode in place
  without `--force` when the bytes already match.

A resident entry holds no file. `env pull` and `env push` skip it. `env diff` checks only that its login item is held
exactly once under its name, and reports `item-missing` or `item-ambiguous` under that name.

These refusals exit `2` with `rhino.vault.refused`. A refusal raised while planning stops the run before any write:

- `bw status` or `bw list items` answers something this build does not decode;
- an attachment download, such as a file entry's newest generation, does not produce exactly one regular file. RHINO
  never uses an older generation in its place;
- a login item whose password the vault holds as null, under `env pull`, `env push`, or `env diff`, because no value can
  be read from it;
- a login value holds a line break, under `env pull`, because an env file cannot hold it on one line.

A refusal raised while applying can leave the writes made before it in place:

- `bw get item` answers something this build does not decode, or is `null`; `bw create item` or `bw create attachment`
  answers something this build does not decode; an upload does not name the uploaded attachment, an attachment name is
  empty, `.`, `..`, or holds a path separator, or an item cannot be encoded for the provider;
- the read-back of an uploaded generation under `env push`, a `bw get attachment` download, does not produce exactly one
  regular file;
- an uploaded generation under `env push` does not read back equal to the bytes it was meant to store. RHINO deletes
  that unverified upload and keeps every older generation.

Generation names are `<basename>.gNNNN`: four digits at least, zero-padded below ten thousand, and never with a leading
zero beyond that padding. Generation zero is never a generation. `push --overwrite` keeps the newest previous generation
and removes every older one, and only after the new generation verifies.

`--force` on `env pull` replaces a local file that differs from the vault. A local file that holds no UTF-8 text refuses
every vault command that reads it with exit `2`, `--force` included, so such a file must be moved or removed by hand.
`env pull` plans the vault side first: when a declared entry's vault item is missing or ambiguous, it reports that
finding with exit `1` and never reads the local file.

A vault run is not transactional. A session check refuses before any write, but a later apply step can fail after
earlier writes have landed, and those writes stay in place. Running the same command again converges on the declared
state, because an entry that already matches is left alone. Each step first checks that `bw` is on the path and
executable. A `bw` that is missing or cannot be executed at that check exits `127` or `126`, not `2`, under the same
`rhino.vault.unavailable` code; see [exit codes](exit-codes.md).

Text mode also prints one summary line on standard output. JSON mode reports one object with `command`, `count`,
`findings`, `schemaVersion`, and `status`; see [JSON output](./json-output.md).

## Toolchains

`toolchain validate` reports `[toolchain-validate] <id>: <kind>` on stderr for each required toolchain that fails its
probe. Under `--output json` each entry of `findings` carries `toolchain` and `rule`. The probe's own output is never
reported.

| Kind               | Means                                                            |
| ------------------ | ---------------------------------------------------------------- |
| `unavailable`      | The probe could not be started.                                  |
| `probe-failed`     | The probe ran and exited non-zero.                               |
| `version-mismatch` | The probe's parsed output does not match the declared `version`. |

A toolchain that is not `required` reports nothing.

## Gates

`gate run` reports no findings of its own. It reports which gate ran and whether it passed, and the exit code carries
the verdict: `1` when a check child exits non-zero or ends by a signal, when a mutation child exits non-zero, or when a
`pull-request` replay of a mutation changes a selected file; `2` when a mutation child ends by a signal; `127` when a
child was not found; and `126` when one was found and could not be executed. A child's own streams are never repeated.

## Gate wiring

`gate wiring validate` prints one finding per line, sorted by path, line, and kind, in this shape:

```text
[gate-wiring] <path>[:<line>] <kind>[ <field>]: <message>
```

- `W01` — A surface that holds gate entries is called by no hook and no workflow step. A surface a trigger starts
  (`main`, `scheduled`, or `manual`) needs a workflow with that trigger to make the call.
- `W02` — A hook or workflow step calls `gate run --surface <name>` for a surface the registry does not declare.
- `W03` — The `pull-request` surface holds entries, the repository has a workflow directory, and no workflow step calls
  `gate run --surface pull-request`.
- `W04` — A local surface (`pre-commit`, `commit-msg`, or `pre-push`) holds entries, and the hook directory holds no
  file of that name.
- `W05` — A failure is hidden: a `gate run` call ends in `|| true` or `|| :`, a hook turns errexit off with `set +e`
  around one, or a workflow step that calls one continues on error.
- `W06` — A workflow step names a release (`vX.Y.Z`) of a tool whose root `<tool>.lock` file records another `version=`.
- `W07` — The `pull-request` surface holds entries, and a local surface holds an entry that its allowed list does not
  name. Without `local-surfaces`, the lists are `format-staged` on `pre-commit`, `commit-message-lint` on `commit-msg`,
  and `leak-scan` on `pre-push`.

## Behaviour coverage

`behaviour coverage validate` uses the same shape. Its rules read the corpus and the test files as text.

- `B01` — A scenario has no `@scenario` reference from a unit-level test file.
- `B02` — A scenario has no integration-level reference and no valid `@integration-exempt`.
- `B03` — A scenario has no e2e-level reference and no valid `@e2e-exempt`.
- `B04` — An exemption tag is invalid. The comment directly above it is missing or names another level, the reason or
  target is empty, the reason is on the deny list, the tag is unknown (`@unit-exempt`, for example), or the tag sits on
  a `Feature`, `Rule`, or `Background`.
- `B05` — A reference names a feature that is not a corpus feature or a scenario that feature does not hold, or a `*`
  reference sits in a test file that no `whole-file` glob matches.
- `B06` — A scenario is exempt at a level and also referenced at that level. The message is
  `stale exemption — remove the tag`.
- `B07` — A feature file sits outside the corpus roots and the fixtures roots.
- `B08` — Two scenarios of one feature file share a name.
- `B09` — A corpus root holds no scenario, or a level's globs match no test file. Nothing inspected is not a pass.

## Not findings

Some situations look like findings and are not.

- **A file that vanishes between the walk and the read.** The repository changed under the run; reporting it would blame
  the maintainer for a race. `governance quality-gates validate` instead refuses the run with exit `2`, because a
  structure it could not finish reading is not one it can call clean.
- **A file that exists and cannot be opened.** That is exit `2`, not a finding. Reporting it as missing would tell a
  maintainer to write a file that is already there — but only for a file the command was going to read. A file outside
  every declared root, glob, and document kind is one no rule is about, and refusing the run over it would make a
  repository's build directory able to stop its documentation from being checked.
- **A fenced block whose diagram declaration RHINO cannot parse.** Reporting on syntax the tool does not understand
  would be reporting on its own ignorance.
- **A surface, tree, or roster that matched nothing.** Zero is a real answer. The run reports what it inspected so zero
  stays visible. A symbolic link never produces that zero: a surface glob follows a link it reaches to a target inside
  the root and refuses one it cannot, as the
  [configuration reference](v0-4-configuration.md#surface-globs-and-symbolic-links) describes.

## Related

- [What a finding means](../explanation/what-a-finding-means.md)
- [Exit codes](./exit-codes.md)
- [JSON output](./json-output.md)
