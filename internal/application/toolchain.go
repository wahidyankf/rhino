// Toolchain operations: declared probes and explicit provision vectors.
//
// Validate is read-only apart from the declared probe it runs: it opens no
// configuration beyond the declared toolchains group and never reports tool
// output, only rule names. Provision plans first and only applies with
// --apply, running each declared no-shell vector in declaration order and
// stopping after the first failure. Process spawning stays in the narrow
// ToolchainRunner boundary the process entry point supplies.

package application

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// ToolchainLaunch is one declared probe or provision vector. Like a gate
// launch it carries no hook surface, but unlike one it also carries no
// working directory or inherited environment conversation: the vector is
// exactly what the repository declared, and there is no shell to reinterpret
// it.
type ToolchainLaunch struct {
	Executable string
	Arguments  []string
	// TimeoutSeconds bounds one child; nil leaves no time limit.
	TimeoutSeconds *uint64
}

// ToolchainResult is what one child run produced. Stdout is captured only
// for the declared version parser; operation output never includes it.
type ToolchainResult struct {
	Code   int
	Stdout string
}

// ToolchainRunner is the only capability that starts a declared toolchain
// probe or provision vector. Validators and dry-run planners never receive
// it; tests supply a recorder.
type ToolchainRunner interface {
	Run(launch ToolchainLaunch) (ToolchainResult, error)
}

// ChildStartError is a declared child that could not be started. Status is 127
// when the executable was not found and 126 when it was found but cannot be
// executed. The runner classifies the operating-system error; the application
// reads only the status.
type ChildStartError struct {
	Status int
	Err    error
}

func (e *ChildStartError) Error() string { return e.Err.Error() }

func (e *ChildStartError) Unwrap() error { return e.Err }

// closedRunner fails every launch closed, the way the oracle's
// NoToolchainRunner does: a probe records every required toolchain as
// unavailable, and an applied provision refuses that it could not start.
type closedRunner struct{}

func (closedRunner) Run(_ ToolchainLaunch) (ToolchainResult, error) {
	return ToolchainResult{}, errNoToolchainBoundary
}

type toolchainProvision struct {
	platform   string
	executable string
	arguments  []string
}

type toolchain struct {
	id         string
	executable string
	probe      []string
	parser     *string
	version    *string
	timeout    *uint64
	provision  []toolchainProvision
	required   bool
}

func toolchainValidate(document *config.Document, runner ToolchainRunner, format Format) Outcome {
	toolchains, refusal := decodeToolchains(document)
	if refusal != nil {
		return RefuseWith(format, refusal.Code, refusal.Message)
	}
	if runner == nil {
		runner = closedRunner{}
	}
	var findings []toolchainFinding
	for _, entry := range toolchains {
		if rule := toolchainProbeRule(runner, &entry); rule != "" && entry.required {
			findings = append(findings, toolchainFinding{entry.id, rule})
		}
	}
	if len(findings) == 0 {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"toolchain-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", len(toolchains)))
		}
		return Clean(fmt.Sprintf("[toolchain-validate] checked %d declared toolchains, no findings\n",
			len(toolchains)))
	}
	return renderToolchainFindings(findings, format)
}

// toolchainFinding is one toolchain that failed its probe, and how.
type toolchainFinding struct{ id, rule string }

// toolchainProbeRule runs one toolchain's probe and names how it failed, or
// returns "" when it ran and matched its version.
func toolchainProbeRule(runner ToolchainRunner, entry *toolchain) string {
	result, err := runner.Run(ToolchainLaunch{
		Executable:     entry.executable,
		Arguments:      append([]string(nil), entry.probe...),
		TimeoutSeconds: entry.timeout,
	})
	switch {
	case err != nil:
		return "unavailable"
	case result.Code != 0:
		return "probe-failed"
	case !toolchainVersionMatches(*entry, result.Stdout):
		return "version-mismatch"
	}
	return ""
}

// renderToolchainFindings reports the failed probes with exit status 1.
func renderToolchainFindings(findings []toolchainFinding, format Format) Outcome {
	if format == JSON {
		rendered := make([]string, 0, len(findings))
		for _, found := range findings {
			rendered = append(rendered, fmt.Sprintf("{\"rule\":%s,\"toolchain\":%s}",
				domain.Quote(found.rule), domain.Quote(found.id)))
		}
		return Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"toolchain-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, found := range findings {
		fmt.Fprintf(&out, "[toolchain-validate] %s: %s\n", found.id, found.rule)
	}
	return Outcome{ExitCode: 1, Stderr: out.String()}
}

// platformName maps a Go GOOS value to the platform name a provision
// declaration uses. The name is the Rust oracle's std::env::consts::OS, the
// contract's reference. Go names macOS darwin and the oracle names it macos.
// Every other GOOS value with an oracle name is spelled the same way, and the
// Go targets the oracle has no name for (js, plan9, wasip1) pass through.
func platformName(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos
}

// provisionToolchains plans each supported provision vector by default.
// --apply is the explicit confirmation that starts the declared no-shell
// children in declaration order. goos is the host's Go GOOS value, supplied by
// the caller so the planning path runs for any host.
func provisionToolchains(document *config.Document, runner ToolchainRunner, goos string, apply bool, format Format) Outcome {
	toolchains, refusal := decodeToolchains(document)
	if refusal != nil {
		return RefuseWith(format, refusal.Code, refusal.Message)
	}
	if runner == nil {
		runner = closedRunner{}
	}
	planned, refused := planToolchains(toolchains, platformName(goos), format)
	if refused != nil {
		return *refused
	}
	if !apply {
		ids := make([]string, 0, len(planned))
		for _, item := range planned {
			ids = append(ids, item.entry.id)
		}
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"toolchain-provision\",\"count\":%d,"+
				"\"schemaVersion\":1,\"status\":\"planned\",\"toolchains\":[%s]}\n",
				len(planned), quoteList(ids)))
		}
		return Clean(fmt.Sprintf("[toolchain-provision] planned %d declared toolchains; pass --apply to run\n",
			len(planned)))
	}
	for _, item := range planned {
		if refused := runToolchainProvision(runner, item, format); refused != nil {
			return *refused
		}
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"toolchain-provision\",\"count\":%d,"+
			"\"schemaVersion\":1,\"status\":\"completed\"}\n", len(planned)))
	}
	return Clean(fmt.Sprintf("[toolchain-provision] completed %d declared toolchains\n", len(planned)))
}

// plannedToolchain is a toolchain and its provision vector for this
// platform.
type plannedToolchain struct {
	entry  toolchain
	vector toolchainProvision
}

// planToolchains picks each provisioned toolchain's vector for the platform;
// a provisioned toolchain with none refuses.
func planToolchains(toolchains []toolchain, platform string, format Format) ([]plannedToolchain, *Outcome) {
	var planned []plannedToolchain
	for _, entry := range toolchains {
		if len(entry.provision) == 0 {
			continue
		}
		matched := slices.IndexFunc(entry.provision, func(vector toolchainProvision) bool { return vector.platform == platform })
		if matched < 0 {
			refused := RefuseWith(format, domain.ToolchainUndeclared,
				fmt.Sprintf("toolchain `%s` has no provision declaration for `%s`", entry.id, platform))
			return nil, &refused
		}
		planned = append(planned, plannedToolchain{entry, entry.provision[matched]})
	}
	return planned, nil
}

// runToolchainProvision runs one provision vector; a start failure or a
// non-zero status refuses.
func runToolchainProvision(runner ToolchainRunner, item plannedToolchain, format Format) *Outcome {
	result, err := runner.Run(ToolchainLaunch{
		Executable:     item.vector.executable,
		Arguments:      append([]string(nil), item.vector.arguments...),
		TimeoutSeconds: item.entry.timeout,
	})
	if err != nil {
		refusal := RefuseWith(format, domain.ToolchainFailed,
			fmt.Sprintf("toolchain `%s` could not start: %s", item.entry.id, err.Error()))
		if start, ok := errors.AsType[*ChildStartError](err); ok {
			refusal.ExitCode = start.Status
		}
		return &refusal
	}
	if result.Code != 0 {
		refused := RefuseWith(format, domain.ToolchainFailed,
			fmt.Sprintf("toolchain `%s` provision failed with status %d", item.entry.id, result.Code))
		return &refused
	}
	return nil
}

func toolchainVersionMatches(entry toolchain, stdout string) bool {
	if entry.version == nil {
		return true
	}
	if entry.parser == nil {
		return false
	}
	var found string
	switch *entry.parser {
	case "first-line":
		if line, _, ok := strings.Cut(stdout, "\n"); ok {
			found = strings.TrimSpace(line)
		} else {
			found = strings.TrimSpace(stdout)
		}
	case "first-token":
		found = firstToken(stdout)
	}
	return found == *entry.version
}

func firstToken(stdout string) string {
	fields := strings.Fields(stdout)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func validToolchainExecutable(executable string) bool {
	return strings.TrimSpace(executable) != "" &&
		!strings.HasPrefix(executable, "-") &&
		!strings.ContainsAny(executable, "\x00\n\r")
}

func validToolchainPlatform(platform string) bool {
	if platform == "" {
		return false
	}
	for _, character := range platform {
		if character >= 'a' && character <= 'z' {
			continue
		}
		if character >= '0' && character <= '9' {
			continue
		}
		if character == '-' {
			continue
		}
		return false
	}
	return true
}

func validateToolchainPolicy(toolchains []toolchain) error {
	seen := map[string]bool{}
	for _, entry := range toolchains {
		if strings.TrimSpace(entry.id) == "" || seen[entry.id] {
			return errIdentifiersMustBeUniqueAnd
		}
		seen[entry.id] = true
		if err := validateToolchainEntry(&entry); err != nil {
			return fmt.Errorf("`%s` %w", entry.id, err)
		}
	}
	return nil
}

// validateToolchainEntry checks one entry's executable, probe, version
// pair, timeout and provision vectors.
func validateToolchainEntry(entry *toolchain) error {
	switch {
	case !validToolchainExecutable(entry.executable):
		return errHasAnInvalidExecutable
	case len(entry.probe) == 0:
		return errDeclaresNoProbeArgv
	case (entry.version == nil) != (entry.parser == nil):
		return errMustDeclareBothParserAnd
	case entry.version != nil && strings.TrimSpace(*entry.version) == "":
		return errHasAnEmptyVersionConstraint
	case entry.timeout != nil && *entry.timeout == 0:
		return errHasAZeroTimeout
	}
	if !validToolchainProvision(entry) {
		return errHasADuplicateOrInvalid
	}
	return nil
}

// validToolchainProvision reports whether each provision vector names a
// valid platform, once, and a valid executable.
func validToolchainProvision(entry *toolchain) bool {
	platforms := map[string]bool{}
	for _, vector := range entry.provision {
		if !validToolchainPlatform(vector.platform) || !validToolchainExecutable(vector.executable) || platforms[vector.platform] {
			return false
		}
		platforms[vector.platform] = true
	}
	return true
}

// decodeToolchains projects the declared toolchains group. Unknown keys
// refuse: a policy the tool silently ignored would be a check that never ran.
func decodeToolchains(document *config.Document) ([]toolchain, *RefusalError) {
	mapping, found := document.Toolchains()
	if !found {
		return nil, &RefusalError{Code: domain.ConfigUndeclared, Message: "toolchains section is not declared"}
	}
	for key := range mapping {
		if key != "entries" {
			return nil, &RefusalError{
				Code:    domain.ConfigUnusable,
				Message: fmt.Sprintf("toolchains names unknown key `%s`", key),
			}
		}
	}
	raw, present := mapping["entries"]
	if !present || raw == nil {
		return nil, nil
	}
	entries, err := decodeToolchainEntries(raw)
	if err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: err.Error()}
	}
	if err := validateToolchainPolicy(entries); err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: "toolchain policy: " + err.Error()}
	}
	return entries, nil
}

// decodeToolchainEntries decodes the entry list, each entry a mapping.
func decodeToolchainEntries(raw any) ([]toolchain, error) {
	items, found := raw.([]any)
	if !found {
		return nil, reasonError("toolchains.entries names no entries")
	}
	entries := make([]toolchain, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, reasonError("toolchains.entries names no entries")
		}
		decoded, err := decodeToolchainEntry(entry)
		if err != nil {
			return nil, err
		}
		entries = append(entries, decoded)
	}
	return entries, nil
}

func decodeToolchainEntry(entry map[string]any) (toolchain, error) {
	for key := range entry {
		switch key {
		case "id", "executable", "probe", "parser", keyVersion, "timeout-seconds", "provision", "required":
		default:
			return toolchain{}, fmt.Errorf("%w `%s`", errToolchainsEntriesNamesUnknownKey, key)
		}
	}
	ident, ok := toolchainString(entry, "id")
	if !ok {
		return toolchain{}, errToolchainsEntriesNamesNoID
	}
	executable, ok := toolchainString(entry, "executable")
	if !ok {
		return toolchain{}, errToolchainsEntriesNamesNoExecutable
	}
	decoded := toolchain{id: ident, executable: executable}
	probe, present, err := toolchainStrings(entry, "probe")
	if err != nil || (present && probe == nil) {
		return toolchain{}, errToolchainsEntriesNamesNoProbe
	}
	decoded.probe = probe
	if err := decoded.decodeOptions(entry); err != nil {
		return toolchain{}, err
	}
	return decoded, nil
}

// decodeOptions decodes the optional parser, version, timeout, required
// switch and provision vectors.
func (decoded *toolchain) decodeOptions(entry map[string]any) error {
	var err error
	if decoded.parser, err = decodeToolchainParser(entry["parser"]); err != nil {
		return err
	}
	if raw := entry[keyVersion]; raw != nil {
		text, ok := environmentScalar(raw)
		if !ok {
			return errToolchainsEntriesNamesNoVersion
		}
		decoded.version = &text
	}
	if decoded.timeout, err = decodeToolchainTimeout(entry["timeout-seconds"]); err != nil {
		return err
	}
	if raw := entry["required"]; raw != nil {
		required, ok := raw.(bool)
		if !ok {
			return errToolchainsEntriesNamesNoRequired
		}
		decoded.required = required
	}
	if raw := entry["provision"]; raw != nil {
		decoded.provision, err = decodeToolchainProvision(raw)
	}
	return err
}

// decodeToolchainParser decodes the optional version parser.
func decodeToolchainParser(raw any) (*string, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // An absent optional parser decodes to nil with no error.
	}
	text, ok := environmentScalar(raw)
	if !ok {
		return nil, errToolchainsEntriesNamesNoParser
	}
	switch text {
	case "first-line", "first-token":
		return &text, nil
	default:
		return nil, fmt.Errorf("%w `%s`", errToolchainsEntriesNamesUnknownParser, text)
	}
}

// decodeToolchainTimeout decodes the optional probe timeout, in whole
// seconds.
func decodeToolchainTimeout(raw any) (*uint64, error) {
	if raw == nil {
		return nil, nil //nolint:nilnil // An absent optional timeout decodes to nil with no error.
	}
	seconds, ok := raw.(int)
	if !ok || seconds < 0 {
		return nil, errToolchainsEntriesNamesNoTimeout
	}
	value := uint64(seconds)
	return &value, nil
}

func decodeToolchainProvision(raw any) ([]toolchainProvision, error) {
	items, ok := raw.([]any)
	if !ok {
		return nil, errToolchainsProvisionNamesNoProvision
	}
	vectors := make([]toolchainProvision, 0, len(items))
	for _, item := range items {
		vector, err := decodeToolchainVector(item)
		if err != nil {
			return nil, err
		}
		vectors = append(vectors, vector)
	}
	return vectors, nil
}

// decodeToolchainVector decodes one provision vector: its platform, its
// executable and its arguments.
func decodeToolchainVector(item any) (toolchainProvision, error) {
	var none toolchainProvision
	entry, found := item.(map[string]any)
	if !found {
		return none, errToolchainsProvisionNamesNoProvision
	}
	for key := range entry {
		switch key {
		case "platform", "executable", "arguments":
		default:
			return none, fmt.Errorf("%w `%s`", errToolchainsProvisionNamesUnknownKey, key)
		}
	}
	platform, found := toolchainString(entry, "platform")
	if !found {
		return none, errToolchainsProvisionNamesNoPlatform
	}
	executable, found := toolchainString(entry, "executable")
	if !found {
		return none, errToolchainsProvisionNamesNoExecutable
	}
	arguments, present, err := toolchainStrings(entry, "arguments")
	if err != nil || (present && arguments == nil) {
		return none, errToolchainsProvisionNamesNoArguments
	}
	return toolchainProvision{platform: platform, executable: executable, arguments: arguments}, nil
}

func toolchainString(entry map[string]any, key string) (string, bool) {
	raw, present := entry[key]
	if !present || raw == nil {
		return "", false
	}
	return environmentScalar(raw)
}

// toolchainStrings reads a declared string list the way the oracle does:
// absent stays absent, an explicit empty list stays empty, and anything else
// is not a list of names.
func toolchainStrings(entry map[string]any, key string) ([]string, bool, error) {
	raw, present := entry[key]
	if !present || raw == nil {
		return nil, false, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, true, errNotAList
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := environmentScalar(item)
		if !ok {
			return nil, true, errNotAList
		}
		values = append(values, value)
	}
	return values, true, nil
}
