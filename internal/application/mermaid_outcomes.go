// The refusal outcome of the mermaid validator.

package application

import (
	"github.com/wahidyankf/rhino/internal/domain"
)

func mermaidRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(validatorMermaid, "diagram")
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
