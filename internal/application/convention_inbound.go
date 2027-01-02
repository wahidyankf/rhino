// The output of the convention validators: each function runs one use case and
// renders its report in the format the invocation asked for.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

func emojiValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkEmoji(document, tree).Render(format)
}

func licenseValidate(document *config.Document, tree Tree, format Format) Outcome {
	return checkLicense(document, tree).Render(format)
}
