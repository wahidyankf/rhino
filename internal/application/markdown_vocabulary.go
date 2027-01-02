package application

// The words of the markdown context. A validator name is also its command word, dispatch category, policy group, and
// report.
const (
	validatorFrontmatter      = "frontmatter"
	validatorHeadingHierarchy = "heading-hierarchy"
	validatorMetadata         = "metadata"
	validatorInternalLink     = "internal-link"
	validatorMermaid          = "mermaid"
	validatorNaming           = "naming"
	validatorReadmeIndex      = "readme-index"
	keyWhenToUse              = "when_to_use"
	// roleFill, roleStroke, and roleColor are the Mermaid style roles.
	roleFill   = "fill"
	roleStroke = "stroke"
	roleColor  = "color"
)
