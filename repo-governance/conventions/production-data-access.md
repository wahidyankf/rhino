# Production Data Access

An agent never connects to, queries, inspects, or changes a production database or other production data store directly.
This holds for a direct connection, a client CLI, an ORM, a script, and an MCP or database tool. It also holds for a
read-only query.

A production store holds real data that no branch or worktree can restore, and an agent acts before anyone reviews it. A
person can review a query before running it.

## What an Agent Does Instead

For production, the only permitted agent output is the query or command text, plus one line saying what it does and what
result to paste back. A human reviews the text and runs it manually.

## Not Covered

This rule limits only an agent's direct access to a production database or data store. It does not cover release or
deploy tooling the user has authorized (including its migration and convergence steps), health, readiness, and revision
probes, or local data such as a vault, local files, and local, test, and agent-created ephemeral databases.

## Followed and Violated

- **Violated:** any agent-run command or tool call that opens a direct connection to a production store.
- **Followed:** the transcript shows query text handed to the human and no connection.

## Enforcement

Unenforced by tooling, by decision. Command text cannot tell a production store from a local one, and an agent can open
a connection through many routes outside this repository's tree. The obligation depends on attention, and a transcript
that shows a production connection is a legitimate finding for any review that runs.
