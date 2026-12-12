// Environment operations: declared local setup and redacted validation.
//
// Validate is read-only: it opens only declared detector sources and reports
// only names, never values. Init, backup, and restore hold the narrow
// EnvironmentStore boundary; a nil store fails closed, so validators and
// dry-run planners never write.

package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// EnvironmentFile is one declared target with its desired bytes.
type EnvironmentFile struct {
	Path     string
	Contents string
}

// EnvironmentRestoreFile is one declared target with its backup bytes.
// Replace authorizes overwriting an existing target.
type EnvironmentRestoreFile struct {
	Path     string
	Contents string
	Replace  bool
}

// EnvironmentStore is the narrow write boundary only init, backup, and
// restore hold. Validators never receive it.
type EnvironmentStore interface {
	Create(root string, files []EnvironmentFile) error
	Restore(root string, files []EnvironmentRestoreFile) error
}

// indexedTree is the narrow read boundary only the staging guard holds: the
// Git index snapshot without its staged deletions, never the mutable working
// tree.
type indexedTree interface {
	IndexedPresentFiles() ([]string, error)
}

type environmentExample struct {
	source string
	target string
}

type stagedPolicy struct {
	forbidden []string
	allowed   []string
}

type environmentContract struct {
	path string
	keys []string
}

type environmentDetector struct {
	language string
	paths    []string
}

type environmentAllowlist struct {
	rule   string
	path   string
	key    string
	reason string
	owner  string
	expiry string
}

type environmentPolicy struct {
	examples   []environmentExample
	staged     *stagedPolicy
	contracts  []environmentContract
	detectors  []environmentDetector
	allowlists []environmentAllowlist
}

func environmentValidate(document *config.Document, tree Tree, format Format) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if err := validateDetectorPolicy(policy); err != nil {
		return RefuseWith(format, domain.ConfigUnusable, "environment detector policy: "+err.Error())
	}
	vaultFound, vaultInspected, failure := vaultChecks(document, tree)
	if failure != nil {
		return RefuseWith(format, failure.code, failure.message)
	}
	scan := &environmentScan{findings: map[environmentFinding]bool{}, inspected: vaultInspected}
	if refused := scan.staged(policy, tree, format); refused != nil {
		return *refused
	}
	if refused := scan.detected(policy, tree, format); refused != nil {
		return *refused
	}
	ordered := make([]environmentFinding, 0, len(scan.findings)+len(vaultFound))
	for finding := range scan.findings {
		if finding.rule == "staged-environment-file" || !allowlisted(policy, finding) {
			ordered = append(ordered, finding)
		}
	}
	// Vault findings take no allowlist: an allowlist entry must not be able to
	// excuse the very classification the vault rules exist to require.
	ordered = append(ordered, vaultFound...)
	sort.Slice(ordered, func(i, j int) bool { return compareEnvironmentFindings(ordered[i], ordered[j]) < 0 })
	return renderEnvironmentFindings(ordered, scan.inspected, format)
}

// environmentScan gathers the environment findings and counts what it read.
type environmentScan struct {
	findings  map[environmentFinding]bool
	inspected int
}

// staged runs the staging guard: a staged file the guard forbids and does
// not allow is a finding.
func (scan *environmentScan) staged(policy *environmentPolicy, tree Tree, format Format) *Outcome {
	if policy.staged == nil {
		return nil
	}
	for _, path := range policy.staged.allowed {
		if !isExactPath(path) {
			return refusalOf(format, domain.PathEscapesRoot,
				"environment staging guard allows only exact repository-relative paths")
		}
	}
	forbidden, allowed, err := compileStaged(policy.staged)
	if err != nil {
		return refusalOf(format, domain.ConfigUnusable, "environment staging guard: "+err.Error())
	}
	indexed, ok := tree.(indexedTree)
	if !ok {
		return refusalOf(format, domain.RepositoryUnusable,
			"environment staging guard refused: this tree has no Git index snapshot boundary")
	}
	staged, err := indexed.IndexedPresentFiles()
	if err != nil {
		return refusalOf(format, domain.RepositoryUnusable,
			"environment staging guard refused: "+err.Error())
	}
	scan.inspected += len(staged)
	for _, path := range staged {
		if matchAny(forbidden, path) && !matchAny(allowed, path) {
			scan.findings[environmentFinding{rule: "staged-environment-file", path: path}] = true
		}
	}
	return nil
}

// detected reads each detector source for the keys it reads, and compares
// them with the declared contracts both ways.
func (scan *environmentScan) detected(policy *environmentPolicy, tree Tree, format Format) *Outcome {
	declared := map[[2]string]bool{}
	declaredKeys := map[string]bool{}
	for _, contract := range policy.contracts {
		for _, key := range contract.keys {
			declared[[2]string{contract.path, key}] = true
			declaredKeys[key] = true
		}
	}
	readKeys := map[string]bool{}
	for _, detector := range policy.detectors {
		for _, path := range detector.paths {
			if refused := scan.detect(detector.language, path, tree, declaredKeys, readKeys, format); refused != nil {
				return refused
			}
		}
	}
	for pair := range declared {
		if !readKeys[pair[1]] {
			scan.findings[environmentFinding{rule: "declared-but-unread", path: pair[0], key: pair[1], hasKey: true}] = true
		}
	}
	return nil
}

// detect reads one detector source and records the keys it reads.
func (scan *environmentScan) detect(language, path string, tree Tree, declaredKeys, readKeys map[string]bool, format Format) *Outcome {
	scan.inspected++
	source, readErr := tree.Read(path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			scan.findings[environmentFinding{rule: "declared-source-unread", path: path}] = true
			return nil
		case ReadNotText:
			return refusalOf(format, domain.FileUnreadable,
				"environment detector source `"+path+"` holds no text")
		default:
			return refusalOf(format, domain.FileUnreadable,
				"environment detector source `"+path+"` is unreadable: "+readErr.Reason)
		}
	}
	keys, dynamic := detectorAccesses(language, source)
	for _, key := range keys {
		readKeys[key] = true
		if !declaredKeys[key] {
			scan.findings[environmentFinding{rule: "read-but-undeclared", path: path, key: key, hasKey: true}] = true
		}
	}
	if dynamic {
		scan.findings[environmentFinding{rule: "unsupported-dynamic-access", path: path, key: "<dynamic>", hasKey: true}] = true
	}
	return nil
}

type environmentFinding struct {
	rule   string
	path   string
	key    string
	hasKey bool
}

func compareEnvironmentFindings(left, right environmentFinding) int {
	if left.rule != right.rule {
		if left.rule < right.rule {
			return -1
		}
		return 1
	}
	if left.path != right.path {
		if left.path < right.path {
			return -1
		}
		return 1
	}
	switch {
	case left.key < right.key:
		return -1
	case left.key > right.key:
		return 1
	}
	return 0
}

func allowlisted(policy *environmentPolicy, finding environmentFinding) bool {
	if !finding.hasKey {
		return false
	}
	for _, allow := range policy.allowlists {
		if allow.rule == finding.rule && allow.path == finding.path && allow.key == finding.key {
			return true
		}
	}
	return false
}

func renderEnvironmentFindings(findings []environmentFinding, inspected int, format Format) Outcome {
	if len(findings) == 0 {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"environment-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", inspected))
		}
		return Clean(fmt.Sprintf("[environment-validate] checked %d declared files, no findings\n", inspected))
	}
	if format == JSON {
		rendered := make([]string, 0, len(findings))
		for _, finding := range findings {
			key := yamlNull
			if finding.hasKey {
				key = domain.Quote(finding.key)
			}
			rendered = append(rendered, fmt.Sprintf("{\"key\":%s,\"path\":%s,\"rule\":%s}",
				key, domain.Quote(finding.path), domain.Quote(finding.rule)))
		}
		return Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"environment-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, finding := range findings {
		if finding.hasKey {
			fmt.Fprintf(&out, "[environment-validate] %s: %s (%s)\n", finding.path, finding.rule, finding.key)
		} else {
			fmt.Fprintf(&out, "[environment-validate] %s: %s\n", finding.path, finding.rule)
		}
	}
	return Outcome{ExitCode: 1, Stderr: out.String()}
}

// compileStaged checks the staged policy's patterns and returns the forbidden
// patterns, then the allowed ones.
func compileStaged(staged *stagedPolicy) ([]string, []string, error) {
	check := func(patterns []string) ([]string, error) {
		for _, pattern := range patterns {
			if leavesRootPattern(pattern) {
				return nil, fmt.Errorf("path pattern `%s` %w", pattern, errMustBeRelativeToThe)
			}
			if _, matchErr := Match(pattern, pattern); matchErr != nil {
				return nil, fmt.Errorf("%w `%s`: %s", errInvalidPathPattern, pattern, matchErr.Error())
			}
		}
		return patterns, nil
	}
	forbidden, err := check(staged.forbidden)
	if err != nil {
		return nil, nil, err
	}
	allowed, err := check(staged.allowed)
	if err != nil {
		return nil, nil, err
	}
	return forbidden, allowed, nil
}

func leavesRootPattern(pattern string) bool {
	if strings.HasPrefix(pattern, "/") {
		return true
	}
	return slices.Contains(strings.Split(pattern, "/"), "..")
}

func matchAny(patterns []string, path string) bool {
	for _, pattern := range patterns {
		if ok, err := Match(pattern, path); err == nil && ok {
			return true
		}
	}
	return false
}

// refuseEnvironment renders a decode refusal for the requested format.
func refuseEnvironment(format Format, refusal *RefusalError) Outcome {
	return Refused(domain.Body(format, refusal.Code, refusal.Message))
}

// decodeEnvironment projects the declared environment group. Unknown keys
// refuse: a policy the tool silently ignored would be a check that never ran.
func decodeEnvironment(document *config.Document) (*environmentPolicy, *RefusalError) {
	mapping, ok := document.Environment()
	if !ok {
		return nil, &RefusalError{Code: domain.ConfigUndeclared, Message: "environment section is not declared"}
	}
	policy := &environmentPolicy{}
	for key := range mapping {
		switch key {
		case "examples", "staged", "contracts", "detectors", "allowlists", classVault:
		default:
			return nil, &RefusalError{
				Code:    domain.ConfigUnusable,
				Message: fmt.Sprintf("environment names unknown key `%s`", key),
			}
		}
	}
	var err error
	if policy.examples, err = decodeEnvironmentExamples(mapping); err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: err.Error()}
	}
	if policy.staged, err = decodeStagedPolicy(mapping); err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: err.Error()}
	}
	if policy.contracts, err = decodeEnvironmentContracts(mapping); err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: err.Error()}
	}
	if policy.detectors, err = decodeEnvironmentDetectors(mapping); err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: err.Error()}
	}
	if policy.allowlists, err = decodeEnvironmentAllowlists(mapping); err != nil {
		return nil, &RefusalError{Code: domain.ConfigUnusable, Message: err.Error()}
	}
	return policy, nil
}

func decodeEnvironmentExamples(mapping map[string]any) ([]environmentExample, error) {
	raw, present := mapping["examples"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentExamplesNamesNoExamples
	}
	examples := make([]environmentExample, 0, len(items))
	for _, item := range items {
		entry, found := item.(map[string]any)
		if !found {
			return nil, errEnvironmentExamplesNamesNoSource
		}
		for key := range entry {
			if key != "source" && key != "target" {
				return nil, fmt.Errorf("%w `%s`", errEnvironmentExamplesNamesUnknownKey, key)
			}
		}
		source, found := entry["source"].(string)
		if !found {
			return nil, errEnvironmentExamplesNamesNoSource
		}
		target, found := entry["target"].(string)
		if !found {
			return nil, errEnvironmentExamplesNamesNoSource
		}
		examples = append(examples, environmentExample{source: source, target: target})
	}
	return examples, nil
}

func decodeEnvironmentStrings(mapping map[string]any, key string) ([]string, error) {
	raw, present := mapping[key]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("environment.%s %w", key, errNamesNoPaths)
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := environmentScalar(item)
		if !ok {
			return nil, fmt.Errorf("environment.%s %w", key, errNamesNoPaths)
		}
		values = append(values, value)
	}
	return values, nil
}

// environmentScalar reads one declared scalar the way the oracle does: plain
// strings stay strings, and an unquoted ISO date stays its calendar text
// rather than becoming a timestamp. Anything else is not a name.
func environmentScalar(raw any) (string, bool) {
	switch value := raw.(type) {
	case string:
		return value, true
	case time.Time:
		return value.Format("2006-01-02"), true
	default:
		return "", false
	}
}

func decodeStagedPolicy(mapping map[string]any) (*stagedPolicy, error) {
	raw, present := mapping["staged"]
	if !present {
		return nil, nil //nolint:nilnil // An absent optional declaration decodes to nil with no error.
	}
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil, errEnvironmentStagedNamesNoStaged
	}
	for key := range entry {
		if key != "forbidden" && key != "allowed" {
			return nil, fmt.Errorf("%w `%s`", errEnvironmentStagedNamesUnknownKey, key)
		}
	}
	staged := &stagedPolicy{}
	var err error
	if staged.forbidden, err = decodeEnvironmentStrings(entry, "forbidden"); err != nil {
		return nil, err
	}
	if staged.allowed, err = decodeEnvironmentStrings(entry, "allowed"); err != nil {
		return nil, err
	}
	return staged, nil
}

func decodeEnvironmentContracts(mapping map[string]any) ([]environmentContract, error) {
	raw, present := mapping["contracts"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentContractsNamesNoContracts
	}
	contracts := make([]environmentContract, 0, len(items))
	for _, item := range items {
		entry, found := item.(map[string]any)
		if !found {
			return nil, errEnvironmentContractsNamesNoContracts
		}
		for key := range entry {
			if key != keyPath && key != "keys" {
				return nil, fmt.Errorf("%w `%s`", errEnvironmentContractsNamesUnknownKey, key)
			}
		}
		path, found := entry[keyPath].(string)
		if !found {
			return nil, errEnvironmentContractsNamesNoPath
		}
		keys, err := decodeEnvironmentStrings(entry, "keys")
		if err != nil {
			return nil, err
		}
		contracts = append(contracts, environmentContract{path: path, keys: keys})
	}
	return contracts, nil
}

func decodeEnvironmentDetectors(mapping map[string]any) ([]environmentDetector, error) {
	raw, present := mapping["detectors"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentDetectorsNamesNoDetectors
	}
	detectors := make([]environmentDetector, 0, len(items))
	for _, item := range items {
		detector, err := decodeEnvironmentDetector(item)
		if err != nil {
			return nil, err
		}
		detectors = append(detectors, detector)
	}
	return detectors, nil
}

// decodeEnvironmentDetector decodes one detector: a known language and its
// source paths.
func decodeEnvironmentDetector(item any) (environmentDetector, error) {
	var none environmentDetector
	entry, found := item.(map[string]any)
	if !found {
		return none, errEnvironmentDetectorsNamesNoDetectors
	}
	for key := range entry {
		if key != "language" && key != keyPaths {
			return none, fmt.Errorf("%w `%s`", errEnvironmentDetectorsNamesUnknownKey, key)
		}
	}
	language, found := entry["language"].(string)
	if !found {
		return none, errEnvironmentDetectorsNamesNoLanguage
	}
	switch language {
	case "rust", "type-script", "f-sharp", "go", "terraform", "ansible":
	default:
		return none, fmt.Errorf("%w `%s`", errEnvironmentDetectorsNamesUnknownLanguage, language)
	}
	paths, err := decodeEnvironmentStrings(entry, keyPaths)
	if err != nil {
		return none, err
	}
	return environmentDetector{language: language, paths: paths}, nil
}

func decodeEnvironmentAllowlists(mapping map[string]any) ([]environmentAllowlist, error) {
	raw, present := mapping["allowlists"]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errEnvironmentAllowlistsNamesNoAllowlists
	}
	allowlists := make([]environmentAllowlist, 0, len(items))
	for _, item := range items {
		allow, err := decodeEnvironmentAllowlist(item)
		if err != nil {
			return nil, err
		}
		allowlists = append(allowlists, allow)
	}
	return allowlists, nil
}

// decodeEnvironmentAllowlist decodes one allowlist entry, every field
// required.
func decodeEnvironmentAllowlist(item any) (environmentAllowlist, error) {
	allow := environmentAllowlist{}
	entry, ok := item.(map[string]any)
	if !ok {
		return allow, errEnvironmentAllowlistsNamesNoAllowlists
	}
	for key := range entry {
		switch key {
		case "rule", keyPath, "key", "reason", "owner", "expiry":
		default:
			return allow, fmt.Errorf("%w `%s`", errEnvironmentAllowlistsNamesUnknownKey, key)
		}
	}
	var okRule, okPath, okKey, okReason, okOwner, okExpiry bool
	allow.rule, okRule = entry["rule"].(string)
	allow.path, okPath = entry[keyPath].(string)
	allow.key, okKey = entry["key"].(string)
	allow.reason, okReason = entry["reason"].(string)
	allow.owner, okOwner = entry["owner"].(string)
	allow.expiry, okExpiry = environmentScalar(entry["expiry"])
	if !okRule || !okPath || !okKey || !okReason || !okOwner || !okExpiry {
		return allow, errEnvironmentAllowlistsNamesNoRule
	}
	return allow, nil
}

// validateDetectorPolicy refuses a policy that names no exact checkable
// surface, before any file is opened.
func validateDetectorPolicy(policy *environmentPolicy) error {
	pairs := map[[2]string]bool{}
	for _, contract := range policy.contracts {
		if !isExactPath(contract.path) {
			return errContractPathsMustBeExact
		}
		for _, key := range contract.keys {
			if !isEnvironmentKey(key) || pairs[[2]string{contract.path, key}] {
				return errContractKeysMustBeUnique
			}
			pairs[[2]string{contract.path, key}] = true
		}
	}
	if err := validateDetectorSources(policy.detectors); err != nil {
		return err
	}
	rows := map[[3]string]bool{}
	for _, allow := range policy.allowlists {
		row := [3]string{allow.rule, allow.path, allow.key}
		if !allowlistComplete(&allow) || rows[row] {
			return errAllowlistsRequireUniqueExactRule
		}
		rows[row] = true
	}
	return nil
}

// validateDetectorSources requires each detector to name at least one exact
// source path, no path twice for one language.
func validateDetectorSources(detectors []environmentDetector) error {
	seen := map[[2]string]bool{}
	for _, detector := range detectors {
		if len(detector.paths) == 0 {
			return errEachDetectorRequiresOneOr
		}
		for _, path := range detector.paths {
			if !isExactPath(path) || seen[[2]string{detector.language, path}] {
				return errDetectorSourcePathsMustBe
			}
			seen[[2]string{detector.language, path}] = true
		}
	}
	return nil
}

// allowlistComplete reports whether an allowlist entry names its rule, an
// exact path, a key, a reason, an owner and an ISO expiry date.
func allowlistComplete(allow *environmentAllowlist) bool {
	return strings.TrimSpace(allow.rule) != "" && isExactPath(allow.path) &&
		isEnvironmentKey(allow.key) && strings.TrimSpace(allow.reason) != "" &&
		strings.TrimSpace(allow.owner) != "" && isISODate(allow.expiry)
}

// isRelativeFile answers whether a path names a file inside the root: no
// emptiness, no leading slash, no dot segments, no smuggled separators.
// Unlike an exact path it may carry glob metacharacters; the environment
// leaves never match globs, they only refuse them elsewhere.
func isRelativeFile(path string) bool {
	if strings.TrimSpace(path) == "" || strings.HasPrefix(path, "/") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, '\\') {
			return false
		}
	}
	return true
}

func isEnvironmentKey(key string) bool {
	if key == "" || !isKeyHead(key[0]) {
		return false
	}
	for i := 1; i < len(key); i++ {
		if !isKeyHead(key[i]) && (key[i] < '0' || key[i] > '9') {
			return false
		}
	}
	return true
}

// isKeyHead reports whether a byte may open an environment key: an ASCII
// letter or an underscore.
func isKeyHead(c byte) bool {
	return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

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

// environmentInit plans the declared example copies, and writes them only
// with explicit authorization. A plan never reaches the write boundary.
func environmentInit(document *config.Document, tree Tree, store EnvironmentStore, apply bool, format Format) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if len(policy.examples) == 0 {
		return RefuseWith(format, domain.ConfigUndeclared, "environment policy declares no example targets")
	}
	files, targets, refused := environmentInitFiles(policy, tree, format)
	if refused != nil {
		return *refused
	}
	if !apply {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
				"\"status\":\"planned\",\"targets\":[%s]}\n",
				len(files), quoteList(targets)))
		}
		return Clean(fmt.Sprintf("[environment-init] planned %d declared targets; pass --apply to write\n", len(files)))
	}
	if store == nil {
		return RefuseWith(format, domain.FileUnwritable,
			"environment initialization refused: this entry point has no environment write boundary")
	}
	if refused := createEnvironmentFiles(tree, store, files, "environment initialization", format); refused != nil {
		return *refused
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(targets), quoteList(targets)))
	}
	return Clean("[environment-init] created declared targets\n")
}

// environmentInitFiles reads each example for its target. A target declared
// twice, or present already, refuses.
func environmentInitFiles(policy *environmentPolicy, tree Tree, format Format) ([]EnvironmentFile, []string, *Outcome) {
	files := make([]EnvironmentFile, 0, len(policy.examples))
	targets := make([]string, 0, len(policy.examples))
	seen := map[string]bool{}
	for _, example := range policy.examples {
		if refused := environmentExampleRefusal(example, seen, tree, format); refused != nil {
			return nil, nil, refused
		}
		seen[example.target] = true
		contents, refused := readEnvironmentFile(tree, example.source, "example", format)
		if refused != nil {
			return nil, nil, refused
		}
		files = append(files, EnvironmentFile{Path: example.target, Contents: contents})
		targets = append(targets, example.target)
	}
	return files, targets, nil
}

// environmentExampleRefusal refuses an example whose paths leave the root or
// coincide, and a target already declared or present.
func environmentExampleRefusal(example environmentExample, seen map[string]bool, tree Tree, format Format) *Outcome {
	switch {
	case !isRelativeFile(example.source) || !isRelativeFile(example.target):
		return refusalOf(format, domain.PathEscapesRoot, "environment example leaves the repository root")
	case example.source == example.target:
		return refusalOf(format, domain.ConfigUnusable, "environment example source and target are the same")
	case seen[example.target]:
		return refusalOf(format, domain.ConfigUnusable,
			"environment target `"+example.target+"` is declared more than once")
	case tree.Exists(example.target):
		return refusalOf(format, domain.FileExists,
			"environment target `"+example.target+"` already exists")
	}
	return nil
}

// environmentBackup copies declared targets into an explicit destination.
// An explicitly empty policy is a valid zero-file plan.
func environmentBackup(document *config.Document, tree Tree, store EnvironmentStore,
	destination *string, format Format,
) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if refused := environmentDirectoryRefusal(destination, "backup", format); refused != nil {
		return *refused
	}
	files := make([]EnvironmentFile, 0, len(policy.examples))
	written := make([]string, 0, len(policy.examples))
	for _, example := range policy.examples {
		if !isRelativeFile(example.target) {
			return RefuseWith(format, domain.PathEscapesRoot, "environment example leaves the repository root")
		}
		contents, refused := readEnvironmentFile(tree, example.target, "target", format)
		if refused != nil {
			return *refused
		}
		path := backupPath(*destination, example.target)
		files = append(files, EnvironmentFile{Path: path, Contents: contents})
		written = append(written, path)
	}
	if refused := createEnvironmentFiles(tree, store, files, "environment backup", format); refused != nil {
		return *refused
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-backup\",\"count\":%d,\"destination\":%s,"+
			"\"files\":[%s],\"schemaVersion\":1,\"status\":\"completed\"}\n",
			len(written), domain.Quote(*destination), quoteList(written)))
	}
	return Clean(fmt.Sprintf("[environment-backup] completed %d declared files into %s\n", len(written), *destination))
}

// createEnvironmentFiles writes the files through the store. Writing none
// needs no store.
func createEnvironmentFiles(tree Tree, store EnvironmentStore, files []EnvironmentFile, action string, format Format) *Outcome {
	if len(files) == 0 {
		return nil
	}
	if store == nil {
		return refusalOf(format, domain.FileUnwritable,
			action+" refused: this entry point has no environment write boundary")
	}
	if err := store.Create(tree.Root(), files); err != nil {
		return refusalOf(format, domain.FileUnwritable, action+" refused: "+err.Error())
	}
	return nil
}

func backupPath(destination, target string) string {
	trimmed := strings.Trim(destination, "/")
	if trimmed == "" || trimmed == "." {
		return target
	}
	return trimmed + "/" + target
}

// environmentRestore copies declared targets back from an explicit backup
// directory. A conflicting target is never overwritten without --force.
func environmentRestore(document *config.Document, tree Tree, store EnvironmentStore,
	directory *string, force bool, format Format,
) Outcome {
	policy, refusal := decodeEnvironment(document)
	if refusal != nil {
		return refuseEnvironment(format, refusal)
	}
	if refused := environmentDirectoryRefusal(directory, "restore", format); refused != nil {
		return *refused
	}
	files, written, refused := environmentRestoreFiles(policy, tree, *directory, force, format)
	if refused != nil {
		return *refused
	}
	if store == nil {
		return RefuseWith(format, domain.FileUnwritable,
			"environment restore refused: this entry point has no environment write boundary")
	}
	if err := store.Restore(tree.Root(), files); err != nil {
		return RefuseWith(format, domain.FileUnwritable,
			"environment restore refused: "+err.Error())
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-restore\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(written), quoteList(written)))
	}
	return Clean("[environment-restore] restored declared targets\n")
}

// environmentRestoreFiles reads each declared target's backup. A target that
// exists already refuses unless force replaces it.
func environmentRestoreFiles(policy *environmentPolicy, tree Tree, directory string, force bool, format Format) ([]EnvironmentRestoreFile, []string, *Outcome) {
	files := make([]EnvironmentRestoreFile, 0, len(policy.examples))
	written := make([]string, 0, len(policy.examples))
	for _, example := range policy.examples {
		if !isRelativeFile(example.target) {
			return nil, nil, refusalOf(format, domain.PathEscapesRoot, "environment example leaves the repository root")
		}
		source := backupPath(directory, example.target)
		contents, refused := readEnvironmentFile(tree, source, "backup", format)
		if refused != nil {
			return nil, nil, refused
		}
		if tree.Exists(example.target) && !force {
			return nil, nil, refusalOf(format, domain.FileExists,
				"environment target `"+example.target+"` already exists; use --force")
		}
		files = append(files, EnvironmentRestoreFile{Path: example.target, Contents: contents, Replace: force})
		written = append(written, example.target)
	}
	return files, written, nil
}

// refusalOf is a refused outcome, by reference.
func refusalOf(format Format, code domain.ErrorCode, message string) *Outcome {
	refused := RefuseWith(format, code, message)
	return &refused
}

// environmentDirectoryRefusal refuses a missing --dir and one that leaves
// the repository root.
func environmentDirectoryRefusal(directory *string, command string, format Format) *Outcome {
	if directory == nil {
		return refusalOf(format, domain.ArgsIncomplete, "environment "+command+" requires --dir")
	}
	if leavesRootPattern(*directory) || strings.TrimSpace(*directory) == "" {
		return refusalOf(format, domain.PathEscapesRoot, "backup destination leaves the repository root")
	}
	return nil
}

// readEnvironmentFile reads one declared file, refusing one that is missing
// or unreadable.
func readEnvironmentFile(tree Tree, path, noun string, format Format) (string, *Outcome) {
	contents, readErr := tree.Read(path)
	switch {
	case readErr == nil:
		return contents, nil
	case readErr.Kind == ReadMissing:
		return "", refusalOf(format, domain.FileMissing, "environment "+noun+" `"+path+"` is missing")
	default:
		return "", refusalOf(format, domain.FileUnreadable, "environment "+noun+" `"+path+"` is unreadable")
	}
}

func quoteList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, domain.Quote(value))
	}
	return strings.Join(quoted, ",")
}
