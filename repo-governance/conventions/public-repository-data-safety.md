# Public Repository Data Safety

Never commit information that must stay private, or that unnecessarily identifies the machine, person, account, or
private infrastructure used to develop this repository.

RHINO is public and MIT-licensed. Treat every committed file and commit message as globally readable, clonable,
redistributable, cacheable, and durable in history. Deleting it in a later commit does not restore confidentiality.
`.gitignore` reduces accidental tracking; it is not a security boundary.

## Prohibited Content

Unless a value is deliberately public and approved for this repository, do not commit:

- credentials or authentication material — passwords, tokens, keys, cookies, recovery codes, populated secret
  environment values;
- personal or machine identifiers — local operating-system usernames, home-directory names, hostnames, device names, and
  machine-specific absolute paths;
- private network or infrastructure identifiers — tailnet or VPN names, internal domains, private addresses, hardware
  addresses, network names, account identifiers, local mount or share paths; or
- logs, screenshots, fixtures, generated files, configuration, or examples containing any of the above.

Public identifiers this repository documents on purpose, such as its canonical GitHub URL, are allowed. So is
commit-author identity the owner configured deliberately, and so are the private operations repository's name,
`ose-private`, and its GitHub URL, made public by the maintainer's 2026-10-07 decision; its contents, paths, and
internals stay private.

## Safe Representation

Use repository-relative paths wherever possible. Otherwise use an unmistakable placeholder — `<repo-root>`, `<username>`
— or a documented environment variable. Examples and fixtures use synthetic values that cannot be mistaken for real
credentials or real infrastructure.

Inspect the complete proposed change before every commit: staged content, intended untracked files, generated artifacts,
and the message. The [leak review](../workflows/quality/pr-leak-review.md) repeats that reading for every commit before
each push and for the exact head being [merged](pull-request-merge.md).

## What Enforces It

[`scripts/public-safety/`](../../scripts/public-safety/README.md) screens the pushed range at `pre-push` and the tree
and messages in the pull-request gate (C11), for credential patterns (a pinned scanner) and generic private-metadata
shapes (a tracked pattern set). It refuses rather than reports: exit `1` is a finding, exit `2` is a scan it could not
trust, and both block. There is no allowlist and no bypass.

What it cannot decide is which values are _deliberately_ public. This repository's own GitHub URL and the owner's
configured commit identity are allowed by this convention and are invisible to a pattern. That judgement is why the
review above is still required, and why a clean gate is not a substitute for reading the change.

## If It Already Landed

Do not repeat the value in diagnostics or reports. Treat a credential as compromised and rotate it. Preserve evidence
without exposing the value, report the affected scope, and obtain authority before rewriting shared history.

## Agent Tool Access

Agent tools must not directly read, write, or edit `.env*` files, except `.env.example`. Paths under `secrets/` and
`credentials/` are also protected. The repository owns these restrictions.
[`.agents/agent-policy.json`](../../.agents/agent-policy.json) declares the path patterns for
`scripts/agent-policy-hook.sh`; the tracked `.serena/project.yml` excludes the same paths from semantic indexing. Claude
Code, Codex, OpenCode, Command Code, Muse, and Pi native bindings invoke the repository policy endpoint for their
physical checkout; neutral routing covers cross-repository operations. Compute-admission exemptions do not waive these
restrictions.

## Agent Private-Key and Secret Handoff

Agents must not open or read private-key contents anywhere, including outside every repository. Each secret step is
exactly one copy-ready command carrying its working directory, placed by the agent on the operator clipboard; the
operator runs it in their own terminal, entering each secret at a hidden prompt only, and replies with the success word
the step names; the agent continues only on it. Agents must never request, handle, or record secret values, full
outputs, or screenshots, and must avoid any script or interaction that prints, echoes, logs, or otherwise exposes a
secret to the harness session; diagnosis uses exit and error codes alone, and only local-development secrets (loopback
services, dummy or example values such as `.env.example`) may appear in session records. The secret session opens only
inside the phase that needs it and locks before any review, pause, or PR handoff. Agent-assisted delivery applies only
with a proper pipeline and secrets management (tracked wrapper, closed one-word outputs, leak screens, green gates);
elsewhere the agent stops at the secret boundary. An agent may operate the leak review after reading every commit at the
pinned head against the three leak classes; a record without that reading is fabrication. This removes value exposure
from the session, and proper pipelines earn faster delivery. This rule is unenforced by decision; review checks the
observations.
