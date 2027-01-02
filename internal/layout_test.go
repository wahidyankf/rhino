package internal_test

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"
)

// The layout rules of internal. Every folder is platform, bdd, or a context. A
// context has domain, application, and adapters, and holds Go files only in
// domain, application, adapters/inbound, and adapters/outbound. An unknown
// folder fails. The checker is pure; layout_integration_test.go runs it over
// the real tree.

// legacyDirectory is one package directory of the layer-based layout that has
// not moved yet, with the layer whose rules it keeps until it does.
type legacyDirectory struct {
	dir   string
	layer layer
}

// legacyDirectories is the directories still outside the target layout. The
// list only shrinks: a listed directory that is gone, or that holds no product
// source, fails the layout test, and no new directory may be added to it.
func legacyDirectories() []legacyDirectory {
	return []legacyDirectory{
		{dir: "internal/adapters/cli", layer: layerInbound},
		{dir: "internal/adapters/runtime", layer: layerOutbound},
		{dir: "internal/application", layer: layerApplication},
		{dir: "internal/application/config", layer: layerApplication},
		{dir: "internal/bootstrap", layer: layerComposition},
		{dir: "internal/domain", layer: layerDomain},
	}
}

// moduleTree is what the layout checker needs of internal: every folder and
// every Go file, module-relative and slash-separated.
type moduleTree struct {
	folders []string
	files   []string
}

// holdsProduct reports whether directory holds a Go file that is not a test,
// directly in it or, with below set, anywhere below it.
func (tree moduleTree) holdsProduct(directory string, below bool) bool {
	return slices.ContainsFunc(tree.files, func(file string) bool {
		inside := path.Dir(file) == directory || (below && strings.HasPrefix(file, directory+"/"))
		return inside && !strings.HasSuffix(file, "_test.go")
	})
}

// targetFolder reports whether the target layout names a folder below internal,
// whether or not a Go file may sit in it.
func targetFolder(folder string) bool {
	rest, found := strings.CutPrefix(folder, rulesDirectory+"/")
	if !found {
		return false
	}
	segments := strings.Split(rest, "/")
	if len(segments) == 1 {
		return segments[0] == "platform" || segments[0] == "bdd" || slices.Contains(contexts(), segments[0])
	}
	if placeOf(folder, nil).layer != layerNone {
		return true
	}
	// The two folders that only group others: bdd/steps and <context>/adapters.
	grouping := segments[1] == "steps" && segments[0] == "bdd" ||
		segments[1] == "adapters" && slices.Contains(contexts(), segments[0])
	return len(segments) == 2 && grouping
}

// legacyBreaches judges each entry of the legacy list against the tree.
func legacyBreaches(tree moduleTree, legacy []legacyDirectory) []string {
	var found []string
	for _, entry := range legacy {
		switch {
		case targetFolder(entry.dir):
			found = append(found, fmt.Sprintf(
				"legacy list names %s, which the target layout holds; remove it from the list", entry.dir))
		case !slices.Contains(tree.folders, entry.dir):
			found = append(found, fmt.Sprintf("legacy directory %s no longer exists; remove it from the list", entry.dir))
		case !tree.holdsProduct(entry.dir, false):
			found = append(found, fmt.Sprintf(
				"legacy directory %s holds no product source; remove it from the list", entry.dir))
		}
	}
	return found
}

// knownFolder reports whether a folder is in the target layout, on the legacy
// list, or the parent of a legacy directory.
func knownFolder(folder string, legacy []legacyDirectory) bool {
	return targetFolder(folder) || slices.ContainsFunc(legacy, func(entry legacyDirectory) bool {
		return entry.dir == folder || strings.HasPrefix(entry.dir, folder+"/")
	})
}

// fileBreaches reports each folder that holds a Go file the layout does not
// place there, once. The folder of these rules holds test files only.
func fileBreaches(tree moduleTree, legacy []legacyDirectory) []string {
	var found []string
	for _, file := range tree.files {
		folder := path.Dir(file)
		if folder == rulesDirectory && strings.HasSuffix(file, "_test.go") || placeOf(folder, legacy).layer != layerNone {
			continue
		}
		breach := fmt.Sprintf("folder %s holds Go files the layout does not place there", folder)
		if !slices.Contains(found, breach) {
			found = append(found, breach)
		}
	}
	return found
}

// layoutBreaches returns every layout rule the tree breaks.
func layoutBreaches(tree moduleTree, legacy []legacyDirectory) []string {
	found := legacyBreaches(tree, legacy)
	for _, folder := range tree.folders {
		if !knownFolder(folder, legacy) {
			found = append(found, fmt.Sprintf("unknown folder %s: it is not platform, bdd, a context, or on the legacy list",
				folder))
		}
	}
	found = append(found, fileBreaches(tree, legacy)...)
	for _, context := range contexts() {
		root := rulesDirectory + "/" + context
		if !slices.Contains(tree.folders, root) {
			continue
		}
		for _, part := range []string{"domain", "application", "adapters"} {
			if !tree.holdsProduct(root+"/"+part, true) {
				found = append(found, fmt.Sprintf("context %s holds no product source in %s", context, part))
			}
		}
	}
	return found
}

// treeOf builds the tree that holds the given Go files and extra folders, with
// every parent folder below internal.
func treeOf(files []string, folders ...string) moduleTree {
	tree := moduleTree{folders: nil, files: files}
	for _, file := range files {
		folders = append(folders, path.Dir(file))
	}
	for _, folder := range folders {
		for ; folder != rulesDirectory && folder != "."; folder = path.Dir(folder) {
			if !slices.Contains(tree.folders, folder) {
				tree.folders = append(tree.folders, folder)
			}
		}
	}
	slices.Sort(tree.folders)
	return tree
}

// wholeContext lists the Go files of a context that has all its parts.
func wholeContext(context string) []string {
	root := rulesDirectory + "/" + context
	return []string{root + "/domain/a.go", root + "/application/a.go", root + "/adapters/outbound/a.go"}
}

func TestLayoutBreachesAcceptTheTargetLayoutAndTheLegacyList(t *testing.T) {
	t.Parallel()
	files := slices.Concat(wholeContext("gate"), wholeContext("repository"), []string{
		"internal/gate/domain/plan/a.go", "internal/gate/adapters/inbound/a_test.go",
		"internal/platform/cli/a.go", "internal/platform/host/a.go",
		"internal/bdd/unit/a_test.go", "internal/bdd/integration/a_test.go", "internal/bdd/world/a.go",
		"internal/bdd/steps/environment/a.go", "internal/bdd/steps/environment/fakebw/a.go",
		"internal/arch_test.go", "internal/layout_test.go",
		"internal/domain/a.go", "internal/application/a.go", "internal/application/config/a.go",
		"internal/adapters/cli/a.go", "internal/adapters/runtime/a.go", "internal/adapters/store/a.go",
		"internal/bootstrap/a.go",
	})
	if found := layoutBreaches(treeOf(files), splitLayout()); len(found) != 0 {
		t.Errorf("unexpected breaches %q", found)
	}
}

// layoutCase is one synthetic tree and every breach it must report.
type layoutCase struct {
	name   string
	tree   moduleTree
	legacy []legacyDirectory
	want   []string
}

// unknownFolder is the breach of a folder the layout does not know.
func unknownFolder(folder string) string {
	return "unknown folder " + folder + ": it is not platform, bdd, a context, or on the legacy list"
}

// strayFiles is the breach of a folder whose Go files the layout does not place.
func strayFiles(folder string) string {
	return "folder " + folder + " holds Go files the layout does not place there"
}

// layoutCases lists one synthetic tree per layout rule.
func layoutCases() []layoutCase {
	application := []legacyDirectory{{dir: "internal/application", layer: layerApplication}}
	return []layoutCase{
		{
			"an unknown folder", treeOf([]string{"internal/widgets/a.go"}), nil,
			[]string{unknownFolder("internal/widgets"), strayFiles("internal/widgets")},
		},
		{
			"an unknown folder with no Go file", treeOf(nil, "internal/widgets"), nil,
			[]string{unknownFolder("internal/widgets")},
		},
		{
			"an unlisted directory below a legacy one",
			treeOf([]string{"internal/application/a.go", "internal/application/planted/a.go"}), application,
			[]string{unknownFolder("internal/application/planted"), strayFiles("internal/application/planted")},
		},
		{
			"an unlisted sibling of a legacy directory",
			treeOf([]string{"internal/adapters/runtime/a.go", "internal/adapters/extra/a.go"}),
			[]legacyDirectory{{dir: "internal/adapters/runtime", layer: layerOutbound}},
			[]string{unknownFolder("internal/adapters/extra"), strayFiles("internal/adapters/extra")},
		},
		{
			"a legacy directory outside the list", treeOf([]string{"internal/domain/a.go"}), nil,
			[]string{unknownFolder("internal/domain"), strayFiles("internal/domain")},
		},
		{
			"a product file beside the rules", treeOf([]string{"internal/planted.go"}), nil,
			[]string{strayFiles("internal")},
		},
		{
			"a folder the context does not have",
			treeOf(append(wholeContext("gate"), "internal/gate/helpers/a.go")), nil,
			[]string{unknownFolder("internal/gate/helpers"), strayFiles("internal/gate/helpers")},
		},
		{
			"Go files where a context holds none",
			treeOf(append(wholeContext("gate"), "internal/gate/a_test.go", "internal/gate/adapters/a.go")), nil,
			[]string{strayFiles("internal/gate"), strayFiles("internal/gate/adapters")},
		},
		{
			"a platform folder the layout does not name",
			treeOf([]string{"internal/platform/a.go", "internal/platform/clock/a.go"}), nil,
			[]string{
				unknownFolder("internal/platform/clock"), strayFiles("internal/platform"),
				strayFiles("internal/platform/clock"),
			},
		},
		{
			"Go files where bdd holds none",
			treeOf([]string{"internal/bdd/a.go", "internal/bdd/steps/a.go", "internal/bdd/other/a.go"}), nil,
			[]string{
				unknownFolder("internal/bdd/other"), strayFiles("internal/bdd"), strayFiles("internal/bdd/steps"),
				strayFiles("internal/bdd/other"),
			},
		},
		{
			"a context with parts missing", treeOf([]string{"internal/gate/application/a.go", "internal/gate/domain/a_test.go"}),
			nil,
			[]string{"context gate holds no product source in domain", "context gate holds no product source in adapters"},
		},
	}
}

// legacyCases lists one synthetic tree per way a legacy entry is stale.
func legacyCases() []layoutCase {
	application := []legacyDirectory{{dir: "internal/application", layer: layerApplication}}
	return []layoutCase{
		{
			"a listed directory that is gone", treeOf(nil), application,
			[]string{"legacy directory internal/application no longer exists; remove it from the list"},
		},
		{
			"a listed directory that holds only tests and subdirectories",
			treeOf([]string{"internal/application/a_test.go", "internal/application/config/a.go"}),
			[]legacyDirectory{
				{dir: "internal/application", layer: layerApplication},
				{dir: "internal/application/config", layer: layerApplication},
			},
			[]string{"legacy directory internal/application holds no product source; remove it from the list"},
		},
		{
			"a listed directory of the target layout", treeOf(wholeContext("gate")),
			[]legacyDirectory{{dir: "internal/gate/application", layer: layerApplication}},
			[]string{"legacy list names internal/gate/application, which the target layout holds; remove it from the list"},
		},
	}
}

func TestLayoutBreachesReportEachRule(t *testing.T) {
	t.Parallel()
	for _, c := range slices.Concat(layoutCases(), legacyCases()) {
		if found := layoutBreaches(c.tree, c.legacy); !slices.Equal(found, c.want) {
			t.Errorf("%s: breaches = %q, want %q", c.name, found, c.want)
		}
	}
}
