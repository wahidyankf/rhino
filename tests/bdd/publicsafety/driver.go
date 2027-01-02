// Package publicsafety is the shared step registry of
// specs/behaviours/public-safety.feature, and the cases that go with it.
//
// Each level binds these step texts once, here, and supplies only a Driver: the
// unit level builds the world in memory, the integration level uses real Git in
// a temporary directory with a stub scanner, and the end-to-end level runs the
// built program. This package is test support. No product package imports it.
package publicsafety

// Call is one run of the program.
type Call struct {
	// Gate runs the lifecycle gate instead of one screen.
	Gate bool
	// Directory is the working directory, relative to the scenario's root.
	Directory string
	// Arguments are the screen's arguments.
	Arguments []string
	// Environment adds variables; an empty value leaves the variable unset.
	Environment map[string]string
}

// Result is the exit status and both streams of one run.
type Result struct {
	Status int
	Stdout string
	Stderr string
}

// Output is both streams.
func (r Result) Output() string { return r.Stdout + r.Stderr }

// Held is a first-time run paused between extraction and stamping.
type Held struct {
	// Release lets the run finish.
	Release func() (Result, error)
	// Kill ends the run at once, so that it cleans up nothing.
	Kill func() error
	// Terminate asks the run to stop and returns how it ended.
	Terminate func() (Result, error)
}

// The scanner behaviours a stub can have.
const (
	ScannerNormal      = "normal"
	ScannerError       = "error"
	ScannerGarbage     = "garbage"
	ScannerSilent      = "silent"
	ScannerEmptyReport = "missing-183"
	ScannerMalformed   = "malformed"
	ScannerLeakValue   = "leak-value"
	ScannerLeakPayload = "leak-payload"
	ScannerLeakPath    = "leak-path"
	// ScannerWait stays alive until the run is asked to stop.
	ScannerWait = "wait"
)

// The faults a first-time run can meet.
const (
	FaultExtraction = "tar-fail"
	FaultDangling   = "dangling"
	FaultDigest     = "digest"
)

// Files is the scenario's own directory. Names are relative to it.
type Files interface {
	// Write creates a file and its parents.
	Write(name, content string) error
	// Delete removes a file.
	Delete(name string) error
	// Lock takes every permission away, and reports false when this user reads
	// the file anyway.
	Lock(name string) (bool, error)
	// Unlock gives the permissions back.
	Unlock(name string) error
	// Tree returns every file below name with its content.
	Tree(name string) (map[string]string, error)
	// Entries returns the names directly in the directory name, sorted.
	Entries(name string) ([]string, error)
}

// Repositories builds Git history in the scenario's directory.
type Repositories interface {
	// Init creates a repository that quotes unusual names.
	Init(repository string) error
	// Commit writes files, adds everything, and commits with message.
	Commit(repository, message string, files map[string]string) (string, error)
	// Stage writes files and adds them.
	Stage(repository string, files map[string]string) error
	// Link puts a symbolic link to target at name, and adds it. A later Write
	// of name replaces the link with a regular file.
	Link(repository, name, target string) error
	// Merge commits files on a branch from the commit from, and merges it back.
	// The merge commit holds resolution beyond the automatic merge.
	Merge(repository, from string, files, resolution map[string]string) (string, error)
	// Forget loses the staged content of name: the index still lists it, and
	// cannot give it.
	Forget(repository, name string) error
	// BreakListing makes Git unable to list the repository.
	BreakListing(repository string) error
}

// Cache runs first-time runs against the scanner cache. No run reaches the
// network.
type Cache interface {
	// Platform names the platform the cache entry is for.
	Platform() string
	// Hold starts a run and returns once it has extracted the scanner.
	Hold(call Call) (Held, error)
	// Race runs a call whose publish another, complete run wins.
	Race(call Call) (Result, Result, error)
	// Fault makes later runs meet a fault.
	Fault(kind string)
	// Downloads counts the downloads started so far.
	Downloads() (int, error)
}

// Scanners are the stub scanners of a scenario.
type Scanners interface {
	// Scanner installs a stub scanner and returns the program to name.
	Scanner(mode string) (string, error)
	// InstallScanner copies an installed scanner to name, executable.
	InstallScanner(program, name string) error
	// ScannerCalls reports, for each scanner run so far, whether it found a
	// credential shape.
	ScannerCalls() ([]bool, error)
}

// Driver is one scenario's world and the program under test.
type Driver interface {
	Files
	Repositories
	Cache
	Scanners

	// Run runs the program once.
	Run(call Call) (Result, error)
	// Interrupt runs a call and asks it to stop while its scanner is running.
	Interrupt(call Call) (Result, error)
	// KeyAttempts counts the runs of a key tool that the level can observe.
	KeyAttempts() (int, error)
	// Wiring checks that the repository declares the gate where it says.
	Wiring() error
	// Close releases what the scenario holds.
	Close() error
}
