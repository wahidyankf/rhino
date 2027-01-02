// The output of the Markdown validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func frontmatterValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkFrontmatter(document, tree), format)
}

func headingValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkHeadings(document, tree), format)
}

func internalLinkValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkInternalLinks(document, tree), format)
}

func mermaidValidate(document *config.Document, tree Tree, files []string, stdin *string, format Format) Outcome {
	return Render(checkMermaid(document, tree, files, stdin), format)
}

func metadataValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkMetadata(document, tree), format)
}

func namingValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkNaming(document, tree), format)
}

func readmeValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkReadmeIndex(document, tree), format)
}
