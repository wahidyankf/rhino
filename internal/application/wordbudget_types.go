// The declared word budgets.

package application

// wordBudgetRule is what the repository means by a word.
type wordBudgetRule int

const (
	wordsLettersDigits wordBudgetRule = iota
	wordsWhitespace
)

// wordBudgetSurface is one declared surface with its failure limit.
type wordBudgetSurface struct {
	glob string
	fail int
}

// wordBudget is the declared budget the split-workflow check measures
// against when the repository declares one.
type wordBudget struct {
	rule     wordBudgetRule
	surfaces []wordBudgetSurface
}
