package publicsafety

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	errNoWorkspace     scanError = "cannot create a working directory"
	errNoCleanup       scanError = "cannot remove the working directory"
	errInputUnreadable scanError = "input file is not readable"
	errUnrecognized    scanError = "unrecognized argument"
	errNoSurface       scanError = "--surface is required"
	errBadSurface      scanError = "unsupported surface"
	errNoInput         scanError = "no outbound input was given"
	errStage           scanError = "cannot stage an outbound input for scanning"
	errListTracked     scanError = "cannot list the tracked files"
	errReadTracked     scanError = "cannot read a tracked file"
	errListStaged      scanError = "cannot list the staged files"
	errReadStaged      scanError = "cannot read a staged file"
	errMatch           scanError = "cannot screen an outbound input against the shape set"
)

// The arguments of one screen.
const (
	optionSurface = "--surface"
	optionShapes  = "--shapes"
	optionText    = "--text"
	optionFile    = "--file"
)

// optionWidth is an option and its value.
const optionWidth = 2

// The surfaces that find their own inputs.
const (
	surfaceBaseline = "baseline"
	surfaceDiff     = "diff"
	surfaceCommit   = "commit"
	surfaceRef      = "ref"
)

// surfaces is the closed set of surfaces.
func surfaces() []string {
	return []string{surfaceBaseline, surfaceDiff, surfaceCommit, surfaceRef, "pull-request", "release", "logs"}
}

// input is one outbound thing: what the caller calls it, and where it is read.
type input struct {
	label string
	file  string
}

// request is what one screen was asked to do.
type request struct {
	surface string
	shapes  string
	inputs  []input
}

// report is the verdict of a scan that completed.
type report struct {
	surface  string
	findings []string
	nothing  bool
}

// publish prints the verdict and returns its exit status.
func (r report) publish(dependencies Dependencies) int {
	if len(r.findings) > 0 {
		say(dependencies.Stdout, r.findings...)
		say(dependencies.Stderr, fmt.Sprintf("[public-safety] %s: blocked, %d finding(s); publication must not proceed",
			r.surface, len(r.findings)))
		return statusBlocked
	}
	line := "[public-safety] " + r.surface + ": clean"
	if r.nothing {
		line += ", nothing outbound"
	}
	if !say(dependencies.Stdout, line) {
		return statusScanError
	}
	return statusClean
}

// session is one screen with its working directory, and the staging directory
// of a scanner that is being unpacked.
type session struct {
	Dependencies

	work  string
	stage string
}

// cleanup removes the working directories on every exit path.
func (s *session) cleanup() bool {
	removed := s.Files.RemoveAll(s.work) == nil
	if s.stage != "" {
		removed = s.Files.RemoveAll(s.stage) == nil && removed
	}
	return removed
}

// screen runs the screen that the arguments ask for and prints its verdict.
// Every path removes the working directory first, and an interrupted run is a
// scan error whatever it had found.
func screen(ctx context.Context, dependencies Dependencies, home string, arguments []string) int {
	if len(arguments) > 0 {
		switch arguments[0] {
		case "--print-pin":
			return report{}.answer(dependencies, pinReport()...)
		case "--print-platform":
			return printPlatform(dependencies)
		}
	}
	work, err := dependencies.Files.MakeTemporary(temporaryRoot(dependencies), "rhino-public-safety.*")
	if err != nil {
		return refuse(dependencies, errNoWorkspace)
	}
	current := &session{work: work, stage: "", Dependencies: dependencies}
	verdict, err := current.run(ctx, home, arguments)
	removed := current.cleanup()
	switch {
	case ctx.Err() != nil:
		return refuse(dependencies, errInterrupted)
	case err != nil:
		return refuse(dependencies, err)
	case !removed && len(verdict.findings) == 0:
		return refuse(dependencies, errNoCleanup)
	default:
		return verdict.publish(dependencies)
	}
}

// answer prints a report that needs no scan.
func (report) answer(dependencies Dependencies, lines ...string) int {
	if !say(dependencies.Stdout, lines...) {
		return statusScanError
	}
	return statusClean
}

// printPlatform answers --print-platform.
func printPlatform(dependencies Dependencies) int {
	platform, ok := platformName(dependencies)
	if !ok {
		say(dependencies.Stderr, "unsupported platform")
		return statusScanError
	}
	return report{}.answer(dependencies, platform)
}

// parse reads the arguments in order, so the first unusable one is reported.
func (s *session) parse(home string, arguments []string) (request, error) {
	parsed := request{surface: "", shapes: home + "/shapes.txt", inputs: nil}
	texts := 0
	for len(arguments) > 0 {
		option := arguments[0]
		if !slices.Contains([]string{optionSurface, optionShapes, optionText, optionFile}, option) {
			return request{}, errUnrecognized
		}
		if len(arguments) < optionWidth {
			return request{}, scanError(option + " needs a value")
		}
		value := arguments[1]
		arguments = arguments[optionWidth:]
		switch option {
		case optionSurface:
			parsed.surface = value
		case optionShapes:
			parsed.shapes = value
		case optionText:
			texts++
			added, err := s.textInput(parsed.surface, texts, value)
			if err != nil {
				return request{}, err
			}
			parsed.inputs = append(parsed.inputs, added)
		default:
			if !s.Files.Readable(value) {
				return request{}, errInputUnreadable
			}
			parsed.inputs = append(parsed.inputs, input{label: value, file: value})
		}
	}
	return parsed, checkSurface(parsed.surface)
}

// checkSurface requires a surface of the closed set.
func checkSurface(surface string) error {
	if surface == "" {
		return errNoSurface
	}
	if !slices.Contains(surfaces(), surface) {
		return errBadSurface
	}
	return nil
}

// textInput stages one outbound string as a file.
func (s *session) textInput(surface string, number int, value string) (input, error) {
	if surface == "" {
		surface = "input"
	}
	file := s.work + "/text-" + strconv.Itoa(number)
	if err := s.Files.Write(file, []byte(value+"\n")); err != nil {
		return input{}, errStage
	}
	return input{label: "<" + surface + "-text-" + strconv.Itoa(number) + ">", file: file}, nil
}

// terminated splits a NUL-terminated listing. An unterminated tail is dropped.
func terminated(listing []byte) []string {
	fields := strings.Split(string(listing), "\x00")
	return fields[:len(fields)-1]
}

// derive finds the inputs of the two surfaces that know where to look. A
// listing that fails, or a listed file that cannot be read, is not clean. The
// name is not printed, because nothing has screened it yet.
func (s *session) derive(ctx context.Context, surface string) ([]input, error) {
	var list func(context.Context) ([]byte, error)
	var unlisted scanError
	var take func(context.Context, int, string) (input, error)
	switch surface {
	case surfaceBaseline:
		list, unlisted, take = s.Listing.Tracked, errListTracked, s.trackedInput
	case surfaceDiff:
		list, unlisted, take = s.Listing.Staged, errListStaged, s.stagedInput
	default:
		return nil, errNoInput
	}
	listing, err := list(ctx)
	if err != nil {
		return nil, unlisted
	}
	var inputs []input
	for number, name := range terminated(listing) {
		outbound, err := take(ctx, number, name)
		if err != nil {
			return nil, err
		}
		inputs = append(inputs, outbound)
	}
	return inputs, nil
}

// trackedInput is a tracked file, read from the working tree.
func (s *session) trackedInput(_ context.Context, _ int, name string) (input, error) {
	if !s.Files.Readable(name) {
		return input{}, errReadTracked
	}
	return input{label: name, file: name}, nil
}

// stagedInput copies what the index holds for name, which is what a commit would
// publish. The working tree may hold something else, or nothing at all.
func (s *session) stagedInput(ctx context.Context, number int, name string) (input, error) {
	content, err := s.Listing.StagedContent(ctx, name)
	if err != nil {
		return input{}, errReadStaged
	}
	file := s.work + "/staged-" + strconv.Itoa(number)
	if err := s.Files.Write(file, content); err != nil {
		return input{}, errStage
	}
	return input{label: name, file: file}, nil
}

// run performs one screen and returns its verdict without printing it.
func (s *session) run(ctx context.Context, home string, arguments []string) (report, error) {
	asked, err := s.parse(home, arguments)
	if err != nil {
		return report{}, err
	}
	// Explicit inputs win: a caller that said what to screen is not guessing.
	if len(asked.inputs) == 0 {
		asked.inputs, err = s.derive(ctx, asked.surface)
		if err != nil {
			return report{}, err
		}
		if len(asked.inputs) == 0 {
			return report{surface: asked.surface, findings: nil, nothing: true}, nil
		}
	}
	shapes, err := loadShapes(ctx, s.Dependencies, asked.shapes)
	if err != nil {
		return report{}, err
	}
	program, err := s.resolveScanner(ctx)
	if err != nil {
		return report{}, err
	}
	// Detection and non-disclosure are proved before real material is read.
	if unproven := s.canary(ctx, program, shapes); unproven != nil {
		return report{}, unproven
	}
	findings, err := s.scan(ctx, program, shapes, asked.inputs)
	if err != nil {
		return report{}, err
	}
	return report{surface: asked.surface, findings: findings, nothing: false}, nil
}

// scan screens every input for shapes, as a name and as content, and then runs
// one credential scan over a copy of all of them.
func (s *session) scan(ctx context.Context, program string, shapes []shape, inputs []input) ([]string, error) {
	directory := s.work + "/inputs"
	if err := s.Files.MakeDirectories(directory); err != nil {
		return nil, errStage
	}
	current := &screening{Dependencies: s.Dependencies, shapes: shapes, labels: nil, found: ledger{lines: nil}}
	for index, outbound := range inputs {
		number := strconv.Itoa(index)
		// The copy has a name that carries no private material.
		copied, name := directory+"/input-"+number, s.work+"/name-"+number
		content, err := s.Files.Read(outbound.file)
		if err != nil {
			return nil, errStage
		}
		if s.Files.Write(copied, content) != nil || s.Files.Write(name, []byte(outbound.label+"\n")) != nil {
			return nil, errStage
		}
		current.labels = append(current.labels, outbound.label)
		// The name is outbound too.
		for _, file := range []string{name, copied} {
			if err := current.shapesOf(ctx, outbound.label, file); err != nil {
				return nil, err
			}
		}
	}
	if err := current.credentials(ctx, program, directory); err != nil {
		return nil, err
	}
	return current.found.unique(), nil
}
