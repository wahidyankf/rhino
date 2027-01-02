// The declared environment model and the findings it yields.

package application

// EnvironmentFile is one declared target with its desired bytes.
type EnvironmentFile struct {
	Path     string
	Contents string
}

// EnvironmentRestoreFile is one declared target with its backup bytes.
// Replace authorizes overwriting an existing target.
type EnvironmentRestoreFile struct {
	Path     string
	Contents string
	Replace  bool
}

type environmentExample struct {
	source string
	target string
}

type stagedPolicy struct {
	forbidden []string
	allowed   []string
}

type environmentContract struct {
	path string
	keys []string
}

type environmentDetector struct {
	language string
	paths    []string
}

type environmentAllowlist struct {
	rule   string
	path   string
	key    string
	reason string
	owner  string
	expiry string
}

type environmentPolicy struct {
	examples   []environmentExample
	staged     *stagedPolicy
	contracts  []environmentContract
	detectors  []environmentDetector
	allowlists []environmentAllowlist
}

// EnvironmentFinding is one breach of the declared environment policy: the rule, the file, and the key when one is
// named.
type EnvironmentFinding struct {
	Rule   string
	Path   string
	Key    string
	HasKey bool
}
