// The output of behaviour coverage: the function runs the use case and renders
// its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func behaviourCoverageValidate(document *config.Document, tree Tree, rules *string, format Format) Outcome {
	return renderRuleReport(checkBehaviourCoverage(document, tree, rules), format)
}
