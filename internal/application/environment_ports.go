// The boundaries the environment commands reach through.

package application

// EnvironmentStore is the narrow write boundary only init, backup, and
// restore hold. Validators never receive it.
type EnvironmentStore interface {
	Create(root string, files []EnvironmentFile) error
	Restore(root string, files []EnvironmentRestoreFile) error
}

// indexedTree is the narrow read boundary only the staging guard holds: the
// Git index snapshot without its staged deletions, never the mutable working
// tree.
type indexedTree interface {
	IndexedPresentFiles() ([]string, error)
}

// gitNameTree is the read-only Git name boundary the vault rules hold: the
// paths the index tracks and the paths Git ignores, as names only.
type gitNameTree interface {
	TrackedFiles() ([]string, error)
	IgnoredFiles() ([]string, error)
}
