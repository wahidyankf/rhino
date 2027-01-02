// The declared harness model and the adapter bytes generation holds.

package application

import (
	"github.com/wahidyankf/rhino/internal/application/config"
)

// AdapterFile is one generated adapter file, held in memory until every
// profile has been discovered and validated. The bytes never come from an
// adapter directory: generation is a projection of canonical sources only.
type AdapterFile struct {
	Path     string
	Contents string
}

// AdapterTransaction is the complete replacement of declared adapter
// families plus individually managed adapter files. Roots may replace whole
// generated directories; exact paths permit a root-level route without
// claiming its neighbours.
type AdapterTransaction struct {
	Roots      []string
	ExactPaths []string
	Files      []AdapterFile
	// Removals are per-agent exact adapters the plan no longer holds. Only a repository with machine-local
	// adapter families removes any.
	Removals []string
}

// Harness vocabulary. The canonical bodies themselves are deliberately not
// duplicated here: they remain the repository's root instruction and
// `.agents` trees. This model states only the portable meaning each profile
// must be able to carry.

type harnessRequirements struct {
	capabilities []string
	grants       []string
	denials      []string
	constraints  []string
	routes       []string
	identities   []string
}

type harnessCanonicalAgent struct {
	name           string
	description    string
	tier           *string
	grants         string
	hasGrants      bool
	denials        string
	hasDenials     bool
	constraints    string
	hasConstraints bool
	dispatches     *string
}

type harnessCanonicalDocument struct {
	name        string
	description string
}

type harnessCanonical struct {
	agents *harnessCanonicalAgent
	skills *harnessCanonicalDocument
}

type harnessInstructionAdapter struct {
	path  string
	route string
}

type harnessTierFields struct {
	model        string
	effort       string // empty when the profile has no effort field
	hasEffort    bool
	effortSuffix string // joins the effort to the model value when set
}

type harnessEmptyTier struct {
	model  *string
	effort *string
}

type harnessDispatches struct {
	field  string
	format string
}

type harnessModelResolve struct {
	command  []string
	pattern  string
	fallback string
}

type harnessTier struct {
	model        *string
	modelResolve *harnessModelResolve
	effort       *string
}

type harnessTranslation struct {
	when          string
	capability    *string
	field         string
	members       []string
	absentMembers []string
	entries       map[string]string
}

type harnessAdapter struct {
	path         string
	format       string
	routeField   string
	route        string
	identity     map[string]string
	fixed        map[string]string
	tierFields   *harnessTierFields
	emptyTier    *harnessEmptyTier
	lists        map[string]string
	dispatches   *harnessDispatches
	agents       *[]string
	absent       []string
	effortValues []string // nil when the profile lists none
	translations []harnessTranslation
}

type harnessProfile struct {
	id                 string
	supports           harnessRequirements
	instructionAdapter *harnessInstructionAdapter
	agentAdapter       *harnessAdapter
	skillAdapter       *harnessAdapter
	tiers              map[string]harnessTier
	unsupported        *harnessRequirements
	// machineLocal is set when the repository declares the harness `machine-local` group, and overlay holds the decoded override
	// file during a generation that found one.
	machineLocal bool
	overlay      *config.LocalOverlay
	// unrendered names the canonical agents a machine-local profile does not render, which no dispatch list may name.
	unrendered map[string]bool
}

type harnessConfig struct {
	localFiles     *harnessLocalFiles
	canonical      *harnessCanonical
	agentsRoot     *string
	requirements   harnessRequirements
	profiles       []harnessProfile
	markerSurfaces []string
	// unscanned names the declared machine-local files, which the marker scan never opens.
	unscanned []string
}

// harnessSource is one canonical document an adapter family projects.
type harnessSource struct {
	id       string
	path     string
	digest   string
	kind     string
	metadata *harnessMetadata
}

type harnessMetadata struct {
	name        string
	description string
	tier        *string
	grants      map[string]bool
	denials     map[string]bool
	constraints map[string]bool
	dispatches  []string
	lists       map[string][]string
}

// Resolve each of a profile's resolving tiers once.
//
// A run that resolves a model records it. A run that cannot, and every
// validation, keeps the model the binding family last recorded, or the
// declared fallback when it never recorded one; a failed run says so.
type harnessResolvedModels struct {
	rendered map[string]string
	recorded map[string]string
}
