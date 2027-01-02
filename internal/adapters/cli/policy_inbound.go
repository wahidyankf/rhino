// The output of the configuration validator: the function runs the use case and
// renders its report in the format the invocation asked for.

package cli

import (
	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

func repoConfigValidate(document *config.Document, _ repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	return platformcli.Render(application.CheckRepoConfig(document), format)
}
