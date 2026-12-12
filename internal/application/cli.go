// Package application owns the invocation contract: parsing, dispatch, and outcomes.
package application

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
)

// Format re-exports the domain format at the consumer boundary.
type Format = domain.Format

// The two refusal renderings, re-exported with Format.
const (
	Text = domain.Text
	JSON = domain.JSON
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
		{Path: []string{validatorRepoConfig, verbValidate}, Category: validatorRepoConfig, Accepts: []Accepts{}, Summary: "Check that repo-config.yml is complete and usable."},
		{Path: []string{commandGate, "run"}, Category: commandGate, Accepts: []Accepts{AcceptSurface, AcceptMessageFile, AcceptPushUpdatesStdin, AcceptRange, AcceptGateEntry}, Summary: "Run the gates the declared surface selects, in declaration order."},
		{Path: []string{commandGate, "list"}, Category: "gate-list", Accepts: []Accepts{}, Summary: "List the declared v0.4 lifecycle gates for each closed surface."},
		{Path: []string{commandGate, verbValidate}, Category: "gate-validate", Accepts: []Accepts{}, Summary: "Validate v0.4 lifecycle membership and pull-request composition."},
		{Path: []string{"behaviour", "coverage", verbValidate}, Category: "behaviour-coverage", Accepts: []Accepts{AcceptRules}, Summary: "Check that every corpus scenario is bound to a unit test and bound or exempt at the integration and e2e levels."},
		{Path: []string{commandGate, "wiring", verbValidate}, Category: "gate-wiring", Accepts: []Accepts{}, Summary: "Check that hook files, workflow files, and the declared registry agree on surfaces and local entries."},
		{Path: []string{groupGovernance, validatorVendor, verbValidate}, Category: validatorVendor, Accepts: []Accepts{}, Summary: "Check declared roots for declared vendor terms and exact exceptions."},
		{Path: []string{groupGovernance, validatorLayers, verbValidate}, Category: validatorLayers, Accepts: []Accepts{}, Summary: "Check the declared governance layer and category structure."},
		{Path: []string{groupGovernance, validatorTraceability, verbValidate}, Category: validatorTraceability, Accepts: []Accepts{}, Summary: "Check declared artifacts and their declared local links."},
		{Path: []string{groupGovernance, validatorQualityGates, verbValidate}, Category: validatorQualityGates, Accepts: []Accepts{}, Summary: "Check the declared quality-gate layout, headings, verdicts, and cycle ceiling."},
		{Path: []string{groupGovernance, validatorWordBudget, verbValidate}, Category: validatorWordBudget, Accepts: []Accepts{}, Summary: "Check every declared surface against its declared word budget."},
		{Path: []string{groupGovernance, validatorDirectoryMap, verbValidate}, Category: validatorDirectoryMap, Accepts: []Accepts{AcceptDirectory}, Summary: "Check that every mapped tree's READMEs list their siblings."},
		{Path: []string{"context", "list"}, Category: commandContextList, Accepts: []Accepts{AcceptExample}, Summary: "List the machine-local agent context that applies to this machine, from the declared local file."},
		{Path: []string{"harness", "adapters", verbValidate}, Category: "harness-adapters-validate", Accepts: []Accepts{}, Summary: "Validate canonical harness adapters without writing them."},
		{Path: []string{"harness", "adapters", "generate"}, Category: "harness-adapters-generate", Accepts: []Accepts{AcceptLocal}, Summary: "Generate canonical harness adapters in one declared transaction."},
		{Path: []string{commandEnv, "backup"}, Category: "environment-backup", Accepts: []Accepts{AcceptBackupDirectory}, Summary: "Copy declared environment targets into an explicit backup destination."},
		{Path: []string{commandEnv, verbValidate}, Category: "environment-validate", Accepts: []Accepts{}, Summary: "Validate declared environment policy without reporting values."},
		{Path: []string{commandEnv, "init"}, Category: "environment-init", Accepts: []Accepts{AcceptApply}, Summary: "Initialize declared environment targets only with explicit authorization."},
		{Path: []string{commandEnv, "restore"}, Category: "environment-restore", Accepts: []Accepts{AcceptBackupDirectory, AcceptForce}, Summary: "Restore declared environment targets from an explicit backup directory."},
		{Path: []string{commandEnv, "pull"}, Category: "environment-pull", Accepts: []Accepts{AcceptEntry, AcceptForce}, Summary: "Write declared vault-held files from an unlocked vault session."},
		{Path: []string{commandEnv, "push"}, Category: "environment-push", Accepts: []Accepts{AcceptEntry, AcceptOverwrite}, Summary: "Seed or overwrite declared vault items from local files, by name."},
		{Path: []string{commandEnv, "diff"}, Category: "environment-diff", Accepts: []Accepts{AcceptEntry}, Summary: "Compare declared vault items with local files, reporting names only."},
		{Path: []string{"toolchain", verbValidate}, Category: "toolchain-validate", Accepts: []Accepts{}, Summary: "Probe declared toolchains without installing or reporting their output."},
		{Path: []string{"toolchain", "provision"}, Category: "toolchain-provision", Accepts: []Accepts{AcceptApply}, Summary: "Provision declared toolchains only with explicit authorization."},
		{Path: []string{"md", validatorFrontmatter, verbValidate}, Category: validatorFrontmatter, Accepts: []Accepts{}, Summary: "Check every declared surface's front matter against its declared schema."},
		{Path: []string{"md", validatorHeadingHierarchy, verbValidate}, Category: validatorHeadingHierarchy, Accepts: []Accepts{}, Summary: "Check every declared surface's heading structure."},
		{Path: []string{validatorMetadata, verbValidate}, Category: validatorMetadata, Accepts: []Accepts{}, Summary: "Check every declared surface against its path-selected metadata schema."},
		{Path: []string{"md", validatorInternalLink, verbValidate}, Category: validatorInternalLink, Accepts: []Accepts{}, Summary: "Check that every local Markdown link resolves inside the repository."},
		{Path: []string{"md", validatorMermaid, verbValidate}, Category: validatorMermaid, Accepts: []Accepts{AcceptFile}, Summary: "Check Mermaid diagrams for label length and colour contrast."},
		{Path: []string{"md", validatorNaming, verbValidate}, Category: validatorNaming, Accepts: []Accepts{}, Summary: "Check every declared surface's filenames against its declared style."},
		{Path: []string{"md", validatorReadmeIndex, verbValidate}, Category: validatorReadmeIndex, Accepts: []Accepts{}, Summary: "Check that every directory in a declared tree carries a README."},
		{Path: []string{"convention", validatorEmoji, verbValidate}, Category: validatorEmoji, Accepts: []Accepts{}, Summary: "Check that no declared file carries an emoji code point."},
		{Path: []string{"convention", validatorLicense, verbValidate}, Category: validatorLicense, Accepts: []Accepts{}, Summary: "Check configured license paths, identifiers, and digests."},
		{Path: []string{commandVersion}, Category: commandVersion, Accepts: []Accepts{AcceptJSON}, Summary: "Report this build's release identity."},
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
	Code    domain.ErrorCode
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
	var path []string
	var wantsHelp, wantsVersion bool
	var root, format, directory, backupDir, surface, messageFile, base, head *string
	var files, entries []string
	var rules *string
	var pushStdin, apply, force, overwrite, jsonFlag, example, localOnly bool

	set := func(name string, held **string, rest []string, i *int, seen Format) *RefusalError {
		*i++
		if *i >= len(rest) {
			return &RefusalError{Code: domain.ArgsIncomplete, Message: "`" + name + "` needs a value", Format: seen}
		}
		value := rest[*i]
		*held = &value
		return nil
	}

	for index := 0; index < len(args); index++ {
		seen := partialFormat(format, jsonFlag)
		arg := args[index]
		switch arg {
		case "--help", "-h":
			wantsHelp = true
		case "--version", "-V":
			wantsVersion = true
		case "--root":
			if refusal := set("--root", &root, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--output":
			if refusal := set("--output", &format, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--directory":
			if refusal := set("--directory", &directory, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--dir":
			if refusal := set("--dir", &backupDir, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--surface":
			if refusal := set("--surface", &surface, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--message-file":
			if refusal := set("--message-file", &messageFile, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--push-updates-stdin":
			pushStdin = true
		case "--base":
			if refusal := set("--base", &base, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--head":
			if refusal := set("--head", &head, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--apply":
			apply = true
		case "--force":
			force = true
		case "--rules":
			if refusal := set("--rules", &rules, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
		case "--overwrite":
			overwrite = true
		case "--example":
			example = true
		case "--local":
			localOnly = true
		case "--entry":
			var held *string
			if refusal := set("--entry", &held, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
			entries = append(entries, *held)
		case "--":
			path = append(path, args[index+1:]...)
			index = len(args)
		case "--file":
			var held *string
			if refusal := set("--file", &held, args, &index, seen); refusal != nil {
				return Parsed{}, refusal
			}
			files = append(files, *held)
		case "--json":
			jsonFlag = true
		case "--quiet", "--verbose", "--no-color":
		default:
			if strings.HasPrefix(arg, "-") {
				seenNow := partialFormat(format, jsonFlag)
				return Parsed{}, &RefusalError{Code: domain.ArgsUnrecognized, Message: "unrecognized option `" + arg + "`", Format: seenNow}
			}
			path = append(path, arg)
		}
	}

	if len(path) > 0 && path[0] == "help" {
		path = path[1:]
		wantsHelp = true
	}
	if wantsVersion && !wantsHelp {
		path = []string{commandVersion}
	}

	if wantsHelp {
		text, ok := HelpFor(path)
		if !ok {
			seen := partialFormat(format, jsonFlag)
			return Parsed{}, &RefusalError{Code: domain.ArgsUnrecognized, Message: unrecognized(path), Format: seen}
		}
		return Parsed{Help: &Help{Text: text}}, nil
	}

	var leaf *Leaf
	leaves := Leaves()
	for i := range leaves {
		if equalPath(leaves[i].Path, path) {
			leaf = &leaves[i]
			break
		}
	}
	if leaf == nil {
		seen := partialFormat(format, jsonFlag)
		return Parsed{}, &RefusalError{Code: domain.ArgsUnrecognized, Message: unrecognized(path), Format: seen}
	}

	formatGiven := format != nil
	resolved := Text
	if format != nil {
		switch *format {
		case formatNameText:
			resolved = Text
		case "json":
			resolved = JSON
		default:
			seen := partialFormat(nil, jsonFlag)
			return Parsed{}, &RefusalError{
				Code:    domain.ArgsUnrecognized,
				Message: "`--output " + *format + "` is not a format this build writes; expected `text` or `json`",
				Format:  seen,
			}
		}
	}

	accepted := make(map[Accepts]bool)
	for _, flag := range leaf.Accepts {
		accepted[flag] = true
	}
	checks := []struct {
		given bool
		flag  Accepts
		name  string
	}{
		{len(files) > 0, AcceptFile, "--file"},
		{directory != nil, AcceptDirectory, "--directory"},
		{backupDir != nil, AcceptBackupDirectory, "--dir"},
		{surface != nil, AcceptSurface, "--surface"},
		{messageFile != nil, AcceptMessageFile, "--message-file"},
		{pushStdin, AcceptPushUpdatesStdin, "--push-updates-stdin"},
		{base != nil || head != nil, AcceptRange, "--base/--head"},
		{jsonFlag, AcceptJSON, "--json"},
		{apply, AcceptApply, "--apply"},
		{force, AcceptForce, "--force"},
		// `gate run` takes gate identifiers under its own flag, so the vault
		// entry check applies only to a leaf that does not accept them.
		{len(entries) > 0 && !accepted[AcceptGateEntry], AcceptEntry, "--entry"},
		{overwrite, AcceptOverwrite, "--overwrite"},
		{rules != nil, AcceptRules, "--rules"},
		{example, AcceptExample, "--example"},
		{localOnly, AcceptLocal, "--local"},
	}
	for _, check := range checks {
		if check.given && !accepted[check.flag] {
			return Parsed{}, &RefusalError{
				Code:    domain.ArgsUnrecognized,
				Message: "`" + check.name + "` is not accepted by `" + strings.Join(leaf.Path, " ") + "`",
				Format:  resolved,
			}
		}
	}

	if directory != nil {
		if reason := notRepositoryRelative(*directory); reason != "" {
			return Parsed{}, &RefusalError{
				Code:    domain.PathEscapesRoot,
				Message: "`--directory " + *directory + "` " + reason, Format: resolved,
			}
		}
	}
	for _, selected := range files {
		if selected == "-" {
			continue
		}
		if reason := notRepositoryRelative(selected); reason != "" {
			return Parsed{}, &RefusalError{
				Code:    domain.PathEscapesRoot,
				Message: "`--file " + selected + "` " + reason, Format: resolved,
			}
		}
	}
	for _, selected := range entries {
		if reason := notRepositoryRelative(selected); reason != "" {
			return Parsed{}, &RefusalError{
				Code:    domain.PathEscapesRoot,
				Message: "`--entry " + selected + "` " + reason, Format: resolved,
			}
		}
	}
	if jsonFlag && formatGiven && resolved == Text {
		return Parsed{}, &RefusalError{
			Code:    domain.ArgsIncomplete,
			Message: "`--json` and `--output text` ask for different things", Format: resolved,
		}
	}
	if (base != nil) != (head != nil) {
		return Parsed{}, &RefusalError{
			Code:    domain.ArgsIncomplete,
			Message: "`--base` and `--head` must be supplied together", Format: resolved,
		}
	}
	if leaf.Category == commandGate {
		selected := ""
		if surface != nil {
			selected = *surface
		}
		if messageFile != nil && selected != config.SurfaceCommitMsg {
			return Parsed{}, &RefusalError{
				Code:    domain.ArgsIncomplete,
				Message: "`--message-file` is accepted only with `--surface commit-msg`", Format: resolved,
			}
		}
		if pushStdin && selected != config.SurfacePrePush {
			return Parsed{}, &RefusalError{
				Code:    domain.ArgsIncomplete,
				Message: "`--push-updates-stdin` is accepted only with `--surface pre-push`", Format: resolved,
			}
		}
		if base != nil && selected != config.SurfacePullRequest {
			return Parsed{}, &RefusalError{
				Code:    domain.ArgsIncomplete,
				Message: "`--base` and `--head` are accepted only with `--surface pull-request`", Format: resolved,
			}
		}
	}

	effective := resolved
	if jsonFlag {
		effective = JSON
	}
	return Parsed{Run: &Invocation{
		Category: leaf.Category, Root: root, Format: effective, Files: files,
		Directory: directory, BackupDirectory: backupDir, Surface: surface,
		MessageFile: messageFile, PushUpdatesStdin: pushStdin,
		Base: base, Head: head, Apply: apply, Force: force,
		Entries: entries, Overwrite: overwrite, Rules: rules, Example: example,
		LocalOnly: localOnly,
	}}, nil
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
	//nolint:exhaustive // The help lists only the flags in its order, and --rules is not one of them.
	texts := map[Accepts]string{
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
