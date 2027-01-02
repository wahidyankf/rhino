# repository/domain

The pure vocabulary that every context shares:

- the inspected tree: filesystem links and where their targets lie, and the rules that recognise the primary checkout of
  a linked Git worktree;
- the refusal codes, in `rhino.area.reason` form, and the JSON string quoting; and
- the validator report, its findings and their details, and the order findings are listed in.

It reads nothing from the host and renders nothing.
