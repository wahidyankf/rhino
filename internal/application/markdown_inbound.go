// The output of the Markdown validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func frontmatterValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkFrontmatter(document, tree).Render(format)
}

func headingValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkHeadings(document, tree).Render(format)
}

func internalLinkValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkInternalLinks(document, tree).Render(format)
}

func mermaidValidate(document *config.Document, tree Tree, files []string, stdin *string, format Format) Outcome {
	return checkMermaid(document, tree, files, stdin).Render(format)
}

func metadataValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkMetadata(document, tree).Render(format)
}

func namingValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkNaming(document, tree).Render(format)
}

func readmeValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkReadmeIndex(document, tree).Render(format)
}
