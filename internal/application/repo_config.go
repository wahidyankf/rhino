// The validation of the configuration file itself.

package application

import "github.com/wahidyankf/rhino/internal/application/config"

// checkRepoConfig reports whether the declarations only this validator checks
// can be applied as written.
func checkRepoConfig(document *config.Document) *Report {
	if err := checkQualityGatesDeclaration(document); err != nil {
		return Refuse(validatorRepoConfig, err.Error())
	}
	if _, _, _, err := document.LocalContextFiles(); err != nil {
		return Refuse(validatorRepoConfig, err.Error())
	}
	if _, _, _, err := document.HarnessLocalFiles(); err != nil {
		return Refuse(validatorRepoConfig, err.Error())
	}
	report := NewReport(validatorRepoConfig, "configuration file")
	report.Inspected = 1
	return report
}
