// Package publicsafety is the generic gate every public repository runs first.
//
// It screens credential patterns with a pinned scanner and generic private
// metadata shapes with a tracked shape set, and it holds no workspace-private
// term: it ships in public repositories, so a literal here would be the
// disclosure it exists to stop.
//
// Exit statuses are the whole interface: 0 is clean, 1 is blocked, and 2 is a
// scan that cannot be trusted. Both 1 and 2 are refusals. There is no
// allowlist, suppression, or bypass.
//
// Nothing this package prints holds a matched value, a row of the shape set, or
// raw scanner output. A diagnostic carries a detector, a screened path, a line
// number, and a status.
//
// The package decides. It reaches Git, the file system, and other programs only
// through the ports in ports.go; the host package implements them.
package publicsafety
