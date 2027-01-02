// The output of the convention validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package cli

import (
	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

func emojiValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckEmoji(document, tree), format)
}

func licenseValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckLicense(document, tree), format)
}
