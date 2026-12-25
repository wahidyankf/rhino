# Pull Request Merge

Merging is an external, irreversible action on the trunk. Its authority comes from the preconditions below rather than
from a prompt at the moment of merging. Once all of them hold, merging proceeds by default; a human gate applies only
where a plan's own step says so. Preconditions are evaluated per merge, and satisfying them for one pull request says
nothing about the next. This authority covers the merge alone: the commits and pushes that built the branch stay
separately authorized under [commit authorization](commit-authorization.md).

## Preconditions

All five must hold at the moment of merge:

- **Exact-head quality gate.** The `Quality gate` check from
  [`pr-quality-gate.yml`](../../.github/workflows/pr-quality-gate.yml) is green for the pull request's current head SHA
  against its current base. A run against an earlier head or a different base is stale evidence and authorizes nothing.
- **Harness leak verdict of that same head.** Every push that built the branch first passed the
  [push review](../workflows/quality/pr-leak-review/002-push-review.md) of each outgoing commit. Before the merge, the
  delivery harness runs a [leak review](../workflows/quality/pr-leak-review.md) of the exact head through a
  fresh-context `leak-reviewer` agent, and merges only on a `pass` for that head. A push that moves the head voids the
  result; review the new head once rather than accumulating a streak of clean runs. Report a finding by class, location,
  and remediation, never by repeating the value. An inspection the harness did not run is not this precondition.
- **Branch currency.** The branch is current with `main`, brought forward by rebase, and GitHub reports no conflict.
- **Conversations.** Every review conversation is resolved, or dismissed by the user.
- **Surface gates.** Every deterministic check the changed reachable behaviour requires has a passing terminal result. A
  quality gate is never this precondition: its verdict is advisory under the
  [Quality Gate Contract](../development/workflow/quality-gate-contract.md), so when one runs on request, its verdict is
  recorded for the exact head and each open blocking row of a `FAIL` or `BLOCKED` verdict has an owner. When no
  reachable behaviour changed, say so explicitly rather than leaving the question open.

## What Safety Means Here

A pull request is safe when two of those hold: no commit in it leaks anything, and the `Quality gate` check passes on
its exact head. The `code-owner-review` rule requires an approval from a code owner for every merge into `main` except
one by the code owner's account, which it exempts because the sole maintainer cannot approve their own pull request.
Apart from that approval, nothing else stands between a change and the trunk. The owner's own pull requests therefore
carry no human approval, so no human reads every line before merge, and these preconditions stand in for the reviewer.
The other three are integration hygiene, not the safety claim.

This is why the testing practices carry weight rather than ceremony. Whatever the gate does not exercise, nothing
checks. [Test-driven development](../development/test-driven-development.md), the
[specification corpus](../development/specification-maintenance.md), the unit coverage floor, and the scheduled
integration and end-to-end adapters are what give the gate something to fail on. Weakening any of them does not merely
lower quality; it silently widens what this convention is willing to call safe.

`main` is also the only branch a release tag may be cut from, so a merge here is the last point at which a defect is
cheap. After a tag is published it is never replaced.

## Draft Lifecycle

Open every pull request as a draft with `gh pr create --draft`. Iterate on the branch while it stays a draft, driving
the exact-head gate green. Flip it to ready only when the work meets its done definition. Readiness states that the work
is finished; it is not a merge authorization and satisfies no precondition.

## Findings and Bypass

A suspected exposure stops merge handling: contain and rotate the credential, then follow the
[data-safety convention](public-repository-data-safety.md) for history already written. A green gate, a resolved
conversation, or an earlier clean review never authorizes merging a contaminated pull request.

Never bypass a failing or pending check, an unresolved conversation, or the ruleset. A user may waive a named gate for a
named merge; that waiver covers nothing else, and it never covers the leak review. Repairing a gate failure follows
[push-hook verification](push-hook-verification.md): fix the cause.
