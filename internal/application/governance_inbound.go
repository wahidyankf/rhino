// The output of the governance validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func directoryMapValidate(document *config.Document, tree Tree, format Format, directory *string) Outcome {
	return checkDirectoryMap(document, tree, directory).Render(format)
}

func layersValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkLayers(document, tree).Render(format)
}

func qualityGatesValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkQualityGates(document, tree).Render(format)
}

func traceabilityValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkTraceability(document, tree).Render(format)
}

func vendorValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkVendor(document, tree).Render(format)
}

func wordBudgetValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkWordBudget(document, tree).Render(format)
}
