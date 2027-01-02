package application

import (
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// The words of the inspected tree and those more than one context uses.
const (
	groupGovernance = repository.GroupGovernance
	// subjectFile is the noun a report counts when it inspects files.
	subjectFile = "file"
	// frontMatterFence opens and closes a front-matter block.
	frontMatterFence = "---"
	// yamlNull is the plain scalar YAML reads as null.
	yamlNull = "null"
)

// The kinds a ReadError carries, as the repository kernel declares them.
const (
	ReadMissing    = repositoryapp.ReadMissing
	ReadUnreadable = repositoryapp.ReadUnreadable
	ReadNotText    = repositoryapp.ReadNotText
	ReadEscapes    = repositoryapp.ReadEscapes
)
