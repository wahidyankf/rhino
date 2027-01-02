// The output of behaviour coverage: the function runs the use case and renders
// its report in the format the invocation asked for.

package cli

import (
	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

func behaviourCoverageValidate(document *config.Document, tree repositoryapp.Tree, rules *string, format platformcli.Format) platformcli.Outcome {
	return platformcli.RenderRuleReport(application.CheckBehaviourCoverage(document, tree, rules), format)
}
