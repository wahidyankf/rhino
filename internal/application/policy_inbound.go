// The output of the configuration validator: the function runs the use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func repoConfigValidate(document *config.Document, _ Tree, format Format) Outcome {
	return Render(checkRepoConfig(document), format)
}
