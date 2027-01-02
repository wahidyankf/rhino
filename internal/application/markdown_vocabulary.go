package application

import repository "github.com/wahidyankf/rhino/internal/repository/domain"

// The words of the markdown context. A validator name is also its command word, dispatch category, policy group, and
// report.
const (
	validatorFrontmatter      = repository.ValidatorFrontmatter
	validatorHeadingHierarchy = repository.ValidatorHeadingHierarchy
	validatorMetadata         = repository.ValidatorMetadata
	validatorInternalLink     = repository.ValidatorInternalLink
	validatorMermaid          = repository.ValidatorMermaid
	validatorNaming           = repository.ValidatorNaming
	validatorReadmeIndex      = repository.ValidatorReadmeIndex
	keyWhenToUse              = "when_to_use"
	// roleFill, roleStroke, and roleColor are the Mermaid style roles.
	roleFill   = "fill"
	roleStroke = "stroke"
	roleColor  = "color"
)
