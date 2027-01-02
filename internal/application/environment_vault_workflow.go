// Reading of the secret and variable references of a workflow.

package application

import (
	"strings"
)

// listedRead reports whether a literal read names a listed secret or variable.
// Names compare case-insensitively, as GitHub documents for secrets and
// configuration variables; findings.md gives the sources.
func listedRead(read workflowRead, listedSecrets, listedVariables map[string]bool) bool {
	name := strings.ToLower(read.name)
	if read.kind == "secrets" {
		return listedSecrets[name]
	}
	return listedVariables[name]
}

// workflowRead is one read an expression makes of the secrets or vars context.
// A literal read names its key; a dynamic read indexes with a non-literal
// expression; a whole-context read takes the context itself.
type workflowRead struct {
	kind    string
	name    string
	dynamic bool
}

// label names a read in a finding.
func (read workflowRead) label() string {
	switch {
	case read.name != "":
		return read.kind + "." + read.name
	case read.dynamic:
		return read.kind + "[dynamic]"
	default:
		return read.kind + " (whole context)"
	}
}

// workflowBodies returns the expression bodies a workflow text holds: each
// ${{ }} expression and each bare if: value.
func workflowBodies(text string) []string {
	expressions := workflowExpression.FindAllStringSubmatch(text, -1)
	conditions := workflowIf.FindAllStringSubmatch(text, -1)
	bodies := make([]string, 0, len(expressions)+len(conditions))
	for _, match := range expressions {
		bodies = append(bodies, match[1])
	}
	for _, match := range conditions {
		bodies = append(bodies, match[1])
	}
	return bodies
}

// workflowReads returns every read an expression body makes of the secrets or
// vars context. Quoted strings are skipped, and only whole words count, so a
// context named inside a string or inside a longer word is not a read. A word
// after a dot is a property of another value, not a context.
func workflowReads(body string) []workflowRead {
	var reads []workflowRead
	for index := 0; index < len(body); {
		if body[index] == '\'' {
			index = skipQuoted(body, index)
			continue
		}
		if !isWordByte(body[index]) {
			index++
			continue
		}
		start := index
		for index < len(body) && isWordByte(body[index]) {
			index++
		}
		kind := strings.ToLower(body[start:index])
		if (kind != "secrets" && kind != "vars") || (start > 0 && body[start-1] == '.') {
			continue
		}
		reads = append(reads, contextRead(kind, body[index:]))
	}
	return reads
}

// contextRead classifies the text after a secrets or vars word: a dotted key,
// a quoted bracket key, a dynamic bracket index, or nothing at all.
func contextRead(kind, rest string) workflowRead {
	if strings.HasPrefix(rest, ".") {
		if name := workflowName.FindString(rest[1:]); name != "" {
			return workflowRead{kind: kind, name: name}
		}
	}
	if match := workflowBracketKey.FindStringSubmatch(rest); match != nil {
		return workflowRead{kind: kind, name: match[1] + match[2]}
	}
	if strings.HasPrefix(rest, "[") {
		return workflowRead{kind: kind, dynamic: true}
	}
	return workflowRead{kind: kind}
}

// skipQuoted returns the index just past the single-quoted string that opens at
// i. A doubled quote inside the string is an escaped quote. An unterminated
// string runs to the end of the body.
func skipQuoted(body string, i int) int {
	for inner := i + 1; inner < len(body); inner++ {
		if body[inner] != '\'' {
			continue
		}
		if inner+1 < len(body) && body[inner+1] == '\'' {
			inner++
			continue
		}
		return inner + 1
	}
	return len(body)
}

// isWordByte reports whether a byte can be part of a GitHub expression word.
func isWordByte(c byte) bool {
	return c == '_' || c == '-' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
