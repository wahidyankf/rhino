// The diagram kinds, rules, and documents the mermaid validator works on.

package application

import (
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Finding kinds the mermaid validator reports.
const (
	mermaidAccessibilityKind = "mermaid-accessibility"
	mermaidLegibilityKind    = "mermaid-legibility"
	mermaidAuthoringKind     = "diagram-authoring-rule"
)

// mermaidKind is a diagram syntax this build can read well enough to judge.
// A syntax absent from this list is skipped whole, not partially inspected.
type mermaidKind int

const (
	kindFlow mermaidKind = iota
	kindClass
	kindState
	kindEntity
	kindRequirement
	kindBlock
	// kindOther is a syntax this build cannot parse that the repository
	// declared allowed. Only the checks that need no grammar apply to it.
	kindOther
)

func kindOf(declaration string) (mermaidKind, bool) {
	switch declaration {
	case "flowchart", "graph":
		return kindFlow, true
	case "classDiagram", "classDiagram-v2":
		return kindClass, true
	case "stateDiagram", "stateDiagram-v2":
		return kindState, true
	case "erDiagram":
		return kindEntity, true
	case "requirementDiagram":
		return kindRequirement, true
	case "block", "block-beta":
		return kindBlock, true
	default:
		return kindFlow, false
	}
}

// mermaidRules is the repository's declared mermaid policy.
type mermaidRules struct {
	authoring  string
	nodeLimit  int
	edgeLimit  int
	fillColors []string
	edgeColors []string
	textColors []string
	exclude    []string
	// hasExclude records whether the repository declared its own list. A
	// declared list replaces the shared scan exclusions for this command
	// only, the way the oracle's read_excluding replaces its shared read;
	// an absent one leaves the shared exclusions in force.
	hasExclude          bool
	requireDefaultClass bool
	// allowedTypes is nil when the repository declared no allowlist. A
	// declared empty list still opts in to judging every type.
	allowedTypes         *[]string
	forbidThemeOverrides bool
	canvasColors         []string
}

// diagram is one fenced diagram, with each line carrying the Markdown line
// it came from.
type diagram struct {
	kind        mermaidKind
	declaration string
	lines       []fencedLine
}

// fencedLine is one content line of a fenced block with its one-based
// position in the file a reader will open.
type fencedLine struct {
	number int
	text   string
}

// fencedBlock is one fenced region with its info string.
type fencedBlock struct {
	info  string
	lines []fencedLine
}

// mermaidRefusal is why a mermaid selection yielded no document.
type mermaidRefusal struct {
	code   repository.ErrorCode
	reason string
}

// selectedDocument is one document the scope chose, read.
type selectedDocument struct {
	path string
	text string
}
