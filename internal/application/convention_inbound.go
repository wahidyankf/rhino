// The output of the convention validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func emojiValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkEmoji(document, tree), format)
}

func licenseValidate(document *config.Document, tree Tree, format Format) Outcome {
	return Render(checkLicense(document, tree), format)
}
