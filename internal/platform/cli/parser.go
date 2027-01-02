package cli

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Accepts names one flag a leaf may take.
type Accepts int

// The flags a leaf may accept, one per command-line option.
const (
	AcceptFile Accepts = iota
	AcceptDirectory
	AcceptBackupDirectory
	AcceptApply
	AcceptForce
	AcceptSurface
	AcceptMessageFile
	AcceptPushUpdatesStdin
	AcceptRange
	AcceptJSON
	AcceptEntry
	AcceptOverwrite
	AcceptRules
	AcceptGateEntry
	AcceptExample
	AcceptLocal
)

// Leaf is one command path plus its output category and flags.
type Leaf struct {
	Path     []string
	Category string
	Accepts  []Accepts
	Summary  string
}

// Leaves returns the closed command table. Adding is free; moving is not.
func Leaves() []Leaf {
	return []Leaf{
		{Path: []string{repository.ValidatorRepoConfig, repository.VerbValidate}, Category: repository.ValidatorRepoConfig, Accepts: []Accepts{}, Summary: "Check that repo-config.yml is complete and usable."},
		{Path: []string{repository.CommandGate, "run"}, Category: repository.CommandGate, Accepts: []Accepts{AcceptSurface, AcceptMessageFile, AcceptPushUpdatesStdin, AcceptRange, AcceptGateEntry}, Summary: "Run the gates the declared surface selects, in declaration order."},
		{Path: []string{repository.CommandGate, "list"}, Category: "gate-list", Accepts: []Accepts{}, Summary: "List the declared v0.4 lifecycle gates for each closed surface."},
		{Path: []string{repository.CommandGate, repository.VerbValidate}, Category: "gate-validate", Accepts: []Accepts{}, Summary: "Validate v0.4 lifecycle membership and pull-request composition."},
		{Path: []string{"behaviour", "coverage", repository.VerbValidate}, Category: "behaviour-coverage", Accepts: []Accepts{AcceptRules}, Summary: "Check that every corpus scenario is bound to a unit test and bound or exempt at the integration and e2e levels."},
		{Path: []string{repository.CommandGate, "wiring", repository.VerbValidate}, Category: "gate-wiring", Accepts: []Accepts{}, Summary: "Check that hook files, workflow files, and the declared registry agree on surfaces and local entries."},
		{Path: []string{repository.GroupGovernance, repository.ValidatorVendor, repository.VerbValidate}, Category: repository.ValidatorVendor, Accepts: []Accepts{}, Summary: "Check declared roots for declared vendor terms and exact exceptions."},
		{Path: []string{repository.GroupGovernance, repository.ValidatorLayers, repository.VerbValidate}, Category: repository.ValidatorLayers, Accepts: []Accepts{}, Summary: "Check the declared governance layer and category structure."},
		{Path: []string{repository.GroupGovernance, repository.ValidatorTraceability, repository.VerbValidate}, Category: repository.ValidatorTraceability, Accepts: []Accepts{}, Summary: "Check declared artifacts and their declared local links."},
		{Path: []string{repository.GroupGovernance, repository.ValidatorQualityGates, repository.VerbValidate}, Category: repository.ValidatorQualityGates, Accepts: []Accepts{}, Summary: "Check the declared quality-gate layout, headings, verdicts, and cycle ceiling."},
		{Path: []string{repository.GroupGovernance, repository.ValidatorWordBudget, repository.VerbValidate}, Category: repository.ValidatorWordBudget, Accepts: []Accepts{}, Summary: "Check every declared surface against its declared word budget."},
		{Path: []string{repository.GroupGovernance, repository.ValidatorDirectoryMap, repository.VerbValidate}, Category: repository.ValidatorDirectoryMap, Accepts: []Accepts{AcceptDirectory}, Summary: "Check that every mapped tree's READMEs list their siblings."},
		{Path: []string{"context", "list"}, Category: repository.CommandContextList, Accepts: []Accepts{AcceptExample}, Summary: "List the machine-local agent context that applies to this machine, from the declared local file."},
		{Path: []string{"harness", "adapters", repository.VerbValidate}, Category: "harness-adapters-validate", Accepts: []Accepts{}, Summary: "Validate canonical harness adapters without writing them."},
		{Path: []string{"harness", "adapters", "generate"}, Category: "harness-adapters-generate", Accepts: []Accepts{AcceptLocal}, Summary: "Generate canonical harness adapters in one declared transaction."},
		{Path: []string{repository.CommandEnv, "backup"}, Category: "environment-backup", Accepts: []Accepts{AcceptBackupDirectory}, Summary: "Copy declared environment targets into an explicit backup destination."},
		{Path: []string{repository.CommandEnv, repository.VerbValidate}, Category: "environment-validate", Accepts: []Accepts{}, Summary: "Validate declared environment policy without reporting values."},
		{Path: []string{repository.CommandEnv, "init"}, Category: "environment-init", Accepts: []Accepts{AcceptApply}, Summary: "Initialize declared environment targets only with explicit authorization."},
		{Path: []string{repository.CommandEnv, "restore"}, Category: "environment-restore", Accepts: []Accepts{AcceptBackupDirectory, AcceptForce}, Summary: "Restore declared environment targets from an explicit backup directory."},
		{Path: []string{repository.CommandEnv, "pull"}, Category: "environment-pull", Accepts: []Accepts{AcceptEntry, AcceptForce}, Summary: "Write declared vault-held files from an unlocked vault session."},
		{Path: []string{repository.CommandEnv, "push"}, Category: "environment-push", Accepts: []Accepts{AcceptEntry, AcceptOverwrite}, Summary: "Seed or overwrite declared vault items from local files, by name."},
		{Path: []string{repository.CommandEnv, "diff"}, Category: "environment-diff", Accepts: []Accepts{AcceptEntry}, Summary: "Compare declared vault items with local files, reporting names only."},
		{Path: []string{"toolchain", repository.VerbValidate}, Category: "toolchain-validate", Accepts: []Accepts{}, Summary: "Probe declared toolchains without installing or reporting their output."},
		{Path: []string{"toolchain", "provision"}, Category: "toolchain-provision", Accepts: []Accepts{AcceptApply}, Summary: "Provision declared toolchains only with explicit authorization."},
		{Path: []string{"md", repository.ValidatorFrontmatter, repository.VerbValidate}, Category: repository.ValidatorFrontmatter, Accepts: []Accepts{}, Summary: "Check every declared surface's front matter against its declared schema."},
		{Path: []string{"md", repository.ValidatorHeadingHierarchy, repository.VerbValidate}, Category: repository.ValidatorHeadingHierarchy, Accepts: []Accepts{}, Summary: "Check every declared surface's heading structure."},
		{Path: []string{repository.ValidatorMetadata, repository.VerbValidate}, Category: repository.ValidatorMetadata, Accepts: []Accepts{}, Summary: "Check every declared surface against its path-selected metadata schema."},
		{Path: []string{"md", repository.ValidatorInternalLink, repository.VerbValidate}, Category: repository.ValidatorInternalLink, Accepts: []Accepts{}, Summary: "Check that every local Markdown link resolves inside the repository."},
		{Path: []string{"md", repository.ValidatorMermaid, repository.VerbValidate}, Category: repository.ValidatorMermaid, Accepts: []Accepts{AcceptFile}, Summary: "Check Mermaid diagrams for label length and colour contrast."},
		{Path: []string{"md", repository.ValidatorNaming, repository.VerbValidate}, Category: repository.ValidatorNaming, Accepts: []Accepts{}, Summary: "Check every declared surface's filenames against its declared style."},
		{Path: []string{"md", repository.ValidatorReadmeIndex, repository.VerbValidate}, Category: repository.ValidatorReadmeIndex, Accepts: []Accepts{}, Summary: "Check that every directory in a declared tree carries a README."},
		{Path: []string{"convention", repository.ValidatorEmoji, repository.VerbValidate}, Category: repository.ValidatorEmoji, Accepts: []Accepts{}, Summary: "Check that no declared file carries an emoji code point."},
		{Path: []string{"convention", repository.ValidatorLicense, repository.VerbValidate}, Category: repository.ValidatorLicense, Accepts: []Accepts{}, Summary: "Check configured license paths, identifiers, and digests."},
		{Path: []string{repository.CommandVersion}, Category: repository.CommandVersion, Accepts: []Accepts{AcceptJSON}, Summary: "Report this build's release identity."},
	}
}

// Invocation is one runnable request.
type Invocation struct {
	Category         string
	Root             *string
	Format           Format
	Files            []string
	Directory        *string
	BackupDirectory  *string
	Surface          *string
	MessageFile      *string
	PushUpdatesStdin bool
	Base             *string
	Head             *string
	Apply            bool
	Force            bool
	Entries          []string
	Overwrite        bool
	Rules            *string
	Example          bool
	LocalOnly        bool
}

// Help is a usage answer.
type Help struct{ Text string }

// Parsed is either a run or help.
type Parsed struct {
	Run  *Invocation
	Help *Help
}

// RefusalError is why an invocation cannot run.
type RefusalError struct {
	Code    repository.ErrorCode
	Message string
	Format  Format
}

func (r *RefusalError) Error() string { return "rhino: " + r.Message }

func partialFormat(output *string, jsonFlag bool) Format {
	if jsonFlag || (output != nil && *output == "json") {
		return JSON
	}
	return Text
}

// Parse implements the command line. Flags may appear before or after the
// command path; an unknown flag, command, or flag-for-leaf refuses with 2.
func Parse(args []string) (Parsed, *RefusalError) {
	var flags parsedFlags
	if refusal := flags.read(args); refusal != nil {
		return Parsed{}, refusal
	}
	path := flags.commandPath()
	if flags.wantsHelp {
		return flags.help(path)
	}
	leaves := Leaves()
	index := slices.IndexFunc(leaves, func(leaf Leaf) bool { return equalPath(leaf.Path, path) })
	if index < 0 {
		return Parsed{}, &RefusalError{Code: repository.ArgsUnrecognized, Message: unrecognized(path), Format: flags.seen()}
	}
	leaf := &leaves[index]
	resolved, refusal := flags.resolvedFormat()
	if refusal != nil {
		return Parsed{}, refusal
	}
	for _, check := range []func(*Leaf, Format) *RefusalError{
		flags.refuseUnaccepted, flags.refuseEscapes, flags.refuseConflicts, flags.refuseGateSurface,
	} {
		if refusal := check(leaf, resolved); refusal != nil {
			return Parsed{}, refusal
		}
	}
	effective := resolved
	if flags.jsonFlag {
		effective = JSON
	}
	return Parsed{Run: &Invocation{
		Category: leaf.Category, Root: flags.root, Format: effective, Files: flags.files,
		Directory: flags.directory, BackupDirectory: flags.backupDir, Surface: flags.surface,
		MessageFile: flags.messageFile, PushUpdatesStdin: flags.pushStdin,
		Base: flags.base, Head: flags.head, Apply: flags.apply, Force: flags.force,
		Entries: flags.entries, Overwrite: flags.overwrite, Rules: flags.rules, Example: flags.example,
		LocalOnly: flags.localOnly,
	}}, nil
}

// commandPath is the command the arguments name: `help` as the first
// segment asks for help on the rest, and `--version` without help names the
// version command.
func (flags *parsedFlags) commandPath() []string {
	path := flags.path
	if len(path) > 0 && path[0] == "help" {
		path = path[1:]
		flags.wantsHelp = true
	}
	if flags.wantsVersion && !flags.wantsHelp {
		path = []string{repository.CommandVersion}
	}
	return path
}

// help is the help for a command path, refused when no command has it.
func (flags *parsedFlags) help(path []string) (Parsed, *RefusalError) {
	text, ok := HelpFor(path)
	if !ok {
		return Parsed{}, &RefusalError{Code: repository.ArgsUnrecognized, Message: unrecognized(path), Format: flags.seen()}
	}
	return Parsed{Help: &Help{Text: text}}, nil
}

// The flags that select paths, named in more than one check.
const (
	flagDirectory = "--directory"
	flagEntry     = "--entry"
	flagFile      = "--file"
)

// parsedFlags holds what the arguments said, before any of it is checked
// against the command they select.
type parsedFlags struct {
	path                                                                        []string
	wantsHelp, wantsVersion, presentation                                       bool
	root, format, directory, backupDir, surface, messageFile, base, head, rules *string
	files, entries                                                              []string
	pushStdin, apply, force, overwrite, jsonFlag, example, localOnly            bool
}

// seen is the format the arguments read so far ask for, which a refusal
// during parsing is written in.
func (flags *parsedFlags) seen() Format {
	return partialFormat(flags.format, flags.jsonFlag)
}

// switches maps each flag that takes no value to what it sets.
func (flags *parsedFlags) switches() map[string]*bool {
	return map[string]*bool{
		"--help": &flags.wantsHelp, "-h": &flags.wantsHelp,
		"--version": &flags.wantsVersion, "-V": &flags.wantsVersion,
		"--push-updates-stdin": &flags.pushStdin, "--apply": &flags.apply, "--force": &flags.force,
		"--overwrite": &flags.overwrite, "--example": &flags.example, "--local": &flags.localOnly,
		"--json": &flags.jsonFlag,
		// Presentation only: accepted everywhere and changing nothing.
		"--quiet": &flags.presentation, "--verbose": &flags.presentation, "--no-color": &flags.presentation,
	}
}

// values maps each flag that takes one value to where it is held.
func (flags *parsedFlags) values() map[string]**string {
	return map[string]**string{
		"--root": &flags.root, "--output": &flags.format, flagDirectory: &flags.directory,
		"--dir": &flags.backupDir, "--surface": &flags.surface, "--message-file": &flags.messageFile,
		"--base": &flags.base, "--head": &flags.head, "--rules": &flags.rules,
	}
}

// read reads the arguments in order. Everything after `--` is a path
// segment, and an unknown option is refused.
func (flags *parsedFlags) read(args []string) *RefusalError {
	switches, values := flags.switches(), flags.values()
	repeated := map[string]*[]string{flagEntry: &flags.entries, flagFile: &flags.files}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			flags.path = append(flags.path, args[index+1:]...)
			return nil
		}
		if held, found := switches[arg]; found {
			*held = true
			continue
		}
		held, single := values[arg]
		list, repeatable := repeated[arg]
		switch {
		case single:
			value, refusal := flags.valueAfter(args, index, arg)
			if refusal != nil {
				return refusal
			}
			index++
			*held = &value
		case repeatable:
			value, refusal := flags.valueAfter(args, index, arg)
			if refusal != nil {
				return refusal
			}
			index++
			*list = append(*list, value)
		case strings.HasPrefix(arg, "-"):
			return &RefusalError{Code: repository.ArgsUnrecognized, Message: "unrecognized option `" + arg + "`", Format: flags.seen()}
		default:
			flags.path = append(flags.path, arg)
		}
	}
	return nil
}

// valueAfter reads the value that follows the flag at index.
func (flags *parsedFlags) valueAfter(args []string, index int, arg string) (string, *RefusalError) {
	if index+1 >= len(args) {
		return "", &RefusalError{Code: repository.ArgsIncomplete, Message: "`" + arg + "` needs a value", Format: flags.seen()}
	}
	return args[index+1], nil
}

// resolvedFormat is the format `--output` names, text when it names none.
func (flags *parsedFlags) resolvedFormat() (Format, *RefusalError) {
	if flags.format == nil {
		return Text, nil
	}
	switch *flags.format {
	case repository.FormatNameText:
		return Text, nil
	case "json":
		return JSON, nil
	}
	return Text, &RefusalError{
		Code:    repository.ArgsUnrecognized,
		Message: "`--output " + *flags.format + "` is not a format this build writes; expected `text` or `json`",
		Format:  partialFormat(nil, flags.jsonFlag),
	}
}

// refuseUnaccepted refuses a flag the selected command does not accept.
func (flags *parsedFlags) refuseUnaccepted(leaf *Leaf, resolved Format) *RefusalError {
	accepted := make(map[Accepts]bool)
	for _, flag := range leaf.Accepts {
		accepted[flag] = true
	}
	checks := []struct {
		given bool
		flag  Accepts
		name  string
	}{
		{len(flags.files) > 0, AcceptFile, flagFile},
		{flags.directory != nil, AcceptDirectory, flagDirectory},
		{flags.backupDir != nil, AcceptBackupDirectory, "--dir"},
		{flags.surface != nil, AcceptSurface, "--surface"},
		{flags.messageFile != nil, AcceptMessageFile, "--message-file"},
		{flags.pushStdin, AcceptPushUpdatesStdin, "--push-updates-stdin"},
		{flags.base != nil || flags.head != nil, AcceptRange, "--base/--head"},
		{flags.jsonFlag, AcceptJSON, "--json"},
		{flags.apply, AcceptApply, "--apply"},
		{flags.force, AcceptForce, "--force"},
		// `gate run` takes gate identifiers under its own flag, so the vault
		// entry check applies only to a leaf that does not accept them.
		{len(flags.entries) > 0 && !accepted[AcceptGateEntry], AcceptEntry, flagEntry},
		{flags.overwrite, AcceptOverwrite, "--overwrite"},
		{flags.rules != nil, AcceptRules, "--rules"},
		{flags.example, AcceptExample, "--example"},
		{flags.localOnly, AcceptLocal, "--local"},
	}
	for _, check := range checks {
		if check.given && !accepted[check.flag] {
			return &RefusalError{
				Code:    repository.ArgsUnrecognized,
				Message: "`" + check.name + "` is not accepted by `" + strings.Join(leaf.Path, " ") + "`",
				Format:  resolved,
			}
		}
	}
	return nil
}

// refuseEscapes refuses a selected path that is not repository-relative.
// Standard input, `--file -`, is not a path.
func (flags *parsedFlags) refuseEscapes(_ *Leaf, resolved Format) *RefusalError {
	type selection struct{ flag, value string }
	var selections []selection
	if flags.directory != nil {
		selections = append(selections, selection{flagDirectory, *flags.directory})
	}
	for _, selected := range flags.files {
		if selected != "-" {
			selections = append(selections, selection{flagFile, selected})
		}
	}
	for _, selected := range flags.entries {
		selections = append(selections, selection{flagEntry, selected})
	}
	for _, selected := range selections {
		if reason := notRepositoryRelative(selected.value); reason != "" {
			return &RefusalError{
				Code:    repository.PathEscapesRoot,
				Message: "`" + selected.flag + " " + selected.value + "` " + reason, Format: resolved,
			}
		}
	}
	return nil
}

// refuseConflicts refuses flags that contradict each other.
func (flags *parsedFlags) refuseConflicts(_ *Leaf, resolved Format) *RefusalError {
	if flags.jsonFlag && flags.format != nil && resolved == Text {
		return &RefusalError{
			Code:    repository.ArgsIncomplete,
			Message: "`--json` and `--output text` ask for different things", Format: resolved,
		}
	}
	if (flags.base != nil) != (flags.head != nil) {
		return &RefusalError{
			Code:    repository.ArgsIncomplete,
			Message: "`--base` and `--head` must be supplied together", Format: resolved,
		}
	}
	return nil
}

// refuseGateSurface refuses a gate input flag given for a surface other than
// the one that reads it.
func (flags *parsedFlags) refuseGateSurface(leaf *Leaf, resolved Format) *RefusalError {
	if leaf.Category != repository.CommandGate {
		return nil
	}
	selected := ""
	if flags.surface != nil {
		selected = *flags.surface
	}
	rules := []struct {
		given   bool
		surface string
		message string
	}{
		{flags.messageFile != nil, repository.SurfaceCommitMsg, "`--message-file` is accepted only with `--surface commit-msg`"},
		{flags.pushStdin, repository.SurfacePrePush, "`--push-updates-stdin` is accepted only with `--surface pre-push`"},
		{flags.base != nil, repository.SurfacePullRequest, "`--base` and `--head` are accepted only with `--surface pull-request`"},
	}
	for _, rule := range rules {
		if rule.given && selected != rule.surface {
			return &RefusalError{Code: repository.ArgsIncomplete, Message: rule.message, Format: resolved}
		}
	}
	return nil
}

func equalPath(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func unrecognized(segments []string) string {
	if len(segments) == 0 {
		return "no command given; try `rhino --help`"
	}
	return "unrecognized command `" + strings.Join(segments, " ") + "`"
}

// acceptHelpTexts is the help line for each flag a command accepts.
func acceptHelpTexts() map[Accepts]string {
	//nolint:exhaustive // The help lists only the flags in its order, and --rules is not one of them.
	return map[Accepts]string{
		AcceptFile:             "  --file <path>          Inspect these paths instead of the declared surface.\n                         Repeatable; `-` reads standard input.\n",
		AcceptDirectory:        "  --directory <path>     Inspect this directory instead of the declared trees.\n",
		AcceptBackupDirectory:  "  --dir <path>           Explicit repository-relative backup destination.\n",
		AcceptApply:            "  --apply                Authorize this declared mutation.\n",
		AcceptForce:            "  --force                Replace an existing target. Environment restore plans a backup first.\n",
		AcceptEntry:            "  --entry <path>         Narrow the run to one declared entry. Repeatable.\n",
		AcceptGateEntry:        "  --entry <id>           Run only this declared gate on the surface, in declaration\n                         order. Repeatable; an id the surface does not declare is refused.\n",
		AcceptOverwrite:        "  --overwrite            Replace a differing vault value. Only a file entry keeps\n                         its previous generation.\n",
		AcceptSurface:          "  --surface <name>       Which closed lifecycle surface is dispatching.\n",
		AcceptMessageFile:      "  --message-file <path>  Exact commit-msg hook path, read only for that surface.\n",
		AcceptPushUpdatesStdin: "  --push-updates-stdin   Read Git pre-push update records from standard input.\n",
		AcceptRange:            "  --base <sha> --head <sha>\n                         Explicit immutable pull-request range.\n",
		AcceptExample:          "  --example              Read the tracked example, context.example, instead of the local file.\n                         A missing example is refused.\n",
		AcceptJSON:             "  --json                 Shorthand for --output json.\n",
		AcceptLocal:            "  --local                Write only the machine-local adapter families. Needs harness.machine-local.\n",
	}
}

// HelpFor builds usage for a path prefix.
func HelpFor(segments []string) (string, bool) {
	var matching []*Leaf
	leaves := Leaves()
	for i := range leaves {
		if hasPrefix(leaves[i].Path, segments) {
			matching = append(matching, &leaves[i])
		}
	}
	if len(matching) == 0 {
		return "", false
	}
	var out strings.Builder
	if len(segments) == 0 {
		out.WriteString("rhino -- Repository Hygiene & INtegration Orchestrator\n\n")
		out.WriteString("Every value it enforces is declared in the repository's repo-config.yml.\n\n")
	} else {
		out.WriteString("rhino " + strings.Join(segments, " ") + "\n\n")
	}
	out.WriteString("Commands:\n")
	for _, leaf := range matching {
		fmt.Fprintf(&out, "  rhino %-38s%s\n", strings.Join(leaf.Path, " "), leaf.Summary)
	}
	out.WriteString("\nOptions:\n")
	out.WriteString("  --root <path>          The repository to inspect. Defaults to the working directory.\n")
	out.WriteString("  --output <text|json>   How to render the result. Defaults to text.\n")
	out.WriteString("  -h, --help             Show this help and exit.\n")
	out.WriteString("  -V, --version          Show the release identity and exit.\n")
	out.WriteString("  --quiet, --verbose, --no-color\n")
	out.WriteString("                         Accepted everywhere; presentation only.\n")

	union := make(map[Accepts]bool)
	for _, leaf := range matching {
		for _, flag := range leaf.Accepts {
			union[flag] = true
		}
	}
	order := []Accepts{AcceptFile, AcceptDirectory, AcceptBackupDirectory, AcceptApply, AcceptForce, AcceptSurface, AcceptMessageFile, AcceptPushUpdatesStdin, AcceptRange, AcceptJSON, AcceptEntry, AcceptGateEntry, AcceptOverwrite, AcceptExample, AcceptLocal}
	texts := acceptHelpTexts()
	for _, flag := range order {
		if !union[flag] {
			continue
		}
		out.WriteString(texts[flag])
		out.WriteString(scopeNote(matching, flag))
	}
	out.WriteString("\nExit codes:\n  0    checked and clean\n  1    a declared policy was violated, a vault command reported a finding, or a gate child failed\n  2    the invocation, root, or configuration was unusable\n  126  a required child was found and could not be executed: a gate child, the Bitwarden CLI, or a toolchain provision child\n  127  a required child was not found: a gate child, the Bitwarden CLI, or a toolchain provision child\n  128+N  ended by signal N; 130 is an interrupt, 143 a termination, 141 a closed pipe\n")
	return out.String(), true
}

func hasPrefix(path, prefix []string) bool {
	if len(prefix) > len(path) {
		return false
	}
	for i := range prefix {
		if path[i] != prefix[i] {
			return false
		}
	}
	return true
}

func scopeNote(matching []*Leaf, flag Accepts) string {
	var accepting []string
	for _, leaf := range matching {
		if slices.Contains(leaf.Accepts, flag) {
			accepting = append(accepting, "`"+strings.Join(leaf.Path, " ")+"`")
		}
	}
	if len(accepting) == len(matching) {
		return ""
	}
	sort.Strings(accepting)
	return "  (accepted by " + strings.Join(accepting, ", ") + " only)\n"
}

func notRepositoryRelative(value string) string {
	if strings.TrimSpace(value) == "" {
		return "names nothing"
	}
	if strings.HasPrefix(value, "/") {
		return "is absolute, and a selection is relative to the repository root"
	}
	depth := 0
	for segment := range strings.SplitSeq(value, "/") {
		switch segment {
		case "..":
			depth--
		case ".", "":
		default:
			depth++
		}
		if depth < 0 {
			return "escapes the repository root"
		}
	}
	return ""
}
