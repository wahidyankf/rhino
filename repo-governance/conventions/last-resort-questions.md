# Last-Resort Questions

Ask the user for information, clarification, confirmation, or a decision only after exhausting safe, reasonable,
in-scope ways to proceed independently.

## Before Asking

- Read the applicable instructions, governance, repository files, history, configuration, current state, and available
  tool output.
- Run read-only diagnostics and use repository evidence to resolve the uncertainty.
- Make a bounded assumption when it is reversible, low risk, and unlikely to diverge from the user's intent — and state
  it.
- Try viable in-scope alternatives, and continue every piece of independent work that does not depend on the missing
  answer.
- Never ask the user to repeat something already provided or discoverable here.

## When Asking Is Necessary

Ask only when progress needs information or authority available nowhere else, and proceeding by assumption would
materially risk incorrect work, harm, an irreversible or external side effect, a rule violation, or a meaningfully
different outcome.

Ask the fewest, most concise questions that unblock the work. State the blocker, what was already checked or attempted,
and why no safe default remains.

## Steps Handed to the User

An agent must hand the user a step only when only the user can take it, because the step needs the user's own access,
presence, or a new decision. Before it lists, asks for, or hands over any step, it must check whether the user has
already decided or approved that step, and whether the agent's own access and tools can carry it out. A step the user
already decided, or one the agent can do itself, the agent does and never lists as the user's. This covers status
updates and final messages as well as questions.

Reason: a listed step the agent could do, or one the user already decided, wastes the user's time and misstates what
blocks the work.

- **Followed:** each step handed to the user names why only the user can take it, and no handed step was already decided
  by the user or can be carried out with the agent's own access and tools.
- **Violated:** an agent hands the user a step whose decision is already recorded (in the conversation, an approved
  plan, or a recorded decision) and which the agent's own access and tools can carry out.

**Enforcement: unenforced by decision**, because whether the user already decided a step lives in the conversation,
which no deterministic gate reads.

## What This Does Not Waive

This convention does not waive an explicit authorization requirement and does not permit unauthorized action. Where a
rule reserves a decision for the user — [commit and push](commit-authorization.md), a hook bypass under
[push-hook verification](push-hook-verification.md), a `[HUMAN]` step in a plan — obtain it after completing every
independent prerequisite, not instead of them.

Equally, do not manufacture work to avoid a question that genuinely has to be asked.
