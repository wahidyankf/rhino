package application

import (
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// gateInputTree is the narrow read boundary only gate input resolution
// holds: the Git index snapshot, the explicit range answers, the fallback
// ref resolution, the commit-message texts, and the hook message file. A
// tree with no Git capability answers the oracle's own default refusals
// rather than widening a boundary the caller never declared.
type gateInputTree interface {
	IndexedFiles() ([]string, error)
	IndexedRegularFiles() ([]string, error)
	ChangedFiles(base, head string) ([]string, error)
	ChangedRegularFiles(base, head string) ([]string, error)
	ResolveGitRef(reference string) (string, error)
	CommitMessages(base, head string) (string, error)
	HookMessageFile(path string) (string, *ReadError)
}

// prePushRecordFields is how many fields one Git pre-push update record holds.
const prePushRecordFields = 4

// gateInputsOf answers the boundary when the tree carries it, and the
// oracle's default refusals when it does not.
//
//nolint:ireturn // The result is the tree's own gate-input view when it has one, so it is an interface.
func gateInputsOf(tree Tree) gateInputTree {
	if inputs, ok := tree.(gateInputTree); ok {
		return inputs
	}
	return noGitTree{}
}

// noGitTree answers every Git-bound question the way the oracle's default
// trait methods do: the tree holds no such boundary.
type noGitTree struct{}

func (noGitTree) IndexedFiles() ([]string, error) {
	return nil, errNoIndexSnapshotBoundary
}

func (noGitTree) IndexedRegularFiles() ([]string, error) {
	return nil, errNoRegularIndexSnapshotBoundary
}

func (noGitTree) ChangedFiles(_, _ string) ([]string, error) {
	return nil, errThisTreeHasNoChanged
}

func (noGitTree) ChangedRegularFiles(_, _ string) ([]string, error) {
	return nil, errNoRegularRangeBoundary
}

func (noGitTree) ResolveGitRef(string) (string, error) {
	return "", errNoRefResolutionBoundary
}

func (noGitTree) CommitMessages(_, _ string) (string, error) {
	return "", errThisTreeHasNoCommit
}

func (noGitTree) HookMessageFile(_ string) (string, *ReadError) {
	return "", &ReadError{Kind: ReadUnreadable, Reason: "the Git hook message-file boundary is unavailable"}
}

// gateResolvedInput is one resolved typed input: a file list, a message, a
// commit range, or the repository state.
type gateResolvedInput struct {
	files   []string
	message string
	base    string
	head    string
	root    string
	kind    string
}

// gateResolveRefusal is why one input could not be resolved, in the closed
// vocabulary the run reports.
type gateResolveRefusal struct {
	code   repository.ErrorCode
	reason string
}

func gateRefuse(code repository.ErrorCode, reason string) *gateResolveRefusal {
	return &gateResolveRefusal{code: code, reason: reason}
}

// resolveGateInputs resolves every bound input for one gate on one surface.
// A deleted push range is not a failure: it skips the gate, because there
// is no head to inspect. Anything else unresolvable is a refusal.
func resolveGateInputs(gate config.Gate, binds map[string]config.GateBinding, request *GateRequest, tree Tree, stdin *string) (map[string]gateResolvedInput, *gateResolveRefusal, bool) {
	inputs := gateInputsOf(tree)
	resolved := make(map[string]gateResolvedInput, len(binds))
	names := make([]string, 0, len(binds))
	for name := range binds {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		binding := binds[name]
		kind := ""
		if input, ok := gate.Inputs[name]; ok {
			kind = input.Kind
		}
		value, refusal, skipped := resolveGateInput(kind, binding, request, tree, inputs, stdin)
		if skipped {
			return nil, nil, true
		}
		if refusal != nil {
			return nil, refusal, false
		}
		resolved[name] = value
	}
	return resolved, nil, false
}

// resolveGateInput resolves one bound input. An unknown kind/source pair is
// an invalid typed binding: the declaration names a combination the
// vocabulary never allows, and dispatch must refuse it rather than guess.
func resolveGateInput(kind string, binding config.GateBinding, request *GateRequest, tree Tree, inputs gateInputTree, stdin *string) (gateResolvedInput, *gateResolveRefusal, bool) {
	resolution := &gateInputResolution{binding: binding, request: request, tree: tree, inputs: inputs, stdin: stdin}
	resolvers := map[[2]string]func() (gateResolvedInput, *gateResolveRefusal, bool){
		{config.InputFiles, config.SourceCheckout}:                resolution.checkoutFiles,
		{config.InputFiles, config.SourceExplicitRange}:           resolution.explicitFiles,
		{config.InputFiles, config.SourceGitIndex}:                resolution.indexedFiles,
		{config.InputRegularFiles, config.SourceGitIndex}:         resolution.indexedRegularFiles,
		{config.InputRegularFiles, config.SourceExplicitRange}:    resolution.explicitRegularFiles,
		{config.InputRepositoryState, config.SourceCheckout}:      resolution.repositoryState,
		{config.InputCommitMessage, config.SourceHookMessageFile}: resolution.hookMessage,
		{config.InputCommitMessage, config.SourceExplicitRange}:   resolution.explicitMessages,
		{config.InputCommitRange, config.SourceExplicitRange}:     resolution.explicitCommitRange,
		{config.InputCommitRange, config.SourcePushUpdates}:       resolution.pushUpdates,
	}
	resolve, found := resolvers[[2]string{kind, binding.Source}]
	if !found {
		return gateResolvedInput{}, gateRefuse(repository.ConfigUnusable, "has an invalid typed input binding"), false
	}
	return resolve()
}

// gateInputResolution carries what resolving one typed input may read.
type gateInputResolution struct {
	binding config.GateBinding
	request *GateRequest
	tree    Tree
	inputs  gateInputTree
	stdin   *string
}

// checkoutFiles resolves every file in the checkout.
func (r *gateInputResolution) checkoutFiles() (gateResolvedInput, *gateResolveRefusal, bool) {
	return gateResolvedInput{files: r.tree.Files(), kind: config.InputFiles}, nil, false
}

// repositoryState resolves the repository root.
func (r *gateInputResolution) repositoryState() (gateResolvedInput, *gateResolveRefusal, bool) {
	return gateResolvedInput{root: r.tree.Root(), kind: "state"}, nil, false
}

// explicitRange reads --base and --head, both required and both commit IDs.
func (r *gateInputResolution) explicitRange(what string) (string, string, *gateResolveRefusal) {
	if r.request.Base == nil || r.request.Head == nil {
		return "", "", gateRefuse(repository.ArgsIncomplete, "requires both `--base` and `--head` for an explicit "+what)
	}
	base, head := *r.request.Base, *r.request.Head
	if !isCommit(base) || !isCommit(head) {
		return "", "", gateRefuse(repository.ArgsUnrecognized, "requires hexadecimal commit IDs for `--base` and `--head`")
	}
	return base, head, nil
}

// rangeFiles resolves the files an explicit range changed.
func (r *gateInputResolution) rangeFiles(what, failure string, read func(base, head string) ([]string, error)) (gateResolvedInput, *gateResolveRefusal, bool) {
	base, head, refusal := r.explicitRange(what)
	if refusal != nil {
		return gateResolvedInput{}, refusal, false
	}
	paths, err := read(base, head)
	if err != nil {
		return gateResolvedInput{}, gateRefuse(repository.RepositoryUnusable, failure+err.Error()), false
	}
	return gateResolvedInput{files: paths, kind: config.InputFiles}, nil, false
}

// explicitFiles resolves the files an explicit range changed.
func (r *gateInputResolution) explicitFiles() (gateResolvedInput, *gateResolveRefusal, bool) {
	return r.rangeFiles("file range", "cannot read changed files for the explicit range: ", r.inputs.ChangedFiles)
}

// explicitRegularFiles resolves the regular files an explicit range changed.
func (r *gateInputResolution) explicitRegularFiles() (gateResolvedInput, *gateResolveRefusal, bool) {
	return r.rangeFiles("regular-file range", "cannot read regular files for the explicit range: ", r.inputs.ChangedRegularFiles)
}

// indexFiles resolves files from the Git index.
func (r *gateInputResolution) indexFiles(failure string, read func() ([]string, error)) (gateResolvedInput, *gateResolveRefusal, bool) {
	paths, err := read()
	if err != nil {
		return gateResolvedInput{}, gateRefuse(repository.RepositoryUnusable, failure+err.Error()), false
	}
	return gateResolvedInput{files: paths, kind: config.InputFiles}, nil, false
}

// indexedFiles resolves every file the Git index holds.
func (r *gateInputResolution) indexedFiles() (gateResolvedInput, *gateResolveRefusal, bool) {
	return r.indexFiles("cannot resolve the Git index: ", r.inputs.IndexedFiles)
}

// indexedRegularFiles resolves the regular files the Git index holds.
func (r *gateInputResolution) indexedRegularFiles() (gateResolvedInput, *gateResolveRefusal, bool) {
	return r.indexFiles("cannot resolve regular files from the Git index: ", r.inputs.IndexedRegularFiles)
}

// hookMessage resolves the commit message from the hook's message file.
func (r *gateInputResolution) hookMessage() (gateResolvedInput, *gateResolveRefusal, bool) {
	if r.request.MessageFile == nil {
		return gateResolvedInput{}, gateRefuse(repository.ArgsIncomplete, "requires `--message-file` for a commit-message input"), false
	}
	path := *r.request.MessageFile
	message, readErr := r.inputs.HookMessageFile(path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			return gateResolvedInput{}, gateRefuse(repository.FileMissing, "message file `"+path+"` does not exist"), false
		case ReadNotText:
			return gateResolvedInput{}, gateRefuse(repository.FileUnreadable, "message file `"+path+"` is not text"), false
		default:
			return gateResolveInputFallback(readErr, path)
		}
	}
	return gateResolvedInput{message: message, kind: inputMessage}, nil, false
}

// explicitMessages resolves the commit messages of an explicit range.
func (r *gateInputResolution) explicitMessages() (gateResolvedInput, *gateResolveRefusal, bool) {
	base, head, refusal := r.explicitRange("commit range")
	if refusal != nil {
		return gateResolvedInput{}, refusal, false
	}
	messages, err := r.inputs.CommitMessages(base, head)
	if err != nil {
		return gateResolvedInput{}, gateRefuse(repository.RepositoryUnusable, "cannot read commit messages for the explicit range: "+err.Error()), false
	}
	return gateResolvedInput{message: messages, kind: inputMessage}, nil, false
}

// explicitCommitRange resolves an explicit commit range.
func (r *gateInputResolution) explicitCommitRange() (gateResolvedInput, *gateResolveRefusal, bool) {
	base, head, refusal := r.explicitRange("commit range")
	if refusal != nil {
		return gateResolvedInput{}, refusal, false
	}
	return gateResolvedInput{base: base, head: head, kind: inputRange}, nil, false
}

// pushUpdates resolves the range one pre-push update record names. A deleted
// ref resolves to nothing to check, and a new ref ranges from its fallback.
func (r *gateInputResolution) pushUpdates() (gateResolvedInput, *gateResolveRefusal, bool) {
	if !r.request.PushUpdatesStdin {
		return gateResolvedInput{}, gateRefuse(repository.ArgsIncomplete, "requires `--push-updates-stdin` for a push-update range"), false
	}
	text := ""
	if r.stdin != nil {
		text = *r.stdin
	}
	parsed, reason := parsePushRange(text, r.binding.Fallback)
	if reason != "" {
		return gateResolvedInput{}, gateRefuse(repository.InputUnreadable, reason), false
	}
	if parsed.deleted {
		return gateResolvedInput{}, nil, true
	}
	base := parsed.base
	if parsed.newRef {
		resolved, err := r.inputs.ResolveGitRef(parsed.fallback)
		if err != nil {
			return gateResolvedInput{}, gateRefuse(repository.RepositoryUnusable, "cannot resolve push fallback `"+parsed.fallback+"`: "+err.Error()), false
		}
		base = resolved
	}
	return gateResolvedInput{base: base, head: parsed.head, kind: inputRange}, nil, false
}

// gateResolveInputFallback maps the hook-file read fault that is neither
// missing nor non-text to its unreadable refusal.
func gateResolveInputFallback(readErr *ReadError, path string) (gateResolvedInput, *gateResolveRefusal, bool) {
	return gateResolvedInput{}, gateRefuse(repository.FileUnreadable, "message file `"+path+"` cannot be read: "+readErr.Reason), false
}

// projectGateCommand projects the executable argv and environment from the
// resolved inputs. A literal travels untouched; a typed item expands one
// value for single and every value for repeat.
func projectGateCommand(executable string, args []config.GateArg, environment map[string]config.GateEnv, inputs map[string]gateResolvedInput) ([]string, map[string]string, string) {
	argv := []string{executable}
	for _, argument := range args {
		values, reason := projectArgument(argument, inputs)
		if reason != "" {
			return nil, nil, reason
		}
		argv = append(argv, values...)
	}
	projected := make(map[string]string, len(environment))
	for _, name := range slices.Sorted(maps.Keys(environment)) {
		entry := environment[name]
		values, reason := referencedValues(inputs, entry.Input)
		if reason != "" {
			return nil, nil, reason
		}
		if len(values) != 1 {
			return nil, nil, "`" + entry.Input + "` cannot project a sequence into environment variable `" + name + "`"
		}
		projected[name] = values[0]
	}
	return argv, projected, ""
}

// projectArgument projects one argv item: a literal as itself, an input as
// its one value or its every value.
func projectArgument(argument config.GateArg, inputs map[string]gateResolvedInput) ([]string, string) {
	literal, input := gateArgShape(argument)
	if literal {
		return []string{argument.Literal}, ""
	}
	if !input {
		return nil, "has an invalid argv item after validation"
	}
	values, reason := referencedValues(inputs, argument.Input)
	if reason != "" {
		return nil, reason
	}
	if argument.Expand == "single" && len(values) != 1 {
		return nil, "`" + argument.Input + "` is not one value for `expand: single`"
	}
	return values, ""
}

// gateArgShape reports whether an argv item is a plain literal, or an input
// reference with a known expansion.
func gateArgShape(argument config.GateArg) (bool, bool) {
	literal := argument.HasLiteral && !argument.HasInput && argument.Expand == ""
	input := !argument.HasLiteral && argument.HasInput && (argument.Expand == "single" || argument.Expand == "repeat")
	return literal, input
}

// referencedValues reads one `input.field` reference from the resolved
// inputs: repository root, file paths, commit-message text, or a range side.
func referencedValues(inputs map[string]gateResolvedInput, reference string) ([]string, string) {
	name, field, ok := strings.Cut(reference, ".")
	if !ok {
		return nil, "`" + reference + "` is not an input field reference"
	}
	input, ok := inputs[name]
	if !ok {
		return nil, "`" + reference + "` was not resolved for this surface"
	}
	fields := map[string]map[string][]string{
		config.InputFiles: {keyPaths: append([]string(nil), input.files...)},
		inputMessage:      {keyText: {input.message}},
		inputRange:        {"base": {input.base}, "head": {input.head}},
		"state":           {keyRoot: {input.root}},
	}
	if values, found := fields[input.kind][field]; found {
		return values, ""
	}
	return nil, "`" + reference + "` is not available on its resolved input"
}

// isCommit reports whether value is a hexadecimal commit ID: 7 to 64
// hexadecimal characters, the range Git accepts for an unambiguous object.
func isCommit(value string) bool {
	if len(value) < 7 || len(value) > 64 {
		return false
	}
	for i := range len(value) {
		character := value[i]
		if character >= '0' && character <= '9' || character >= 'a' && character <= 'f' || character >= 'A' && character <= 'F' {
			continue
		}
		return false
	}
	return true
}

// isZero reports whether value is a non-empty all-zero object ID: the push
// record marker for a created or deleted ref.
func isZero(value string) bool {
	return value != "" && strings.Trim(value, "0") == ""
}

// pushRange is one parsed pre-push update record.
type pushRange struct {
	base     string
	head     string
	fallback string
	newRef   bool
	deleted  bool
}

// parsePushRange parses the single pre-push update record. A normal update
// carries both sides; a new ref resolves its base through the declared
// fallback; a deleted ref skips the range gate.
func parsePushRange(stdin string, fallback *string) (pushRange, string) {
	records := pushRecords(stdin)
	if len(records) == 0 {
		return pushRange{}, "received no pre-push update record"
	}
	if len(records) > 1 {
		return pushRange{}, "received multiple pre-push update records; select one declared ref first"
	}
	// A record is: local ref, local object, remote ref, remote object.
	fields := strings.Fields(records[0])
	if len(fields) != prePushRecordFields {
		return pushRange{}, "received an invalid pre-push update record"
	}
	local, remote := fields[1], fields[3]
	switch {
	case isZero(local):
		return pushRange{deleted: true}, ""
	case !isCommit(local):
		return pushRange{}, "received a push update without a hexadecimal local commit ID"
	case isZero(remote):
		if fallback == nil {
			return pushRange{}, "received a new push ref without a declared fallback ref"
		}
		return pushRange{head: local, fallback: *fallback, newRef: true}, ""
	case !isCommit(remote):
		return pushRange{}, "received a push update without a hexadecimal remote commit ID"
	}
	return pushRange{base: remote, head: local}, ""
}

// pushRecords splits the update records the way the oracle's `lines` does:
// a final newline terminates the record without opening a second one,
// while any other blank line is a second record. An input of only `"\n"`
// is one empty record, not no record.
func pushRecords(stdin string) []string {
	if stdin == "" {
		return nil
	}
	split := strings.Split(strings.TrimSuffix(stdin, "\n"), "\n")
	records := make([]string, 0, len(split))
	for _, line := range split {
		records = append(records, strings.TrimSuffix(line, "\r"))
	}
	return records
}
