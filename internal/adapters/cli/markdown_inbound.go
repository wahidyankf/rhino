// The output of the Markdown validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package cli

import (
	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

func frontmatterValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckFrontmatter(document, tree), format)
}

func headingValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckHeadings(document, tree), format)
}

func internalLinkValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckInternalLinks(document, tree), format)
}

func mermaidValidate(document *config.Document, tree repositoryapp.Tree, files []string, stdin *string, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckMermaid(document, tree, files, stdin), format)
}

func metadataValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckMetadata(document, tree), format)
}

func namingValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckNaming(document, tree), format)
}

func readmeValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckReadmeIndex(document, tree), format)
}
