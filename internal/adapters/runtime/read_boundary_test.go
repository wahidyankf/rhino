package runtime_test

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The tree adapter is the read side every validator uses. These tests hold the
// reach of its package to the code: which functions may write, and which child
// processes they may start. The files are taken from the package directory, so
// a write moved into another file is still found. Each finder has a positive
// control.

// osWriteFunctions are the os calls that create, change, or remove a file.
func osWriteFunctions() map[string]bool {
	return map[string]bool{
		"Chmod": true, "Chown": true, "Chtimes": true, "Create": true, "CreateTemp": true,
		"Lchown": true, "Link": true, "Mkdir": true, "MkdirAll": true, "MkdirTemp": true,
		"OpenFile": true, "Remove": true, "RemoveAll": true, "Rename": true, "Symlink": true,
		"Truncate": true, "WriteFile": true,
	}
}

// readOnlyGitVerbs are the only Git subcommands the tree adapter may start.
// ls-files reads the index's tracked and ignored names for the environment
// vault rules; it lists names and reads no file content.
func readOnlyGitVerbs() map[string]bool {
	return map[string]bool{"diff": true, "log": true, "rev-parse": true, "ls-files": true}
}

// adapterScan records the functions it read and, per function, the os write
// calls it makes and the Git verb each exec.Command or exec.CommandContext call
// starts. A child that is not Git with a literal verb is "?".
type adapterScan struct {
	declared []string
	writes   map[string][]string
	gitVerbs map[string][]string
}

func functionName(decl *ast.FuncDecl) string {
	if decl.Recv == nil || len(decl.Recv.List) == 0 {
		return decl.Name.Name
	}
	receiver := decl.Recv.List[0].Type
	if star, ok := receiver.(*ast.StarExpr); ok {
		receiver = star.X
	}
	if ident, ok := receiver.(*ast.Ident); ok {
		return ident.Name + "." + decl.Name.Name
	}
	return decl.Name.Name
}

// gitVerb reads the subcommand of exec.Command("git", "-C", dir, verb, ...).
func gitVerb(args []ast.Expr) string {
	if len(args) < 4 {
		return "?"
	}
	program, ok := args[0].(*ast.BasicLit)
	if !ok || program.Value != `"git"` {
		return "?"
	}
	verb, ok := args[3].(*ast.BasicLit)
	if !ok {
		return "?"
	}
	text, err := strconv.Unquote(verb.Value)
	if err != nil {
		return "?"
	}
	return text
}

func newAdapterScan() adapterScan {
	return adapterScan{writes: map[string][]string{}, gitVerbs: map[string][]string{}}
}

// read adds one file's functions to the scan.
func (scan *adapterScan) read(t *testing.T, name string, source any) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, source, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	for _, decl := range file.Decls {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}
		owner := functionName(function)
		scan.declared = append(scan.declared, owner)
		ast.Inspect(function.Body, func(node ast.Node) bool {
			scan.record(owner, node)
			return true
		})
	}
}

// packageSources lists every non-test Go file of the package in directory,
// whatever its build constraints.
func packageSources(t *testing.T, directory string) []string {
	t.Helper()
	found, err := build.ImportDir(directory, 0)
	if err != nil {
		t.Fatalf("read the package in %s: %v", directory, err)
	}
	var files []string
	for _, name := range slices.Concat(found.GoFiles, found.CgoFiles, found.IgnoredGoFiles) {
		if !strings.HasSuffix(name, "_test.go") {
			files = append(files, name)
		}
	}
	return files
}

// scanPackage scans every non-test file of this package.
func scanPackage(t *testing.T) adapterScan {
	t.Helper()
	files := packageSources(t, ".")
	// Positive control: the directory holds sources, and the tree adapter is
	// among them, so a moved adapter cannot leave these tests reading nothing.
	scan := newAdapterScan()
	for _, name := range files {
		scan.read(t, name, nil)
	}
	isTreeMethod := func(owner string) bool { return strings.HasPrefix(owner, "DiskTree.") }
	if len(files) == 0 || !slices.ContainsFunc(scan.declared, isTreeMethod) {
		t.Fatalf("control: the package files %v hold no DiskTree method", files)
	}
	return scan
}

// record notes a disk write or a child command a call under the owner
// makes.
func (scan *adapterScan) record(owner string, node ast.Node) {
	call, found := node.(*ast.CallExpr)
	if !found {
		return
	}
	selector, found := call.Fun.(*ast.SelectorExpr)
	if !found {
		return
	}
	pkg, found := selector.X.(*ast.Ident)
	if !found {
		return
	}
	switch pkg.Name {
	case "os", "hostFiles":
		if osWriteFunctions()[selector.Sel.Name] {
			scan.writes[owner] = append(scan.writes[owner], selector.Sel.Name)
		}
	case "exec", "hostCommands":
		scan.recordStart(owner, selector.Sel.Name, call.Args)
	}
}

// recordStart notes the Git verb of a child the owner starts.
func (scan *adapterScan) recordStart(owner, starter string, args []ast.Expr) {
	switch {
	case starter == "Command":
		scan.gitVerbs[owner] = append(scan.gitVerbs[owner], gitVerb(args))
	case starter == "CommandContext" && len(args) > 0:
		scan.gitVerbs[owner] = append(scan.gitVerbs[owner], gitVerb(args[1:]))
	}
}

func namesOf(values map[string][]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func TestTreeAdapterScannerFindsWritesAndGitVerbsInASyntheticFile(t *testing.T) {
	t.Parallel()

	source := `package p

import (
	"os"
	"os/exec"
)

type DiskTree struct{ Dir string }

func (t *DiskTree) Bad() {
	_ = os.WriteFile("x", nil, 0o600)
	_ = exec.Command("git", "-C", t.Dir, "push").Run()
}

func Start(ctx context.Context) {
	_ = exec.CommandContext(ctx, "git", "-C", "d", "fetch").Run()
}
`
	scan := newAdapterScan()
	scan.read(t, "synthetic.go", source)
	if got := scan.gitVerbs["Start"]; len(got) != 1 || got[0] != "fetch" {
		t.Fatalf("control git verbs = %v, want [fetch] under Start", scan.gitVerbs)
	}
	if got := scan.writes["DiskTree.Bad"]; len(got) != 1 || got[0] != "WriteFile" {
		t.Fatalf("control writes = %v, want [WriteFile] under DiskTree.Bad", scan.writes)
	}
	if got := scan.gitVerbs["DiskTree.Bad"]; len(got) != 1 || got[0] != "push" {
		t.Fatalf("control git verbs = %v, want [push] under DiskTree.Bad", scan.gitVerbs)
	}
}

// TestPackageSourcesHoldEveryNonTestFileOfTheDirectory is the control of the
// file list: it holds production files and no test file, and it names a file a
// build constraint leaves out.
func TestPackageSourcesHoldEveryNonTestFileOfTheDirectory(t *testing.T) {
	t.Parallel()

	files := packageSources(t, ".")
	if !slices.Contains(files, "disk.go") || !slices.Contains(files, "mutation.go") {
		t.Errorf("package sources = %v, want disk.go and mutation.go among them", files)
	}
	if slices.ContainsFunc(files, func(name string) bool { return strings.HasSuffix(name, "_test.go") }) {
		t.Errorf("package sources = %v hold a test file", files)
	}
}

// TestTreeAdapterWritesOnlyInTheEnvironmentTransaction pins every function of
// the package that can change the disk. The tree only reads; each writer
// belongs to one named boundary, and a new writer must be added here
// deliberately.
func TestTreeAdapterWritesOnlyInTheEnvironmentTransaction(t *testing.T) {
	t.Parallel()

	scan := scanPackage(t)
	// Positive control: the environment transaction really writes.
	if len(scan.writes) == 0 {
		t.Fatal("control: the package shows no write call at all")
	}
	want := slices.Concat(
		// The environment store's transaction. finishStage removes the
		// transaction's own staging directory, and finishStagedFile removes its
		// own temporary file. The environmentRestore methods and
		// installEnvironmentFile are the restore and install steps.
		[]string{
			"environmentRestore.install", "environmentRestore.preserveExisting", "environmentRestore.rollback",
			"finishStage", "finishStagedFile", "installEnvironmentFile", "installEnvironmentFiles",
			"removeEnvironmentFiles", "restoreEnvironmentFiles", "stageEnvironmentFile",
		},
		// The adapter store's transaction.
		[]string{
			"DiskAdapterStore.Replace", "adapterInstall.exact", "adapterInstall.family", "adapterInstall.removeStale",
			"replaceAdapterEntries", "restoreAdapterEntries", "stageAdapterFile", "stageAdapterFiles", "uninstallAdapter",
		},
		// The mutation boundary.
		[]string{
			"DiskMutationRunner.ApplyIndex", "DiskMutationRunner.VerifyClean", "replaceWorkingFile", "syncChangedPath",
		},
		// The vault boundaries: attachment staging and the local file store.
		[]string{
			"BitwardenVault.AddAttachment", "BitwardenVault.ReadAttachment", "DiskVaultFileStore.Write", "prepareVaultTarget",
		},
		// The local-file reader, whose os.OpenFile call opens for reading only.
		[]string{"osLocalOpener.OpenLocal"},
	)
	slices.Sort(want)
	got := namesOf(scan.writes)
	if !slices.Equal(got, want) {
		t.Errorf("functions writing to disk = %v, want %v", got, want)
	}
	for owner := range scan.writes {
		if strings.HasPrefix(owner, "DiskTree.") {
			t.Errorf("%s writes to disk: %v", owner, scan.writes[owner])
		}
	}
}

// TestTreeAdapterStartsOnlyReadOnlyGitQueries pins the child processes the
// package starts: Git queries that read the index, a range, a ref, or a
// message, and the named functions that start anything else.
func TestTreeAdapterStartsOnlyReadOnlyGitQueries(t *testing.T) {
	t.Parallel()

	scan := scanPackage(t)
	// Positive control: the tree adapter does start Git queries.
	if len(scan.gitVerbs) == 0 {
		t.Fatal("control: the package starts no Git query at all")
	}
	var others []string
	for owner, verbs := range scan.gitVerbs {
		for _, verb := range verbs {
			switch {
			case verb == "?":
				others = append(others, owner)
			case !readOnlyGitVerbs()[verb]:
				t.Errorf("%s starts git %q, which is not a read-only query", owner, verb)
			}
		}
	}
	slices.Sort(others)
	// Each of these starts a declared gate, toolchain, or model child, the
	// Bitwarden CLI, or the mutation boundary's own Git.
	want := []string{
		"BitwardenVault.call", "DiskModelResolver.Resolve", "DiskToolchainRunner.Run", "OSLauncher.Launch", "gitRun",
	}
	if !slices.Equal(others, want) {
		t.Errorf("functions starting another child = %v, want %v", others, want)
	}
}
