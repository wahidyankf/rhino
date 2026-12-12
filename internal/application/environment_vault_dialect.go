package application

import (
	"regexp"
	"sort"
	"strings"
)

var (
	// envKeyPattern is a key the env dialect reads: a shell name.
	envKeyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// envBarePattern is a value the env dialect writes without quotes.
	envBarePattern = regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]*$`)
)

// parseEnvDialect reads KEY=value lines. It returns the values, or the first
// line it cannot read, numbered from one. Blank lines and comments are skipped;
// an optional export prefix is allowed; a key may appear once.
func parseEnvDialect(text string) (map[string]string, int) {
	values := map[string]string{}
	for index, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, " \t\r")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(trimmed, "export "); ok {
			trimmed = strings.TrimLeft(rest, " \t")
		}
		key, value, found := strings.Cut(trimmed, "=")
		if !found || !envKeyPattern.MatchString(key) {
			return nil, index + 1
		}
		if _, duplicate := values[key]; duplicate {
			return nil, index + 1
		}
		decoded, ok := decodeEnvValue(value)
		if !ok {
			return nil, index + 1
		}
		values[key] = decoded
	}
	return values, 0
}

// decodeEnvValue reads one value: a run of bare bytes, single-quoted text
// with no escapes, double-quoted text with no escapes or substitution, and
// \' outside quotes for a quote, the run the single-quoted form writes for it.
func decodeEnvValue(value string) (string, bool) {
	var out strings.Builder
	for index := 0; index < len(value); {
		switch char := value[index]; {
		case char == '\'' || char == '"':
			inner, next, ok := envQuoted(value, index)
			if !ok {
				return "", false
			}
			out.WriteString(inner)
			index = next
		case char == '\\' && index+1 < len(value) && value[index+1] == '\'':
			out.WriteByte('\'')
			index += 2
		case envBarePattern.MatchString(string(char)):
			out.WriteByte(char)
			index++
		default:
			return "", false
		}
	}
	return out.String(), true
}

// envQuoted reads the quoted text that opens at index, and where reading
// resumes past both quotes. A double-quoted text may not hold anything a
// shell would expand.
func envQuoted(value string, index int) (string, int, bool) {
	quote := value[index]
	end := strings.IndexByte(value[index+1:], quote)
	if end < 0 {
		return "", 0, false
	}
	inner := value[index+1 : index+1+end]
	if quote == '"' && strings.ContainsAny(inner, "\\$`") {
		return "", 0, false
	}
	return inner, index + 1 + end + 1, true
}

// encodeEnvValue writes one value: bare when every byte is plain, otherwise
// single-quoted, each quote written as a close-quote, backslash-quote, open-quote
// run. The caller refuses a value with a line break first, because no single
// line can hold it.
func encodeEnvValue(value string) string {
	if envBarePattern.MatchString(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// sortedValueNames returns the keys of values in byte order.
func sortedValueNames(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
