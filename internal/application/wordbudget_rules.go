// The word-counting rule.

package application

import (
	"regexp"
	"strings"
)

// limit answers the last declared surface limit governing a path: where two
// globs match one file, the last matching entry wins, which is how a specific
// surface overrides a general tree.
func (b *wordBudget) limit(path string) *int {
	var governed *int
	for _, surface := range b.surfaces {
		ok, err := Match(surface.glob, path)
		if err != nil {
			continue
		}
		if ok {
			fail := surface.fail
			governed = &fail
		}
	}
	return governed
}

// wordPattern is what this repository means by a word when it counts runs of
// letters, marks, and digits, optionally joined by an apostrophe, hyphen, or
// underscore to another such run.
var wordPattern = regexp.MustCompile(`[\p{L}\p{M}\p{N}]+(?:['’_-][\p{L}\p{M}\p{N}]+)*`)

// countWords counts the words a text holds by the repository's own rule.
func (b *wordBudget) countWords(text string) int {
	if b.rule == wordsWhitespace {
		return len(strings.Fields(text))
	}
	return len(wordPattern.FindAllString(text, -1))
}
