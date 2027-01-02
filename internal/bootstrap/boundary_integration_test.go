// Integration level: this file reaches the real host, so the default build omits it (see .golangci.yml).

//go:build integration

package bootstrap_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// These tests hold the product's reach claims to the code. Each finder has a
// positive control: the same search must find a case that is certainly there,
// so a search that finds nothing is never mistaken for a broken search.

func TestValidatorCoresImportNoOperatingSystemProcessNetworkOrRawPackage(t *testing.T) {
	t.Parallel()

	root := moduleDirectory(t)
	sources := productSources(t, root)
	for _, core := range validatorCores(t, sources) {
		// Control: a core holds at least one source file, so the loop below
		// never passes on an empty directory.
		files := sourcesIn(sources, core)
		if len(files) == 0 {
			t.Fatalf("control: core %s holds no product source", core)
		}
		for _, file := range files {
			found := banned(importsOf(t, filepath.Join(root, filepath.FromSlash(file)), nil), isValidatorCoreForbidden)
			if len(found) != 0 {
				t.Errorf("%s imports %v", file, found)
			}
		}
	}
}

const modulePath = "github.com/wahidyankf/rhino"

// productCommand is the binary whose dependency graph is the whole product.
const productCommand = modulePath + "/cmd/rhino"

// The two path segments that name a core layer, in the current layout and in a
// context's own directory.
const (
	domainSegment      = "domain"
	applicationSegment = "application"
)

// coreDirectories returns the directories of the given sources that lie in a
// core layer: any directory under internal with a domain or application
// segment. Every validator runs through them.
func coreDirectories(sources []string) []string {
	var cores []string
	for _, source := range sources {
		directory := path.Dir(source)
		segments := strings.Split(directory, "/")
		if segments[0] == "internal" &&
			(slices.Contains(segments, domainSegment) || slices.Contains(segments, applicationSegment)) &&
			!slices.Contains(cores, directory) {
			cores = append(cores, directory)
		}
	}
	slices.Sort(cores)
	return cores
}

// validatorCores are the core directories the layout holds. Both core layers
// must be among them, so a renamed layer cannot leave the checks with nothing.
func validatorCores(t *testing.T, sources []string) []string {
	t.Helper()
	cores := coreDirectories(sources)
	for _, segment := range []string{domainSegment, applicationSegment} {
		if !slices.ContainsFunc(cores, func(core string) bool { return slices.Contains(strings.Split(core, "/"), segment) }) {
			t.Fatalf("control: the layout holds no %s directory, cores = %v", segment, cores)
		}
	}
	return cores
}

// sourcesIn returns the sources directly in directory.
func sourcesIn(sources []string, directory string) []string {
	var files []string
	for _, source := range sources {
		if path.Dir(source) == directory {
			files = append(files, source)
		}
	}
	return files
}

// moduleDirectory is the directory holding go.mod, found upwards from this
// package, so these tests keep their meaning wherever they are kept.
func moduleDirectory(t *testing.T) string {
	t.Helper()
	directory, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolve the working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("no go.mod above this package")
		}
		directory = parent
	}
}

// productRoots hold every product source file, relative to the module.
func productRoots() []string {
	return []string{"cmd", "internal"}
}

// runtimeAdapter is the only directory allowed to start child processes.
const runtimeAdapter = "internal/adapters/runtime"

// productSources lists every non-test Go source file in the product roots,
// module-relative and slash-separated. Each root must hold one.
func productSources(t *testing.T, module string) []string {
	t.Helper()
	var files []string
	for _, root := range productRoots() {
		before := len(files)
		err := filepath.WalkDir(filepath.Join(module, root), func(name string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return nil
			}
			relative, err := filepath.Rel(module, name)
			if err != nil {
				return fmt.Errorf("relate %s to the module: %w", name, err)
			}
			files = append(files, filepath.ToSlash(relative))
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
		if len(files) == before {
			t.Fatalf("control: %s holds no product source", root)
		}
	}
	return files
}

// TestProductSourceScanCoversEveryProductPackage holds the file scans to the
// binary: every module package it is built from has a scanned source, so a
// package moved out of the product roots cannot escape them.
func TestProductSourceScanCoversEveryProductPackage(t *testing.T) {
	t.Parallel()

	sources := productSources(t, moduleDirectory(t))
	var packages []string
	for _, imported := range dependencyGraph(t, productCommand) {
		if relative, own := strings.CutPrefix(imported, modulePath+"/"); own {
			packages = append(packages, relative)
		}
	}
	if len(packages) == 0 {
		t.Fatal("control: the product graph holds no module package")
	}
	for _, own := range packages {
		if len(sourcesIn(sources, own)) == 0 {
			t.Errorf("product package %s has no scanned source", own)
		}
	}
	for _, core := range validatorCores(t, sources) {
		if !slices.Contains(packages, core) {
			t.Errorf("core %s is not part of the product", core)
		}
	}
}

func TestCoreDirectoriesAreTakenFromTheLayout(t *testing.T) {
	t.Parallel()

	got := coreDirectories([]string{
		"cmd/rhino/main.go", "internal/domain/a.go", "internal/application/b.go", "internal/application/config/c.go",
		"internal/gate/domain/d.go", "internal/gate/application/e.go", "internal/gate/application/f.go",
		"internal/gate/adapters/outbound/g.go", "internal/platform/cli/h.go", "internal/domainish/i.go",
	})
	want := []string{
		"internal/application", "internal/application/config", "internal/domain",
		"internal/gate/application", "internal/gate/domain",
	}
	if !slices.Equal(got, want) {
		t.Errorf("core directories = %v, want %v", got, want)
	}
}

// dependencyGraph lists every package the named packages depend on, the
// standard library included, through the go tool's own resolution.
func dependencyGraph(t *testing.T, packages ...string) []string {
	t.Helper()
	args := append([]string{"list", "-deps", "-f", "{{.ImportPath}}"}, packages...)
	output, err := exec.CommandContext(t.Context(), "go", args...).Output()
	if err != nil {
		t.Fatalf("go list -deps %v: %v", packages, err)
	}
	return strings.Fields(string(output))
}

func TestValidatorCoreDependencyGraphStartsNoProcessAndOpensNoSocket(t *testing.T) {
	t.Parallel()

	directories := validatorCores(t, productSources(t, moduleDirectory(t)))
	cores := make([]string, 0, len(directories))
	for _, core := range directories {
		cores = append(cores, modulePath+"/"+core)
	}
	graph := dependencyGraph(t, cores...)
	if found := banned(graph, isProcess); len(found) != 0 {
		t.Errorf("validator cores depend on %v", found)
	}
	if found := banned(graph, isNetwork); len(found) != 0 {
		t.Errorf("validator cores depend on %v", found)
	}
	// Positive control: the product graph does start processes, so the same
	// finder must see os/exec there.
	product := dependencyGraph(t, productCommand)
	if found := banned(product, isProcess); len(found) != 1 || found[0] != "os/exec" {
		t.Fatalf("control: product graph process packages = %v, want [os/exec]", found)
	}
}

func TestProductDependencyGraphHasNoNetworkPackage(t *testing.T) {
	t.Parallel()

	product := dependencyGraph(t, productCommand)
	if found := banned(product, isNetwork); len(found) != 0 {
		t.Errorf("the rhino binary depends on %v, so it can open a socket", found)
	}
}

func TestProductSourcesImportNoNetworkUnsafeOrCgo(t *testing.T) {
	t.Parallel()

	root := moduleDirectory(t)
	for _, path := range productSources(t, root) {
		if found := banned(importsOf(t, filepath.Join(root, path), nil), func(p string) bool {
			return isNetwork(p) || p == "unsafe" || p == "C" || p == "plugin"
		}); len(found) != 0 {
			t.Errorf("%s imports %v", path, found)
		}
	}
}

// TestSyscallIsConfinedToSignalAndPipeHandling pins the product files that may
// import syscall: the platform command line, for signal numbers and EPIPE, and the repository
// kernel's local-file reader, for an open that refuses a link and never blocks. Any other
// file importing it could make a raw socket call, so it must be reviewed here.
func TestSyscallIsConfinedToSignalAndPipeHandling(t *testing.T) {
	t.Parallel()

	var importers []string
	root := moduleDirectory(t)
	for _, path := range productSources(t, root) {
		if len(banned(importsOf(t, filepath.Join(root, path), nil), func(p string) bool { return p == "syscall" })) != 0 {
			importers = append(importers, path)
		}
	}
	want := []string{"internal/platform/cli/app.go", "internal/repository/adapters/outbound/localfile.go"}
	if strings.Join(importers, ",") != strings.Join(want, ",") {
		t.Errorf("product files importing syscall = %v, want %v", importers, want)
	}
}

func TestProcessSpawningStaysInTheRuntimeAdapter(t *testing.T) {
	t.Parallel()

	var importers []string
	root := moduleDirectory(t)
	for _, path := range productSources(t, root) {
		if len(banned(importsOf(t, filepath.Join(root, path), nil), func(p string) bool { return p == "os/exec" })) == 0 {
			continue
		}
		importers = append(importers, path)
	}
	// Positive control: the runtime adapter starts the gate, toolchain, and
	// adapter children, so the search must find it.
	if len(importers) == 0 {
		t.Fatal("control: no product source imports os/exec")
	}
	for _, path := range importers {
		if !strings.HasPrefix(path, runtimeAdapter+"/") {
			t.Errorf("%s imports os/exec outside the runtime adapter", path)
		}
	}
}

// TestPrimaryLocalFileIsReadThroughOneHelper pins the one product path to a linked worktree's primary checkout. One
// helper calls the primary read, and only the context list and harness generation and validation hold that helper.
// Harness validation passes it no fallback, which the local-overlay behaviours prove. The disk tree answers that read
// through the kernel's source, and it is the only caller of the source's primary read.
func TestPrimaryLocalFileIsReadThroughOneHelper(t *testing.T) {
	t.Parallel()

	for call, want := range map[string][]string{
		".ReadPrimaryLocalFile(": {"internal/application/localfile.go"},
		".ReadPrimaryRootFile(":  {"internal/adapters/runtime/disk_local.go"},
		"readDeclaredLocalFile(": {
			"internal/application/harness_local.go",
			"internal/application/localcontext.go",
			"internal/application/localfile.go",
		},
	} {
		var callers []string
		root := moduleDirectory(t)
		for _, path := range productSources(t, root) {
			text, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(text), call) {
				callers = append(callers, path)
			}
		}
		sort.Strings(callers)
		if strings.Join(callers, ",") != strings.Join(want, ",") {
			t.Errorf("product files holding %s = %v, want %v", call, callers, want)
		}
	}
}
