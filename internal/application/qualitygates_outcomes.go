// The refusal outcome of the quality-gates validator.

package application

import (
	"github.com/wahidyankf/rhino/internal/domain"
)

func qualityGatesRefused(format Format, code domain.ErrorCode, reason string) Outcome {
	report := NewReport(qualityGatesCategory, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report.Render(format)
}
