package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// LocalContext is one decoded machine-local agent-context file. Every value has passed the rules in
// DecodeLocalContext, so a caller reads fields without checking their shape again.
type LocalContext struct {
	ProjectsRoot string // empty when the file sets none
	Contexts     []LocalContextEntry
	Machines     []LocalMachine
}

// LocalContextEntry is one context an agent may use on the machines it applies to.
type LocalContextEntry struct {
	Name      string
	WhenToUse string
	Path      string
	Access    string
	Notes     []string
	Hosts     []string // empty means every machine
}

// LocalMachine is one machine that may take dispatched work.
type LocalMachine struct {
	Name      string
	WhenToUse string
	SSH       string
	Path      string
	Notes     []string
	Hosts     []string // empty means every machine
	Hostname  string   // empty when the entry does not identify a machine
}

var (
	localNamePattern    = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	localHostPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	localSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	numericAddressPart  = regexp.MustCompile(`^(0[xX][0-9a-fA-F]+|[0-9]+)$`)
	yamlLinePattern     = regexp.MustCompile(`line ([0-9]+)`)
)

// localFileKeys, localEntryKeys, and localMachineKeys are the only keys each mapping of the file may hold.
func localFileKeys() []string {
	return []string{"projects_root", "contexts", "machines"}
}

func localEntryKeys() []string {
	return []string{keyName, keyWhenToUse, keyPath, "access", "notes", "hosts"}
}

func localMachineKeys() []string {
	return []string{keyName, keyWhenToUse, "ssh", keyPath, "notes", "hosts", "hostname"}
}

// DecodeLocalContext decodes and validates one machine-local agent-context file. The file argument names it in
// every refusal, and a refusal names the entry number and the field, never a value. An absent or empty
// projects_root is the same as no value.
func DecodeLocalContext(file string, text []byte) (*LocalContext, error) {
	raw, err := decodeOneMapping(file, text)
	if err != nil {
		return nil, err
	}
	if position := unknownPosition(raw, localFileKeys()...); position > 0 {
		return nil, fmt.Errorf("%s: %w %d: unknown field", file, errFieldAtPosition, position)
	}
	local := &LocalContext{}
	if local.ProjectsRoot, err = localProjectsRoot(file, raw); err != nil {
		return nil, err
	}
	if local.Contexts, err = localContexts(file, raw); err != nil {
		return nil, err
	}
	if local.Machines, err = localMachines(file, raw); err != nil {
		return nil, err
	}
	return local, nil
}

// decodeOneMapping decodes the file's one YAML document.
func decodeOneMapping(file string, text []byte) (map[string]any, error) {
	var raw map[string]any
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	if err := decoder.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w %s", file, errIsNotValidYamlAt, yamlLine(err))
	}
	var extra any
	switch err := decoder.Decode(&extra); {
	case errors.Is(err, io.EOF):
		return raw, nil
	case err != nil:
		return nil, fmt.Errorf("%s: %w %s", file, errIsNotValidYamlAt, yamlLine(err))
	default:
		return nil, fmt.Errorf("%s: %w", file, errHoldsMoreThanOneYaml)
	}
}

// localProjectsRoot reads projects_root. An absent or empty value is no value.
func localProjectsRoot(file string, raw map[string]any) (string, error) {
	value, present := raw["projects_root"]
	if !present || value == nil {
		return "", nil
	}
	root, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s: %w", file, errFieldProjectsRootExpectedText)
	}
	if root == "" {
		return "", nil
	}
	if reason := tildePathReason(root); reason != "" {
		return "", fmt.Errorf("%s: %w`: %s", file, errFieldProjectsRoot, reason)
	}
	return root, nil
}

// localContexts decodes the context entries; two may not share a name.
func localContexts(file string, raw map[string]any) ([]LocalContextEntry, error) {
	entries, err := localSequence(file, raw, "contexts")
	if err != nil {
		return nil, err
	}
	var contexts []LocalContextEntry
	names := map[string]bool{}
	for index, item := range entries {
		entry, decodeErr := decodeLocalEntry(file, index+1, item)
		if decodeErr != nil {
			return nil, decodeErr
		}
		if names[entry.Name] {
			return nil, fmt.Errorf("%s: contexts entry %d, %w", file, index+1, errFieldNameDuplicateName)
		}
		names[entry.Name] = true
		contexts = append(contexts, entry)
	}
	return contexts, nil
}

// localMachines decodes the machine entries; two may not share a name, nor,
// ignoring case, a hostname.
func localMachines(file string, raw map[string]any) ([]LocalMachine, error) {
	items, err := localSequence(file, raw, "machines")
	if err != nil {
		return nil, err
	}
	var machines []LocalMachine
	names := map[string]bool{}
	hostnames := map[string]bool{}
	for index, item := range items {
		machine, decodeErr := decodeLocalMachine(file, index+1, item)
		if decodeErr != nil {
			return nil, decodeErr
		}
		if names[machine.Name] {
			return nil, fmt.Errorf("%s: machines entry %d, %w", file, index+1, errFieldNameDuplicateName)
		}
		names[machine.Name] = true
		if machine.Hostname != "" {
			key := strings.ToLower(machine.Hostname)
			if hostnames[key] {
				return nil, fmt.Errorf("%s: machines entry %d, %w", file, index+1, errFieldHostnameDuplicateHostname)
			}
			hostnames[key] = true
		}
		machines = append(machines, machine)
	}
	return machines, nil
}

// yamlLine names the line a YAML syntax error stops at, without repeating the text around it.
func yamlLine(err error) string {
	if match := yamlLinePattern.FindStringSubmatch(err.Error()); match != nil {
		return "line " + match[1]
	}
	return "an unknown line"
}

// localSequence returns the list under key. An absent or empty value is an empty list; any other shape refuses.
func localSequence(file string, raw map[string]any, key string) ([]any, error) {
	value, present := raw[key]
	if !present || value == nil {
		return nil, nil
	}
	items, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: field `%s`: %w", file, key, errExpectedAList)
	}
	return items, nil
}

func decodeLocalEntry(file string, number int, item any) (LocalContextEntry, error) {
	where := fmt.Sprintf("contexts entry %d", number)
	mapping, ok := item.(map[string]any)
	if !ok {
		return LocalContextEntry{}, fmt.Errorf("%s: %s: %w", file, where, errExpectedAMapping)
	}
	if position := unknownPosition(mapping, localEntryKeys()...); position > 0 {
		return LocalContextEntry{}, fmt.Errorf("%s: %s, %w %d: unknown field", file, where, errFieldAtPosition, position)
	}
	entry := LocalContextEntry{}
	fields := []struct {
		key   string
		check func(value string) string
		into  *string
	}{
		{keyName, nameReason, &entry.Name},
		{keyWhenToUse, oneLineReason, &entry.WhenToUse},
		{keyPath, oneLineReason, &entry.Path},
		{"access", accessReason, &entry.Access},
	}
	for _, field := range fields {
		value, reason := requiredText(mapping, field.key, field.check)
		if reason != "" {
			return LocalContextEntry{}, fmt.Errorf("%s: %s, %w `%s`: %s", file, where, errField, field.key, reason)
		}
		*field.into = value
	}
	notes, reason := textList(mapping, "notes")
	if reason != "" {
		return LocalContextEntry{}, fmt.Errorf("%s: %s, %w`: %s", file, where, errFieldNotes, reason)
	}
	entry.Notes = notes
	hosts, reason := hostList(mapping, "hosts")
	if reason != "" {
		return LocalContextEntry{}, fmt.Errorf("%s: %s, %w`: %s", file, where, errFieldHosts, reason)
	}
	entry.Hosts = hosts
	return entry, nil
}

func decodeLocalMachine(file string, number int, item any) (LocalMachine, error) {
	where := fmt.Sprintf("machines entry %d", number)
	mapping, ok := item.(map[string]any)
	if !ok {
		return LocalMachine{}, fmt.Errorf("%s: %s: %w", file, where, errExpectedAMapping)
	}
	if position := unknownPosition(mapping, localMachineKeys()...); position > 0 {
		return LocalMachine{}, fmt.Errorf("%s: %s, %w %d: unknown field", file, where, errFieldAtPosition, position)
	}
	machine := LocalMachine{}
	fields := []struct {
		key   string
		check func(value string) string
		into  *string
	}{
		{keyName, nameReason, &machine.Name},
		{keyWhenToUse, oneLineReason, &machine.WhenToUse},
		{"ssh", sshReason, &machine.SSH},
		{keyPath, tildePathReason, &machine.Path},
	}
	for _, field := range fields {
		value, reason := requiredText(mapping, field.key, field.check)
		if reason != "" {
			return LocalMachine{}, fmt.Errorf("%s: %s, %w `%s`: %s", file, where, errField, field.key, reason)
		}
		*field.into = value
	}
	notes, reason := textList(mapping, "notes")
	if reason != "" {
		return LocalMachine{}, fmt.Errorf("%s: %s, %w`: %s", file, where, errFieldNotes, reason)
	}
	machine.Notes = notes
	hosts, reason := hostList(mapping, "hosts")
	if reason != "" {
		return LocalMachine{}, fmt.Errorf("%s: %s, %w`: %s", file, where, errFieldHosts, reason)
	}
	machine.Hosts = hosts
	if value, present := mapping["hostname"]; present && value != nil {
		host, reason := hostValue(value)
		if reason != "" {
			return LocalMachine{}, fmt.Errorf("%s: %s, %w`: %s", file, where, errFieldHostname, reason)
		}
		machine.Hostname = host
	}
	return machine, nil
}

// requiredText reads a required one-line text field, and returns the reason it is unusable when it is not.
func requiredText(mapping map[string]any, key string, check func(string) string) (string, string) {
	value, present := mapping[key]
	if !present || value == nil {
		return "", "is required"
	}
	text, ok := value.(string)
	if !ok {
		return "", "expected text"
	}
	if strings.TrimSpace(text) == "" {
		return "", "must not be empty"
	}
	return text, check(text)
}

// textList reads an optional list of one-line, non-empty texts.
func textList(mapping map[string]any, key string) ([]string, string) {
	value, present := mapping[key]
	if !present || value == nil {
		return nil, ""
	}
	items, ok := value.([]any)
	if !ok {
		return nil, "expected a list"
	}
	var texts []string
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, "every item must be text"
		}
		if reason := oneLineReason(text); reason != "" {
			return nil, reason
		}
		if strings.TrimSpace(text) == "" {
			return nil, "every item must be non-empty"
		}
		texts = append(texts, text)
	}
	return texts, ""
}

// hostList reads an optional list of machine short names.
func hostList(mapping map[string]any, key string) ([]string, string) {
	value, present := mapping[key]
	if !present || value == nil {
		return nil, ""
	}
	items, ok := value.([]any)
	if !ok {
		return nil, "expected a list"
	}
	if len(items) == 0 {
		return nil, "must not be empty; omit it to apply everywhere"
	}
	var hosts []string
	for _, item := range items {
		host, reason := hostValue(item)
		if reason != "" {
			return nil, reason
		}
		hosts = append(hosts, host)
	}
	return hosts, ""
}

// hostValue checks one machine short name: letters, digits, `_`, and `-`, with no domain.
func hostValue(value any) (string, string) {
	host, ok := value.(string)
	if !ok {
		return "", "expected text"
	}
	if !localHostPattern.MatchString(host) {
		return "", "a machine name holds only letters, digits, `_`, and `-`, without a domain"
	}
	return host, ""
}

// nameReason checks a name: letters, digits, `.`, `_`, and `-`.
func nameReason(value string) string {
	if !localNamePattern.MatchString(value) {
		return "holds only letters, digits, `.`, `_`, and `-`"
	}
	return ""
}

// oneLineReason refuses text that spans more than one line.
// oneLineReason refuses text that is not one plain line: a line break or separator, or any control character.
func oneLineReason(value string) string {
	for _, r := range value {
		if r == '\u2028' || r == '\u2029' || unicode.IsControl(r) {
			return "must be one line, with no control character"
		}
	}
	return ""
}

// unknownPosition names the first key a mapping holds outside allowed, by its place in sorted order. It never
// returns the key's text, because that text is unvalidated input. Zero means every key is known.
func unknownPosition(mapping map[string]any, allowed ...string) int {
	for index, key := range sortedKeys(mapping) {
		if !containsString(allowed, key) {
			return index + 1
		}
	}
	return 0
}

// isNumericAddress reports whether every dot-separated part is a decimal or 0x-hex number, with at most one trailing
// dot. Such a value is an address form that name resolution accepts, so it is never an ssh alias.
func isNumericAddress(value string) bool {
	for part := range strings.SplitSeq(strings.TrimSuffix(value, "."), ".") {
		if !numericAddressPart.MatchString(part) {
			return false
		}
	}
	return true
}

// accessReason checks the access of a context entry.
func accessReason(value string) string {
	if value != "read_only" && value != "read_write" {
		return "expected `read_only` or `read_write`"
	}
	return ""
}

// sshReason checks an ssh alias: it names one alias, never an address, and never starts with a dash.
func sshReason(value string) string {
	switch {
	case !localNamePattern.MatchString(value):
		return "holds only letters, digits, `.`, `_`, and `-`"
	case strings.HasPrefix(value, "-"):
		return "must not start with `-`"
	case isNumericAddress(value):
		return "must be an ssh alias, not an IP address"
	}
	return ""
}

// tildePathReason checks a path in the form `~` or `~/` followed by segments, with no empty, `.`, or `..` segment.
func tildePathReason(value string) string {
	if value == "~" {
		return ""
	}
	if !strings.HasPrefix(value, "~/") {
		return "expected `~` or a path under `~/`"
	}
	for segment := range strings.SplitSeq(value[2:], "/") {
		switch {
		case segment == "" || segment == "." || segment == "..":
			return "has an empty, `.`, or `..` segment"
		case !localSegmentPattern.MatchString(segment):
			return "has a segment outside letters, digits, `.`, `_`, and `-`"
		}
	}
	return ""
}

// LocalContextFiles returns the declared root file names of the machine-local context, the file and then its
// example, and whether the context switch is declared. An absent or null group is undeclared.
func (d *Document) LocalContextFiles() (string, string, bool, error) {
	return rootFilePair(d.raw["context"], "context", "context.")
}

// rootFilePair reads one `{file, example}` group that names a machine-local file and its tracked example, both at the
// repository root. It returns the file, the example, and whether the group is declared. A refusal names the group
// by label, and one of its keys as prefix followed by the key.
func rootFilePair(raw any, label, prefix string) (string, string, bool, error) {
	if raw == nil {
		return "", "", false, nil
	}
	section, ok := raw.(map[string]any)
	if !ok {
		return "", "", true, fmt.Errorf("%s: %s %w", Path, label, errMustBeAMapping)
	}
	if unknown := unknownKeys(section, "file", "example"); unknown != "" {
		return "", "", true, fmt.Errorf("%s: %s %w `%s`", Path, label, errNamesUnknownKey, unknown)
	}
	file, err := rootFileName(section, prefix, "file")
	if err != nil {
		return "", "", true, err
	}
	example, err := rootFileName(section, prefix, "example")
	if err != nil {
		return "", "", true, err
	}
	if file == example {
		return "", "", true, fmt.Errorf("%s: %sfile and %s%w", Path, prefix, prefix, errExampleMustNameDifferentFiles)
	}
	return file, example, true, nil
}

// rootFileName reads one plain file name at the repository root: no folder part, not `.` or `..`, and not the
// configuration file itself.
func rootFileName(section map[string]any, prefix, key string) (string, error) {
	value, ok := section[key].(string)
	if !ok || value == "" {
		return "", fmt.Errorf("%s: %s%s %w", Path, prefix, key, errMustNameAFileAt)
	}
	if value == "." || value == ".." || strings.ContainsAny(value, "/\\") {
		return "", fmt.Errorf("%s: %s%s %w", Path, prefix, key, errMustBeAPlainFile)
	}
	if value == Path {
		return "", fmt.Errorf("%s: %s%s %w", Path, prefix, key, errMustNotNameTheConfiguration)
	}
	return value, nil
}
