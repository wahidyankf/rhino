// The output of the governance validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package cli

import (
	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

func directoryMapValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format, directory *string) platformcli.Outcome {
	return platformcli.Render(application.CheckDirectoryMap(document, tree, directory), format)
}

func layersValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckLayers(document, tree), format)
}

func qualityGatesValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckQualityGates(document, tree), format)
}

func traceabilityValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckTraceability(document, tree), format)
}

func vendorValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckVendor(document, tree), format)
}

func wordBudgetValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckWordBudget(document, tree), format)
}
