# repository/adapters/outbound

Reads the machine-local files of a checkout, and of the primary checkout of a linked worktree, and names this machine. A
read refuses a link and a special file and stops at the size limit. It writes nothing and starts no process, which
`read_boundary_test.go` holds.
