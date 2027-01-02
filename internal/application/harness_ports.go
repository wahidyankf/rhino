// The boundaries harness adapter generation writes and resolves through.

package application

// AdapterStore is the narrow write port used only by canonical adapter
// generation. A caller supplies all desired bytes before asking the store to
// replace any family, and validation never receives it, so validation cannot
// repair drift.
type AdapterStore interface {
	Replace(root string, transaction AdapterTransaction) error
}

// ModelLaunch is one declared model-listing command. Like a toolchain
// launch it carries no hook surface or inherited environment, and the child
// is given no shell.
type ModelLaunch struct {
	// Arguments is the declared vector. The first value is the executable;
	// there is no shell, so a value holding a space stays one argument.
	Arguments []string
	// Directory is the repository root, the child's working directory.
	Directory string
	// TimeoutSeconds bounds the child and is always stated.
	TimeoutSeconds uint64
}

// ModelResolver is the only capability that starts a declared model-listing
// command. Adapter generation alone is handed a real one; adapter validation
// never receives it, so checking bindings against a recorded model can never
// start a process, whatever the configuration declares.
type ModelResolver interface {
	// Resolve reports the child's standard output when it started and
	// exited zero.
	Resolve(launch ModelLaunch) (string, error)
}

// closedAdapterStore fails every write closed, the way the oracle's
// NoAdapterStore does: validation never holds it, and generation without a
// wired entry point refuses before touching the repository.
type closedAdapterStore struct{}

func (closedAdapterStore) Replace(string, AdapterTransaction) error {
	return errNoAdapterWriteBoundary
}

// closedModelResolver fails every resolution closed, the way the oracle's
// NoModelResolver does: generation then renders the fallback and says so,
// while validation never receives it at all.
type closedModelResolver struct{}

func (closedModelResolver) Resolve(ModelLaunch) (string, error) {
	return "", errNoModelResolutionBoundary
}
