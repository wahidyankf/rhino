// Quality-gates validation: the declared workflow layout, headings, verdicts,
// and cycle ceiling.
//
// A repository that runs bounded quality gates declares where its workflows
// live and what its gate contract names. This validator checks only the
// structure that declaration implies: where each gate, propagation, and
// workflow module sits, which headings each gate and propagation carries, the
// verdicts a gate names, and that no gate can run more than three cycles.
// Whether a gate is well written is the gate's own judgement, never RHINO's.
//
// Each finding carries the rule it answers to, `QG01` to `QG11`, as its
// `rule` detail. A declaration this check could not apply as written is
// refused before any file is read: `QG09`, a configured cycle ceiling outside
// 1 to 3, while the configuration is read, and the rest by this check itself.

package application

import (
	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// checkQualityGates reports the workflow modules that break the declared
// quality-gate structure.
func checkQualityGates(document *config.Document, tree Tree) *Report {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorQualityGates)
	if !ok {
		return undeclaredReport(qualityGatesCategory, subjectFile, "policies.governance.quality-gates")
	}
	policy, refusal := decodeQualityGates(mapping)
	if refusal != nil {
		return qualityGatesRefused(repository.ConfigUnusable, refusal.Error())
	}
	var budget *wordBudget
	if raw, present := document.PolicyGroup(groupGovernance, validatorWordBudget); present {
		decoded, err := decodeWordBudget(raw)
		if err != nil {
			return qualityGatesRefused(repository.ConfigUnusable, err.Error())
		}
		budget = decoded
	}
	report, refusalReason, refusalCode := auditQualityGates(tree, policy, budget)
	if refusalReason != nil {
		return qualityGatesRefused(refusalCode, *refusalReason)
	}
	return report
}

// checkQualityGatesDeclaration applies the declaration rules `repo-config
// validate` owns. Commands that never read the key keep the result they had.
func checkQualityGatesDeclaration(document *config.Document) error {
	mapping, ok := document.PolicyGroup(groupGovernance, validatorQualityGates)
	if !ok {
		return nil
	}
	_, err := decodeQualityGates(mapping)
	return err
}

// qualityGatesRefused is a quality-gates run that did not happen.
func qualityGatesRefused(code repository.ErrorCode, reason string) *Report {
	report := NewReport(qualityGatesCategory, subjectFile)
	report.Refusal = &reason
	report.RefusalCode = code
	return report
}
