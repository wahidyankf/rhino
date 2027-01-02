// The per-language environment access detectors.

package application

import (
	"sort"
	"strings"
)

// detectorAccesses reads one declared source for the curated reader of its
// language, reporting only names. A computed key stays dynamic, which is a
// redacted finding rather than a reported value.
func detectorAccesses(language, source string) ([]string, bool) {
	switch language {
	case "rust":
		return quotedCalls(source, []string{"std::env::var(", "std::env::var_os("})
	case "type-script":
		return typescriptAccesses(source)
	case "f-sharp":
		return quotedCalls(source, []string{"Environment.GetEnvironmentVariable("})
	case "go":
		return quotedCalls(source, []string{"os.Getenv(", "os.LookupEnv(", "os.LookupEnv,"})
	case "terraform":
		return quotedCalls(source, []string{"get_env(", "env("})
	case "ansible":
		return ansibleAccesses(source)
	default:
		return nil, false
	}
}

func quotedCalls(source string, markers []string) ([]string, bool) {
	var keys []string
	seen := map[string]bool{}
	dynamic := false
	for _, marker := range markers {
		remainder := source
		for {
			index := strings.Index(remainder, marker)
			if index < 0 {
				break
			}
			after := strings.TrimLeft(remainder[index+len(marker):], " \t\r\n")
			key, rest, ok := quotedValue(after)
			if !ok {
				dynamic = true
				if len(after) > 0 {
					remainder = after[1:]
				} else {
					remainder = ""
				}
				continue
			}
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
			remainder = rest
		}
	}
	sort.Strings(keys)
	return keys, dynamic
}

// quotedValue splits one quoted literal from the text after it.
func quotedValue(value string) (string, string, bool) {
	if len(value) < 1 || (value[0] != '\'' && value[0] != '"') {
		return "", value, false
	}
	quote := value[0]
	rest := value[1:]
	end := strings.IndexByte(rest, quote)
	if end < 0 {
		return "", value, false
	}
	return rest[:end], rest[end+1:], true
}

func typescriptAccesses(source string) ([]string, bool) {
	keys, dynamic := quotedCalls(source, []string{"process.env["})
	dotted, dottedDynamic := dottedEnvironmentKeys(source)
	keys = mergeKeys(keys, dotted)
	keys = mergeKeys(keys, upperObjectKeys(source))
	sort.Strings(keys)
	return keys, dynamic || dottedDynamic
}

// mergeKeys appends each key in more that keys does not hold yet.
func mergeKeys(keys, more []string) []string {
	seen := map[string]bool{}
	for _, key := range keys {
		seen[key] = true
	}
	for _, key := range more {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	return keys
}

// dottedEnvironmentKeys reads each process.env.KEY access; a dot followed
// by no key is a dynamic access.
func dottedEnvironmentKeys(source string) ([]string, bool) {
	var keys []string
	dynamic := false
	remainder := source
	for {
		index := strings.Index(remainder, "process.env.")
		if index < 0 {
			return keys, dynamic
		}
		after := remainder[index+len("process.env."):]
		length := 0
		for length < len(after) && isKeyByte(after[length]) {
			length++
		}
		if length == 0 {
			dynamic = true
			remainder = after[min(1, len(after)):]
			continue
		}
		keys = append(keys, after[:length])
		remainder = after[length:]
	}
}

// upperObjectKeys reads each line that opens with an upper-case key and a
// colon, the shape of a typed environment object.
func upperObjectKeys(source string) []string {
	var keys []string
	for line := range strings.SplitSeq(source, "\n") {
		before, _, found := strings.Cut(strings.TrimLeft(line, " \t\r"), ":")
		if key := strings.TrimRight(before, " \t\r"); found && key != "" && isUpperKey(key) {
			keys = append(keys, key)
		}
	}
	return keys
}

func isKeyByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func isUpperKey(key string) bool {
	for i := range len(key) {
		c := key[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

func ansibleAccesses(source string) ([]string, bool) {
	var keys []string
	seen := map[string]bool{}
	dynamic := false
	remainder := source
	for {
		index := strings.Index(remainder, "lookup(")
		if index < 0 {
			break
		}
		after := strings.TrimLeft(remainder[index+len("lookup("):], " \t\r\n")
		lookup, rest, found := quotedValue(after)
		if !found {
			dynamic = true
			if len(after) > 0 {
				remainder = after[1:]
			} else {
				remainder = ""
			}
			continue
		}
		if lookup != formEnv {
			remainder = rest
			continue
		}
		trimmed := strings.TrimLeft(rest, " \t\r\n")
		if !strings.HasPrefix(trimmed, ",") {
			dynamic = true
			remainder = trimmed
			continue
		}
		afterComma := strings.TrimLeft(trimmed[1:], " \t\r\n")
		key, rest, found := quotedValue(afterComma)
		if !found {
			dynamic = true
			remainder = afterComma
			continue
		}
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
		remainder = rest
	}
	sort.Strings(keys)
	return keys, dynamic
}
