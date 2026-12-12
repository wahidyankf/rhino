package application

// The kinds a ReadError carries.
const (
	ReadMissing    = "missing"
	ReadUnreadable = "unreadable"
	ReadNotText    = "not-text"
	ReadEscapes    = "escapes"
)

// The validator names. Each names a command word, its dispatch category, its
// policy group, and its report.
const (
	validatorRepoConfig       = "repo-config"
	validatorVendor           = "vendor"
	validatorLayers           = "layers"
	validatorTraceability     = "traceability"
	validatorQualityGates     = "quality-gates"
	validatorWordBudget       = "word-budget"
	validatorDirectoryMap     = "directory-map"
	validatorFrontmatter      = "frontmatter"
	validatorHeadingHierarchy = "heading-hierarchy"
	validatorMetadata         = "metadata"
	validatorInternalLink     = "internal-link"
	validatorMermaid          = "mermaid"
	validatorNaming           = "naming"
	validatorReadmeIndex      = "readme-index"
	validatorEmoji            = "emoji"
	validatorLicense          = "license"
)

// The other command words and categories more than one place names.
const (
	commandGate        = "gate"
	commandContextList = "context-list"
	commandEnv         = "env"
	commandVersion     = "version"
	groupGovernance    = "governance"
	verbValidate       = "validate"
	formatNameText     = "text"
)

// The configuration keys more than one decoder reads.
const (
	keyAgents       = "agents"
	keyCapabilities = "capabilities"
	keyConstraints  = "constraints"
	keyDenials      = "denials"
	keyDescription  = "description"
	keyDispatches   = "dispatches"
	keyEffort       = "effort"
	keyGlob         = "glob"
	keyGrants       = "grants"
	keyModel        = "model"
	keyName         = "name"
	keyPath         = "path"
	keyPaths        = "paths"
	keyRoot         = "root"
	keyRoute        = "route"
	keySkills       = "skills"
	keySurfaces     = "surfaces"
	keyText         = "text"
	keyTier         = "tier"
	keyVersion      = "version"
	keyWhenToUse    = "when_to_use"
)

// The vault entry class and forms.
const (
	classVault   = "vault"
	formEnv      = "env"
	formFile     = "file"
	formResident = "resident"
)

// The remaining words more than one check compares against.
const (
	// subjectFile is the noun a report counts when it inspects files.
	subjectFile = "file"
	// frontMatterFence opens and closes a front-matter block.
	frontMatterFence = "---"
	// yamlNull is the plain scalar YAML reads as null.
	yamlNull = "null"
	// levelE2E is the end-to-end behaviour level.
	levelE2E = "e2e"
	// inputMessage and inputRange are the resolved gate input shapes.
	inputMessage = "message"
	inputRange   = "range"
	// sourceAgent is the harness source kind for an agent definition.
	sourceAgent = "agent"
	// formatFrontMatter is the adapter format that writes front matter.
	formatFrontMatter = "front-matter"
	// whenAlways and whenNoDispatches are translation conditions.
	whenAlways       = "always"
	whenNoDispatches = "no-dispatches"
	// roleFill, roleStroke, and roleColor are the Mermaid style roles.
	roleFill   = "fill"
	roleStroke = "stroke"
	roleColor  = "color"
)
