package domain

// The words of the command line that the command table and the contexts both
// use. A validator name is also its command word, dispatch category, policy
// group, and report.
const (
	CommandEnv                = "env"
	CommandVersion            = "version"
	VerbValidate              = "validate"
	FormatNameText            = "text"
	CommandGate               = "gate"
	CommandContextList        = "context-list"
	ValidatorRepoConfig       = "repo-config"
	ValidatorEmoji            = "emoji"
	ValidatorLicense          = "license"
	ValidatorVendor           = "vendor"
	ValidatorLayers           = "layers"
	ValidatorTraceability     = "traceability"
	ValidatorQualityGates     = "quality-gates"
	ValidatorWordBudget       = "word-budget"
	ValidatorDirectoryMap     = "directory-map"
	ValidatorFrontmatter      = "frontmatter"
	ValidatorHeadingHierarchy = "heading-hierarchy"
	ValidatorMetadata         = "metadata"
	ValidatorInternalLink     = "internal-link"
	ValidatorMermaid          = "mermaid"
	ValidatorNaming           = "naming"
	ValidatorReadmeIndex      = "readme-index"
	GroupGovernance           = "governance"
)

// The closed lifecycle surfaces, which a gate declares and the command line
// selects.
const (
	SurfacePreCommit   = "pre-commit"
	SurfaceCommitMsg   = "commit-msg"
	SurfacePrePush     = "pre-push"
	SurfacePullRequest = "pull-request"
	SurfaceMain        = "main"
	SurfaceScheduled   = "scheduled"
	SurfaceManual      = "manual"
)
