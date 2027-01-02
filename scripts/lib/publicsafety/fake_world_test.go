package publicsafety_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	gate "github.com/wahidyankf/rhino/scripts/lib/publicsafety"
	"github.com/wahidyankf/rhino/tests/bdd/publicsafety"
)

// world is the unit level's driver: the gate's own use cases over in-memory
// ports. Nothing here reaches a file, a process, or the network.
type world struct {
	disk      *disk
	git       *git
	scans     *scans
	downloads int
	fault     string
	machine   string
	stubs     int
	branches  int
	matches   string
	lines     string
	abandoned []context.CancelFunc
	ended     []chan struct{}
}

func newWorld() *world {
	files := newDisk()
	return &world{
		disk: files, git: newGit(files), scans: &scans{lock: sync.Mutex{}, calls: nil, waiting: nil, outbound: nil},
		downloads: 0, fault: "", machine: "amd64", stubs: 0, branches: 0, matches: "", lines: "",
		abandoned: nil, ended: nil,
	}
}

func openWorld() (*world, error) { return newWorld(), nil }

func digestOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func at(name string) string {
	if path.IsAbs(name) {
		return path.Clean(name)
	}
	return path.Join(worldRoot, name)
}

// matcher reads the shape set's expressions. The syntax the shipped and the
// synthetic sets use means the same to grep -E and to this.
type matcher struct {
	files *files
	// matches and lines make a search fail for the text or name holding them.
	matches string
	lines   string
}

func (m matcher) Usable(_ context.Context, pattern string) bool {
	_, err := regexp.Compile(pattern)
	return err == nil
}

func (m matcher) Matches(_ context.Context, pattern, text string) (bool, error) {
	if m.matches != "" && strings.Contains(text, m.matches) {
		return false, errFake
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return false, fmt.Errorf("compile: %w", err)
	}
	return slices.ContainsFunc(lines(text), expression.MatchString), nil
}

func (m matcher) Lines(_ context.Context, pattern, name string) ([]string, error) {
	if m.lines != "" && strings.Contains(name, m.lines) {
		return nil, errFake
	}
	content, err := m.files.Read(name)
	if err != nil {
		return nil, err
	}
	expression, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	var matched []string
	for index, line := range lines(string(content)) {
		if expression.MatchString(line) {
			matched = append(matched, strconv.Itoa(index+1))
		}
	}
	return matched, nil
}

// answer is a fixed reply of the scanner.
type answer struct {
	records string
	status  int
}

// scans records the scanner runs of one world.
type scans struct {
	lock    sync.Mutex
	calls   []bool
	waiting chan struct{}
	// outbound replaces the answer for the outbound inputs, after the canary.
	outbound *answer
}

// scanner answers as the stub its program names.
type scanner struct {
	files *files
	scans *scans
}

// faulty are the behaviours that answer without reading anything.
func faulty() map[string]answer {
	return map[string]answer{
		publicsafety.ScannerError:       {records: "", status: 7},
		publicsafety.ScannerGarbage:     {records: "{\"Unexpected\":\"shape\"}\n", status: 183},
		publicsafety.ScannerSilent:      {records: "", status: 0},
		publicsafety.ScannerEmptyReport: {records: "", status: 183},
		publicsafety.ScannerMalformed:   {records: "{broken\n", status: 183},
	}
}

// reported renders one record as the scanner does.
func reported(mode, value, file string, line int) ([]byte, error) {
	detector, where := "Github", file
	switch mode {
	case publicsafety.ScannerLeakValue:
		detector = value
	case publicsafety.ScannerLeakPayload:
		_, detector, _ = strings.Cut(value, "_")
	case publicsafety.ScannerLeakPath:
		where = value
	}
	record, err := json.Marshal(map[string]any{
		"DetectorName": detector,
		"Raw":          value,
		"SourceMetadata": map[string]any{
			"Data": map[string]any{"Filesystem": map[string]any{"file": where, "line": line}},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	return append(record, '\n'), nil
}

// find reads every file below directory for the credential shape.
func (s scanner) find(mode, directory string) ([]byte, int) {
	shape := regexp.MustCompile("ghp_[A-Za-z0-9_]{36,255}")
	var records bytes.Buffer
	s.files.disk.lock.Lock()
	names := s.files.disk.below(directory)
	s.files.disk.lock.Unlock()
	for _, name := range names {
		content, err := s.files.Read(name)
		if err != nil {
			continue
		}
		for index, line := range lines(string(content)) {
			if value := shape.FindString(line); value != "" {
				record, err := reported(mode, value, name, index+1)
				if err != nil {
					return nil, 7
				}
				records.Write(record)
				break
			}
		}
	}
	status := 0
	if records.Len() > 0 {
		status = 183
	}
	return records.Bytes(), status
}

// mode is the behaviour of the stub at program.
func (s scanner) mode(program string) string {
	content, err := s.files.Read(program)
	if err != nil {
		return publicsafety.ScannerError
	}
	return strings.TrimPrefix(string(content), "stub:")
}

func (s scanner) Scan(ctx context.Context, program, directory string) ([]byte, int) {
	mode := s.mode(program)
	fixed, isFixed := faulty()[mode]
	s.scans.lock.Lock()
	if s.scans.outbound != nil && path.Base(directory) == "inputs" {
		fixed, isFixed = *s.scans.outbound, true
	}
	s.scans.lock.Unlock()
	records, status := []byte(fixed.records), fixed.status
	switch {
	case mode == publicsafety.ScannerWait:
		close(s.scans.waiting)
		<-ctx.Done()
		return nil, -1
	case !isFixed:
		records, status = s.find(mode, directory)
	}
	s.scans.lock.Lock()
	defer s.scans.lock.Unlock()
	s.scans.calls = append(s.scans.calls, !isFixed && status == 183)
	return records, status
}

// tools stands in for the download, the archive, and its digest.
type tools struct {
	world *world
	files *files
	hold  func(context.Context) error
}

func (t tools) Download(_ context.Context, _, name string) error {
	if t.world.disk.fails("Download", name) {
		return errFake
	}
	t.world.disk.lock.Lock()
	t.world.downloads++
	t.world.disk.lock.Unlock()
	return t.files.Write(name, []byte("not a real archive\n"))
}

func (t tools) Digest(_ context.Context, name string) (string, error) {
	if t.world.disk.fails("Digest", t.files.resolve(name)) {
		return "", errFake
	}
	content, err := t.files.Read(name)
	if err != nil {
		return "", err
	}
	if path.Base(name) != "trufflehog.tar.gz" {
		return digestOf(content), nil
	}
	if t.world.fault == publicsafety.FaultDigest {
		return strings.Repeat("0", 64), nil
	}
	return publicsafety.ApprovedDigest(t.world.Platform()), nil
}

func (t tools) Extract(ctx context.Context, _, directory string) error {
	program := t.files.resolve(directory + "/trufflehog")
	t.world.disk.lock.Lock()
	t.world.disk.put(program, []byte("stub:"+publicsafety.ScannerNormal), false)
	if placed := t.world.disk.nodes[program]; placed != nil && t.world.fault == publicsafety.FaultDangling {
		placed.dangling = true
	}
	t.world.disk.lock.Unlock()
	switch {
	case t.world.fault == publicsafety.FaultExtraction:
		return errFake
	case t.hold != nil:
		return t.hold(ctx)
	default:
		return nil
	}
}

// outcome is one run with both of its streams.
func outcome(status int, stdout, stderr *bytes.Buffer) publicsafety.Result {
	return publicsafety.Result{Status: status, Stdout: stdout.String(), Stderr: stderr.String()}
}

// dependencies wires the fakes for one run of a call.
func (w *world) dependencies(call publicsafety.Call, stdout, stderr *bytes.Buffer) gate.Dependencies {
	local := &files{disk: w.disk, directory: at(call.Directory)}
	values := map[string]string{"TMPDIR": worldRoot + "/tmp", "PUBLIC_SAFETY_CACHE": worldRoot + "/cache"}
	maps.Copy(values, call.Environment)
	repositories := view{git: w.git, files: local}
	return gate.Dependencies{
		Files:   local,
		Listing: repositories,
		History: repositories,
		Matcher: matcher{files: local, matches: w.matches, lines: w.lines},
		Scanner: scanner{files: local, scans: w.scans},
		Tools:   tools{world: w, files: local, hold: nil},
		Getenv:  func(name string) string { return values[name] },
		Stdout:  stdout,
		Stderr:  stderr,
		System:  "linux",
		Machine: w.machine,
	}
}

func arguments(call publicsafety.Call) []string {
	if call.Gate {
		return []string{"gate", at(call.Directory + "/scripts/public-safety")}
	}
	return append([]string{"leaf", at(publicsafety.HomeDirectory)}, call.Arguments...)
}

type change func(*gate.Dependencies)

func (w *world) run(ctx context.Context, call publicsafety.Call, changes ...change) publicsafety.Result {
	var stdout, stderr bytes.Buffer
	dependencies := w.dependencies(call, &stdout, &stderr)
	for _, apply := range changes {
		apply(&dependencies)
	}
	return outcome(gate.Main(ctx, arguments(call), dependencies), &stdout, &stderr)
}

func (w *world) Run(call publicsafety.Call) (publicsafety.Result, error) {
	return w.run(context.Background(), call), nil
}

func (w *world) Write(name, content string) error {
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	w.disk.put(at(name), []byte(content), false)
	return nil
}

func (w *world) Delete(name string) error {
	return (&files{disk: w.disk, directory: worldRoot}).RemoveAll(name)
}

func (w *world) setLocked(name string, locked bool) error {
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	found := w.disk.nodes[at(name)]
	if found == nil {
		return fmt.Errorf("lock %s: %w", name, errFake)
	}
	found.locked = locked
	return nil
}

func (w *world) Lock(name string) (bool, error) { return true, w.setLocked(name, true) }

func (w *world) Unlock(name string) error { return w.setLocked(name, false) }

func (w *world) Tree(name string) (map[string]string, error) {
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	tree := map[string]string{}
	root := at(name)
	if found := w.disk.nodes[root]; found != nil && !found.directory {
		tree["."] = string(found.content)
	}
	for _, below := range w.disk.below(root) {
		if found := w.disk.nodes[below]; found != nil && !found.directory {
			tree[strings.TrimPrefix(below, root+"/")] = string(found.content)
		}
	}
	return tree, nil
}

func (w *world) Entries(name string) ([]string, error) {
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	var names []string
	root := at(name)
	for _, below := range w.disk.below(root) {
		if path.Dir(below) == root {
			names = append(names, path.Base(below))
		}
	}
	return names, nil
}

func (w *world) Init(name string) error {
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	w.disk.makeDirectories(at(name))
	w.git.repositories[at(name)] = &repository{
		root: at(name), commits: nil, index: map[string]string{}, head: nil, broken: false, forgotten: map[string]bool{},
	}
	return nil
}

func (w *world) repository(name string) (*repository, error) { return w.git.around(at(name)) }

func (w *world) Stage(name string, written map[string]string) error {
	repo, err := w.repository(name)
	if err != nil {
		return err
	}
	for file, content := range written {
		if err := w.Write(name+"/"+file, content); err != nil {
			return err
		}
	}
	repo.index = w.git.snapshot(repo)
	return nil
}

func (w *world) Link(name, file, target string) error {
	repo, err := w.repository(name)
	if err != nil {
		return err
	}
	w.disk.lock.Lock()
	w.disk.symlink(at(name+"/"+file), target)
	w.disk.lock.Unlock()
	repo.index = w.git.snapshot(repo)
	return nil
}

func (w *world) Forget(name, file string) error {
	repo, err := w.repository(name)
	if err != nil {
		return err
	}
	repo.forgotten[file] = true
	return nil
}

func parentsOf(head *commit) []*commit {
	if head == nil {
		return nil
	}
	return []*commit{head}
}

func (w *world) Commit(name, message string, written map[string]string) (string, error) {
	if err := w.Stage(name, written); err != nil {
		return "", err
	}
	repo, err := w.repository(name)
	if err != nil {
		return "", err
	}
	repo.head = w.git.add(repo, message, repo.index, parentsOf(repo.head))
	return repo.head.id, nil
}

// overlay is base with each of the layers written over it.
func overlay(base map[string]string, layers ...map[string]string) map[string]string {
	written := map[string]string{}
	maps.Copy(written, base)
	for _, layer := range layers {
		maps.Copy(written, layer)
	}
	return written
}

// checkOut writes only what differs from the index, so that modes stay.
func (w *world) checkOut(name string, repo *repository, tree map[string]string) error {
	for file, content := range tree {
		if content == repo.index[file] {
			continue
		}
		if err := w.Write(name+"/"+file, content); err != nil {
			return err
		}
	}
	repo.index = tree
	return nil
}

// Merge records the side commit and the merge commit. Only what the resolution
// wrote differs from the automatic merge.
func (w *world) Merge(name, from string, written, resolution map[string]string) (string, error) {
	repo, err := w.repository(name)
	if err != nil {
		return "", err
	}
	start, found := w.git.find(from)
	if !found {
		return "", fmt.Errorf("merge from %s: %w", from, errFake)
	}
	w.branches++
	branch := "side-" + strconv.Itoa(w.branches)
	beside := w.git.add(repo, branch, overlay(start.tree, written), []*commit{start})
	merged := overlay(written, repo.index, resolution)
	if err := w.checkOut(name, repo, merged); err != nil {
		return "", err
	}
	repo.head = w.git.add(repo, "merge "+branch, merged, []*commit{repo.head, beside})
	repo.head.resolved = slices.Sorted(maps.Keys(resolution))
	return repo.head.id, nil
}

func (w *world) BreakListing(name string) error {
	repo, err := w.repository(name)
	if err != nil {
		return err
	}
	repo.broken = true
	return nil
}

func (w *world) Platform() string { return "linux_" + w.machine }

func (w *world) Fault(kind string) { w.fault = kind }

func (w *world) Downloads() (int, error) {
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	return w.downloads, nil
}

func (w *world) Hold(call publicsafety.Call) (publicsafety.Held, error) {
	ctx, cancel := context.WithCancel(context.Background())
	extracted, release, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var result publicsafety.Result
	stop := func(ctx context.Context) error {
		close(extracted)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	go func() {
		defer close(ended)
		result = w.run(ctx, call, func(dependencies *gate.Dependencies) {
			dependencies.Tools = tools{world: w, files: &files{disk: w.disk, directory: at(call.Directory)}, hold: stop}
		})
	}()
	w.abandoned, w.ended = append(w.abandoned, cancel), append(w.ended, ended)
	finish := func(before func()) (publicsafety.Result, error) {
		before()
		<-ended
		return result, nil
	}
	held := publicsafety.Held{
		Release:   func() (publicsafety.Result, error) { return finish(func() { close(release) }) },
		Kill:      func() error { return nil },
		Terminate: func() (publicsafety.Result, error) { return finish(cancel) },
	}
	select {
	case <-extracted:
		return held, nil
	case <-ended:
		return publicsafety.Held{}, fmt.Errorf("the held run ended first: %s: %w", result.Output(), errFake)
	}
}

// racing publishes another run's entry just before this run renames its own.
type racing struct {
	gate.Files

	first func()
}

func (r *racing) Rename(from, target string) error {
	if r.first != nil {
		first := r.first
		r.first = nil
		first()
	}
	return r.Files.Rename(from, target)
}

func (w *world) Race(call publicsafety.Call) (publicsafety.Result, publicsafety.Result, error) {
	var winner publicsafety.Result
	loser := w.run(context.Background(), call, func(dependencies *gate.Dependencies) {
		dependencies.Files = &racing{Files: dependencies.Files, first: func() {
			winner = w.run(context.Background(), call)
		}}
	})
	return loser, winner, nil
}

func (w *world) Scanner(mode string) (string, error) {
	w.stubs++
	name := worldRoot + "/stubs/" + mode + "-" + strconv.Itoa(w.stubs)
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	w.disk.put(name, []byte("stub:"+mode), true)
	return name, nil
}

func (w *world) InstallScanner(program, name string) error {
	content, err := (&files{disk: w.disk, directory: worldRoot}).Read(program)
	if err != nil {
		return err
	}
	w.disk.lock.Lock()
	defer w.disk.lock.Unlock()
	w.disk.put(at(name), content, true)
	return nil
}

func (w *world) ScannerCalls() ([]bool, error) {
	w.scans.lock.Lock()
	defer w.scans.lock.Unlock()
	return slices.Clone(w.scans.calls), nil
}

func (w *world) Interrupt(call publicsafety.Call) (publicsafety.Result, error) {
	program, err := w.Scanner(publicsafety.ScannerWait)
	if err != nil {
		return publicsafety.Result{}, err
	}
	call.Environment["PUBLIC_SAFETY_SCANNER"] = program
	w.scans.waiting = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan struct{})
	var result publicsafety.Result
	go func() {
		defer close(ended)
		result = w.run(ctx, call)
	}()
	select {
	case <-w.scans.waiting:
	case <-ended:
		return result, errors.New("the run ended before its scanner waited")
	}
	cancel()
	<-ended
	return result, nil
}

func (w *world) KeyAttempts() (int, error) { return 0, nil }

// declaration is a synthetic repository that declares the gate as required.
func declaration() map[string]string {
	hook := func(surface string) string {
		return "#!/usr/bin/env sh\nset -e\nexec rhino gate run --surface " + surface + "\n"
	}
	return map[string]string{
		"repo-config.yml": strings.Join([]string{
			"gates:",
			"  entries:",
			"    - {id: commit-message, run-on: {commit-msg: {}}}",
			"    - {id: format-staged, run-on: {pre-commit: {}}}",
			"    - {id: public-safety-range, run-on: {pre-push: {}}}",
			"    - {id: public-safety-tree, run-on: {pull-request: {}}}",
			"    - {id: public-safety-message, run-on: {pull-request: {}}}",
			"",
		}, "\n"),
		".husky/commit-msg": hook("commit-msg"),
		".husky/pre-commit": hook("pre-commit"),
		".husky/pre-push":   hook("pre-push"),
		"scripts/public-safety/check-commit-message.sh": "exec public-safety.sh --surface commit --text x\n",
	}
}

func readFrom(declared map[string]string) publicsafety.ReadFile {
	return func(name string) ([]byte, error) {
		content, ok := declared[name]
		if !ok {
			return nil, fmt.Errorf("read %s: %w", name, errFake)
		}
		return []byte(content), nil
	}
}

func (w *world) Wiring() error { return publicsafety.CheckWiring(readFrom(declaration())) }

// Close stops every run still held.
func (w *world) Close() error {
	for index, cancel := range w.abandoned {
		cancel()
		<-w.ended[index]
	}
	return nil
}

var _ publicsafety.Driver = (*world)(nil)

func mustNot(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
