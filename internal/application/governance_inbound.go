// The output of the governance validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func directoryMapValidate(document *config.Document, tree Tree, format Format, directory *string) Outcome {
	return Render(checkDirectoryMap(document, tree, directory), format)
}

func layersValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkLayers(document, tree), format)
}

func qualityGatesValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkQualityGates(document, tree), format)
}

func traceabilityValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkTraceability(document, tree), format)
}

func vendorValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkVendor(document, tree), format)
}

func wordBudgetValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkWordBudget(document, tree), format)
}
