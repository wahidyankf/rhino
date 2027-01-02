package application

import repository "github.com/wahidyankf/rhino/internal/repository/domain"

// The words of the harness context.
const (
	commandContextList = repository.CommandContextList
	keyDenials         = "denials"
	keyEffort          = "effort"
	keyGrants          = "grants"
	keyModel           = "model"
	keyRoute           = "route"
	// sourceAgent is the harness source kind for an agent definition.
	sourceAgent = "agent"
	// formatFrontMatter is the adapter format that writes front matter.
	formatFrontMatter = "front-matter"
	// whenAlways and whenNoDispatches are translation conditions.
	whenAlways       = "always"
	whenNoDispatches = "no-dispatches"
)
