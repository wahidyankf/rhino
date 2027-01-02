package application

import repository "github.com/wahidyankf/rhino/internal/repository/domain"

// The words of the governance context. A validator name is also its command word, dispatch category, policy group, and
// report.
const (
	validatorVendor       = repository.ValidatorVendor
	validatorLayers       = repository.ValidatorLayers
	validatorTraceability = repository.ValidatorTraceability
	validatorQualityGates = repository.ValidatorQualityGates
	validatorWordBudget   = repository.ValidatorWordBudget
	validatorDirectoryMap = repository.ValidatorDirectoryMap
)
