// The declared quality-gate layout.

package application

// Quality-gate structure constants: the category, the file suffixes a gate or
// propagation file carries, the workflow index name, and the cycle input with
// its ceiling of three.
const (
	qualityGatesCategory   = validatorQualityGates
	qualityGateSuffix      = "-quality-gate.md"
	qualityPropagationSfx  = "-propagation.md"
	qualityIndexName       = "README.md"
	qualityCycleInput      = "max-cycles"
	qualityCycleFloor      = 1
	qualityCycleCeilingMax = 3
)

// qualityGateFamily is one declared gate family with its optional overrides.
type qualityGateFamily struct {
	family   string
	subject  string
	judge    string
	repairer string
	hasJudge bool
	hasFixer bool
}

// judgeAgent names the agent judging this family's gate.
func (f qualityGateFamily) judgeAgent() string {
	if f.hasJudge {
		return f.judge
	}
	return f.family + "-checker"
}

// repairAgent names the agent repairing this family's gate findings.
func (f qualityGateFamily) repairAgent() string {
	if f.hasFixer {
		return f.repairer
	}
	return f.family + "-fixer"
}

// qualityGatesPolicy is the declared workflow layout and gate contract.
type qualityGatesPolicy struct {
	root               string
	agents             string
	groups             []string
	gateGroup          string
	gateHeadings       []string
	verdictHeading     string
	verdicts           []string
	retiredInputs      []string
	propagationHeading []string
	gates              []qualityGateFamily
}
