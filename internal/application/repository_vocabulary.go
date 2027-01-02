package application

// The words of the inspected tree and those more than one context uses.
const (
	groupGovernance = "governance"
	// subjectFile is the noun a report counts when it inspects files.
	subjectFile = "file"
	// frontMatterFence opens and closes a front-matter block.
	frontMatterFence = "---"
	// yamlNull is the plain scalar YAML reads as null.
	yamlNull = "null"
)

// The kinds a ReadError carries.
const (
	ReadMissing    = "missing"
	ReadUnreadable = "unreadable"
	ReadNotText    = "not-text"
	ReadEscapes    = "escapes"
)
