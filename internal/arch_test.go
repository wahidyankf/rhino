package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The dependency rules of the hexagonal layout. Every package directory of the
// module has one layer, a directory under internal also has a context, and each
// layer may import only what its rule names. The checker is pure: it reads
// parsed source and returns the breaches, so these unit tests drive it with
// synthetic files, and arch_integration_test.go runs it over the real tree.
//
// The rules for the target layout:
//
//  1. domain imports only its own domain and the domains of repository and
//     policy. No third party, no host package, no clock.
//  2. application adds its own domain and application and the applications of
//     repository and policy. Third party: yaml.v3 and uniseg only.
//  3. adapters/inbound and adapters/outbound import their own context's inner
//     layers, the inner layers of repository and policy, and platform. No
//     adapter imports another adapter.
//  4. A business context never imports another. repository imports no context.
//     policy may import repository.
//  5. platform imports only platform and the inner layers of repository and
//     policy.
//  6. cmd may import everything in the layout except internal/bdd. Only test
//     files and internal/bdd import internal/bdd.
//
// The step packages under internal/bdd are therefore test support: only tests
// import them, and the quick gate leaves them out of its coverage set. The
// checkers here enforce both.

// moduleRoot is the import path every package of this module starts with.
const moduleRoot = "github.com/wahidyankf/rhino"

// rulesDirectory holds these rules as test files, and no product source.
const rulesDirectory = "internal"

// stepsRoot holds the behaviour suites, their steps, and their world.
const stepsRoot = "internal/bdd"

// The two shared kernels. Every other context is a business context.
const (
	repositoryContext = "repository"
	policyContext     = "policy"
)

// contexts lists the bounded contexts of the target layout, the kernels first.
func contexts() []string {
	return []string{
		repositoryContext, policyContext,
		"gate", "behaviour", "markdown", "governance", "convention", "environment", "toolchain", "harness",
	}
}

func isKernel(context string) bool {
	return context == repositoryContext || context == policyContext
}

// layer names the architectural role of one package directory.
type layer string

const (
	layerNone        layer = ""
	layerDomain      layer = "domain"
	layerApplication layer = "application"
	layerInbound     layer = "inbound adapter"
	layerOutbound    layer = "outbound adapter"
	layerPlatform    layer = "platform"
	layerSteps       layer = "step"
	layerComposition layer = "composition root"
	layerEntry       layer = "entry"
	layerTool        layer = "tool entry"
	layerTestOnly    layer = "test-only"
	// The public-safety gate is a repository tool with its own core and adapter.
	layerGateEntry   layer = "gate entry"
	layerGateCore    layer = "gate core"
	layerGateAdapter layer = "gate adapter"
)

// place is where one package directory sits: its layer, its context when it has
// one, and whether the legacy list names it.
type place struct {
	layer   layer
	context string
	legacy  bool
}

// core reports whether the place must stay free of host access and the clock.
func (p place) core() bool {
	return p.layer == layerDomain || p.layer == layerApplication || p.layer == layerGateCore
}

// placeOf returns the place of a module-relative package directory. A legacy
// entry names one directory exactly, never what lies below it. A directory that
// nothing names has layerNone.
func placeOf(dir string, legacy []legacyDirectory) place {
	for _, entry := range legacy {
		if dir == entry.dir {
			return place{layer: entry.layer, context: "", legacy: true}
		}
	}
	if rest, found := strings.CutPrefix(dir, rulesDirectory+"/"); found {
		return internalPlace(strings.Split(rest, "/"))
	}
	return place{layer: outsideLayer(dir), context: "", legacy: false}
}

// internalPlace places the path segments of a directory below internal.
func internalPlace(segments []string) place {
	head, rest := segments[0], segments[1:]
	unplaced := place{layer: layerNone, context: "", legacy: false}
	switch {
	case head == "platform":
		if len(rest) > 0 && (rest[0] == "cli" || rest[0] == "host") {
			return place{layer: layerPlatform, context: "", legacy: false}
		}
	case head == "bdd":
		if isStepPlace(rest) {
			return place{layer: layerSteps, context: "", legacy: false}
		}
	case slices.Contains(contexts(), head):
		return place{layer: contextLayer(rest), context: head, legacy: false}
	}
	return unplaced
}

// isStepPlace reports whether the segments below internal/bdd name a suite, an
// area's steps, or the world.
func isStepPlace(rest []string) bool {
	if len(rest) == 0 {
		return false
	}
	if rest[0] == "steps" {
		return len(rest) > 1
	}
	return rest[0] == "unit" || rest[0] == "integration" || rest[0] == "world"
}

// contextLayer is the layer of the segments below a context's directory.
func contextLayer(rest []string) layer {
	switch {
	case len(rest) == 0:
		return layerNone
	case rest[0] == "domain":
		return layerDomain
	case rest[0] == "application":
		return layerApplication
	case rest[0] == "adapters" && len(rest) > 1:
		return adapterLayer(rest[1])
	default:
		return layerNone
	}
}

// adapterLayer is the layer of a folder below a context's adapters.
func adapterLayer(side string) layer {
	switch side {
	case "inbound":
		return layerInbound
	case "outbound":
		return layerOutbound
	default:
		return layerNone
	}
}

// outsideRule gives a layer to a directory outside internal and everything
// below it. A rule with below set matches only directories strictly below dir:
// each of them is a package of its own in that layer.
type outsideRule struct {
	dir   string
	below bool
	layer layer
}

// outsideLayer is the layer of a directory outside internal. The rules are
// ordered: the first that matches decides.
func outsideLayer(dir string) layer {
	for _, rule := range []outsideRule{
		{dir: "tests", below: false, layer: layerTestOnly},
		{dir: "cmd", below: true, layer: layerEntry},
		{dir: "scripts/build-release", below: false, layer: layerTool},
		{dir: "scripts/release-archive", below: false, layer: layerTool},
		{dir: "scripts/public-safety", below: false, layer: layerGateEntry},
		{dir: "scripts/lib/publicsafety/host", below: false, layer: layerGateAdapter},
		{dir: "scripts/lib/publicsafety", below: false, layer: layerGateCore},
	} {
		if strings.HasPrefix(dir, rule.dir+"/") || (!rule.below && dir == rule.dir) {
			return rule.layer
		}
	}
	return layerNone
}

// allowedLayers lists the module layers a production file of owner may import.
func allowedLayers(owner layer) []layer {
	inner := []layer{layerDomain, layerApplication}
	outer := []layer{layerDomain, layerApplication, layerInbound, layerOutbound, layerPlatform}
	switch owner {
	case layerDomain:
		return []layer{layerDomain}
	case layerApplication:
		return inner
	case layerInbound, layerOutbound, layerPlatform:
		return append(inner, layerPlatform)
	case layerComposition:
		return outer
	case layerEntry:
		return append(outer, layerComposition)
	case layerGateEntry:
		return []layer{layerGateCore, layerGateAdapter}
	case layerGateCore, layerGateAdapter:
		return []layer{layerGateCore}
	case layerSteps, layerTestOnly:
		return append(outer, layerSteps, layerComposition, layerEntry, layerTool, layerTestOnly,
			layerGateEntry, layerGateCore, layerGateAdapter)
	case layerTool, layerNone:
		return nil
	}
	return nil
}

// allows reports whether a production file of owner may import the module
// package at imported: its layer, and then its context.
func allows(owner, imported place, legacy []legacyDirectory) bool {
	if !slices.Contains(allowedLayers(owner.layer), imported.layer) {
		return false
	}
	inner := imported.layer == layerDomain || imported.layer == layerApplication
	switch {
	case owner.layer == layerEntry:
		return entryAllows(imported, legacy)
	case owner.layer == layerPlatform:
		return !inner || isKernel(imported.context)
	case inner && owner.context != "":
		return reaches(owner, imported)
	default:
		// A legacy directory has no context: while it is split up it may
		// reach every context.
		return true
	}
}

// reaches reports whether the context of owner may import the context of
// imported. Code in a context never imports a legacy directory.
func reaches(owner, imported place) bool {
	if imported.legacy {
		return false
	}
	return imported.context == owner.context || imported.context == repositoryContext ||
		(imported.context == policyContext && owner.context != repositoryContext)
}

// entryAllows is the rule of a command. It composes the whole target layout.
// While the legacy list still holds a composition root, a command reaches the
// legacy directories only through that root and the inbound adapter.
func entryAllows(imported place, legacy []legacyDirectory) bool {
	if imported.legacy && hasComposition(legacy) {
		return imported.layer == layerComposition || imported.layer == layerInbound
	}
	return true
}

func hasComposition(legacy []legacyDirectory) bool {
	return slices.ContainsFunc(legacy, func(entry legacyDirectory) bool { return entry.layer == layerComposition })
}

// allowsModule reports whether a production file of owner may import the
// third-party package at importPath. Step and test packages choose their own.
func allowsModule(owner layer, importPath string) bool {
	if owner == layerTestOnly || owner == layerSteps {
		return true
	}
	modules := allowedModules(owner)
	return slices.Contains(modules, moduleOf(importPath, modules))
}

// allowedModules lists the third-party modules a production file of owner may
// import. Both application modules are pure text libraries: YAML decoding of
// repo-config.yml and grapheme segmentation.
func allowedModules(owner layer) []string {
	if owner == layerApplication {
		return []string{"github.com/rivo/uniseg", "go.yaml.in/yaml/v3"}
	}
	return nil
}

// hostPackage reports whether a standard-library import reaches the host: the
// file system, processes, signals, sockets, raw memory, the runtime, or
// randomness. A core package receives all of these through a port.
func hostPackage(importPath string) bool {
	for _, family := range []string{
		"os", "net", "syscall", "runtime", "plugin", "unsafe", "database/sql",
		"io/ioutil", "path/filepath", "math/rand", "crypto/rand",
	} {
		if importPath == family || strings.HasPrefix(importPath, family+"/") {
			return true
		}
	}
	return false
}

// clockReads are the functions of package time that read or wait on the real
// clock. A core package takes time from a port instead.
func clockReads() []string {
	return []string{"Now", "Since", "Until", "Sleep", "After", "AfterFunc", "NewTimer", "NewTicker", "Tick"}
}

// importRef is one import of a source file.
type importRef struct {
	path string
	line int
}

// clockRef is one selector of a clock-reading function in package time.
type clockRef struct {
	name string
	line int
}

// sourceFile is what the checkers need from one parsed Go file.
type sourceFile struct {
	path    string
	dir     string
	test    bool
	imports []importRef
	clock   []clockRef
}

// parseSource parses one file named by its module-relative slash path.
// go/parser ignores build constraints, so every tagged file is read too.
func parseSource(name string, src []byte) (sourceFile, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return sourceFile{}, fmt.Errorf("parse %s: %w", name, err)
	}
	parsed := sourceFile{
		path:    name,
		dir:     path.Dir(name),
		test:    strings.HasSuffix(name, "_test.go"),
		imports: nil,
		clock:   nil,
	}
	timeNames := map[string]bool{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return sourceFile{}, fmt.Errorf("parse %s: import %s: %w", name, spec.Path.Value, err)
		}
		parsed.imports = append(parsed.imports, importRef{path: importPath, line: fset.Position(spec.Pos()).Line})
		if importPath == "time" {
			local := "time"
			if spec.Name != nil {
				local = spec.Name.Name
			}
			timeNames[local] = true
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		owner, ok := selector.X.(*ast.Ident)
		if ok && timeNames[owner.Name] && slices.Contains(clockReads(), selector.Sel.Name) {
			parsed.clock = append(parsed.clock, clockRef{name: selector.Sel.Name, line: fset.Position(selector.Pos()).Line})
		}
		return true
	})
	return parsed, nil
}

// standardLibrary reports whether an import path names a standard package: its
// first element holds no dot, unlike every module path.
func standardLibrary(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

// moduleOf returns the third-party module a non-standard import path belongs to,
// from the list allowed, or the import path itself when none matches.
func moduleOf(importPath string, allowed []string) string {
	for _, module := range allowed {
		if importPath == module || strings.HasPrefix(importPath, module+"/") {
			return module
		}
	}
	return importPath
}

// breaches returns every rule one file breaks, each naming the file and line.
func breaches(file sourceFile, legacy []legacyDirectory) []string {
	owner := placeOf(file.dir, legacy)
	var found []string
	for _, ref := range file.imports {
		if reason := importBreach(file, owner, ref.path, legacy); reason != "" {
			found = append(found, fmt.Sprintf("%s:%d: %s", file.path, ref.line, reason))
		}
	}
	if file.test || !owner.core() {
		return found
	}
	for _, ref := range file.clock {
		found = append(found, fmt.Sprintf("%s:%d: %s package %s reads the clock through time.%s; take time from a port",
			file.path, ref.line, owner.layer, file.dir, ref.name))
	}
	return found
}

// importBreach returns why one import of a file breaks the rule, or "" when it
// keeps it. Test files compose their own fixtures, so only production files
// are judged.
func importBreach(file sourceFile, owner place, importPath string, legacy []legacyDirectory) string {
	if file.test {
		return ""
	}
	switch {
	case importPath == moduleRoot || strings.HasPrefix(importPath, moduleRoot+"/"):
		return moduleBreach(file.dir, owner, strings.TrimPrefix(strings.TrimPrefix(importPath, moduleRoot), "/"), legacy)
	case standardLibrary(importPath):
		if owner.core() && hostPackage(importPath) {
			return fmt.Sprintf("%s package %s imports %s, which reaches the host", owner.layer, file.dir, importPath)
		}
		return ""
	case allowsModule(owner.layer, importPath):
		return ""
	default:
		return fmt.Sprintf("%s package %s imports third-party %s, which its layer does not allow",
			layerName(owner.layer), file.dir, importPath)
	}
}

// moduleBreach returns why importing the module package at target breaks the
// rule of the package at dir, or "" when the rule allows it.
func moduleBreach(dir string, owner place, target string, legacy []legacyDirectory) string {
	steps := target == stepsRoot || strings.HasPrefix(target, stepsRoot+"/")
	if steps && owner.layer != layerSteps {
		return fmt.Sprintf("%s package %s imports %s; only test files and %s import %s",
			layerName(owner.layer), dir, target, stepsRoot, stepsRoot)
	}
	imported := placeOf(target, legacy)
	if allows(owner, imported, legacy) {
		return ""
	}
	return fmt.Sprintf("%s package %s imports %s, %s package",
		layerName(owner.layer), dir, target, withArticle(layerName(imported.layer)))
}

// withArticle puts the indefinite article a reader expects before a noun.
func withArticle(noun string) string {
	if strings.ContainsRune("aeiou", rune(noun[0])) {
		return "an " + noun
	}
	return "a " + noun
}

// layerName renders a layer for a message, naming an unclassified one.
func layerName(value layer) string {
	if value == layerNone {
		return "unclassified"
	}
	return string(value)
}

// treeBreaches judges a whole tree: every package directory has a layer, and
// every file keeps its layer's rule. The directory of these rules holds test
// files only, so it needs no layer for them.
func treeBreaches(files []sourceFile, legacy []legacyDirectory) []string {
	var found []string
	unplaced := map[string]bool{}
	for _, file := range files {
		rules := file.dir == rulesDirectory && file.test
		if !rules && placeOf(file.dir, legacy).layer == layerNone && !unplaced[file.dir] {
			unplaced[file.dir] = true
			found = append(found, fmt.Sprintf("package directory %s has no layer", file.dir))
		}
		found = append(found, breaches(file, legacy)...)
	}
	return found
}

// coverageGaps judges the measured set of the quick gate: one -coverpkg that
// takes the measured list, which is every package but those a grep -Ev pattern
// drops. The pattern must keep every production package and drop every step
// package.
func coverageGaps(script string, production, steps []string) []string {
	if strings.Count(script, "-coverpkg=") != 1 || !strings.Contains(script, `-coverpkg="${measured}"`) {
		return []string{`coverage must be measured through one -coverpkg="${measured}"`}
	}
	found := regexp.MustCompile(`(?m)^measured=\$\(.*grep -Ev '([^']*)'`).FindStringSubmatch(script)
	if found == nil {
		return []string{"the measured list leaves out nothing through grep -Ev, so it measures the step packages"}
	}
	dropped, err := regexp.Compile(found[1])
	if err != nil {
		return []string{fmt.Sprintf("the measured list pattern %q does not compile: %v", found[1], err)}
	}
	var gaps []string
	for _, directory := range production {
		if dropped.MatchString(moduleRoot + "/" + directory) {
			gaps = append(gaps, "coverage leaves out the production package "+directory)
		}
	}
	for _, directory := range steps {
		if !dropped.MatchString(moduleRoot + "/" + directory) {
			gaps = append(gaps, "coverage measures the step package "+directory)
		}
	}
	return gaps
}

// stepDirectories names every kind of step package the layout holds.
func stepDirectories() []string {
	return []string{
		stepsRoot + "/unit", stepsRoot + "/integration", stepsRoot + "/world", stepsRoot + "/steps/gate",
		stepsRoot + "/steps/environment/fakebw",
	}
}

func mustParse(t *testing.T, name, src string) sourceFile {
	t.Helper()
	parsed, err := parseSource(name, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// importing renders a Go file of package p that imports each path, a path
// inside the module written from the module root.
func importing(paths ...string) string {
	var source strings.Builder
	source.WriteString("package p\n")
	for _, importPath := range paths {
		if strings.HasPrefix(importPath, "internal/") || strings.HasPrefix(importPath, "cmd/") ||
			strings.HasPrefix(importPath, "scripts/") || strings.HasPrefix(importPath, "tests/") {
			importPath = moduleRoot + "/" + importPath
		}
		source.WriteString("import " + strconv.Quote(importPath) + "\n")
	}
	return source.String()
}

// splitLayout is a fixed legacy list for the synthetic cases, so they keep
// their meaning while the real list shrinks. It holds the layer-based layout,
// and one second outbound adapter for the cases between two adapters.
func splitLayout() []legacyDirectory {
	return []legacyDirectory{
		{dir: "internal/domain", layer: layerDomain},
		{dir: "internal/application", layer: layerApplication},
		{dir: "internal/application/config", layer: layerApplication},
		{dir: "internal/adapters/cli", layer: layerInbound},
		{dir: "internal/adapters/runtime", layer: layerOutbound},
		{dir: "internal/adapters/store", layer: layerOutbound},
		{dir: "internal/bootstrap", layer: layerComposition},
	}
}

func TestPlaceOfClassifiesEveryKnownDirectoryAndNoUnknownOne(t *testing.T) {
	t.Parallel()
	cases := []struct {
		dir     string
		layer   layer
		context string
		legacy  bool
	}{
		{"internal/domain", layerDomain, "", true},
		{"internal/application", layerApplication, "", true},
		{"internal/application/config", layerApplication, "", true},
		{"internal/adapters/cli", layerInbound, "", true},
		{"internal/adapters/runtime", layerOutbound, "", true},
		{"internal/bootstrap", layerComposition, "", true},
		{"internal/repository/domain", layerDomain, "repository", false},
		{"internal/policy/application", layerApplication, "policy", false},
		{"internal/gate/domain/plan", layerDomain, "gate", false},
		{"internal/gate/adapters/inbound", layerInbound, "gate", false},
		{"internal/harness/adapters/outbound/disk", layerOutbound, "harness", false},
		{"internal/platform/cli", layerPlatform, "", false},
		{"internal/platform/host", layerPlatform, "", false},
		{"internal/bdd/unit", layerSteps, "", false},
		{"internal/bdd/integration", layerSteps, "", false},
		{"internal/bdd/world", layerSteps, "", false},
		{"internal/bdd/steps/environment/fakebw", layerSteps, "", false},
		{"cmd/rhino", layerEntry, "", false},
		{"scripts/build-release", layerTool, "", false},
		{"scripts/release-archive", layerTool, "", false},
		{"scripts/public-safety", layerGateEntry, "", false},
		{"scripts/lib/publicsafety", layerGateCore, "", false},
		{"scripts/lib/publicsafety/host", layerGateAdapter, "", false},
		{"tests/bdd", layerTestOnly, "", false},
		{"tests/bdd/vault/fakebw/cmd/fakebw", layerTestOnly, "", false},
		{"internal", layerNone, "", false},
		{"internal/adapters", layerNone, "", false},
		{"internal/adapters/config", layerNone, "", false},
		{"internal/domain/vocabulary", layerNone, "", false},
		{"internal/application/planted", layerNone, "", false},
		{"internal/platform", layerNone, "", false},
		{"internal/platform/clock", layerNone, "", false},
		{"internal/bdd", layerNone, "", false},
		{"internal/bdd/steps", layerNone, "", false},
		{"internal/gate", layerNone, "gate", false},
		{"internal/gate/adapters", layerNone, "gate", false},
		{"internal/gate/helpers", layerNone, "gate", false},
		{"cmd", layerNone, "", false},
		{"internal/widgets", layerNone, "", false},
		{"internal/domainish", layerNone, "", false},
		{"scripts/other", layerNone, "", false},
		{".", layerNone, "", false},
	}
	for _, c := range cases {
		want := place{layer: c.layer, context: c.context, legacy: c.legacy}
		if got := placeOf(c.dir, splitLayout()); got != want {
			t.Errorf("placeOf(%q) = %+v, want %+v", c.dir, got, want)
		}
	}
}

// allowedFiles lists synthetic files that keep every rule, legacy first.
func allowedFiles() map[string]string {
	return map[string]string{
		"internal/domain/errors.go": "package domain\nimport (\n\t\"fmt\"\n\t\"time\"\n)\n" +
			"var _ = fmt.Sprint\nvar _ time.Duration\n",
		"internal/application/x.go": importing("go.yaml.in/yaml/v3", "github.com/rivo/uniseg",
			"internal/domain", "internal/application/config", "internal/repository/domain", "internal/gate/application"),
		"internal/application/config/c.go": importing("go.yaml.in/yaml/v3"),
		"internal/adapters/cli/app.go":     importing("os", "internal/application", "internal/platform/cli"),
		"internal/adapters/runtime/disk.go": "package runtime\nimport (\n\t\"os/exec\"\n\t\"time\"\n\t\"" +
			moduleRoot + "/internal/domain\"\n\t\"" + moduleRoot + "/internal/platform/host\"\n)\nvar _ = time.Now\n",
		"internal/bootstrap/bootstrap.go": importing("internal/adapters/cli", "internal/adapters/runtime",
			"internal/gate/adapters/outbound", "internal/platform/cli"),
		"cmd/rhino/main.go": importing("internal/adapters/cli", "internal/bootstrap",
			"internal/gate/adapters/outbound", "internal/gate/application", "internal/platform/cli"),
		"internal/domain/errors_test.go": "package domain_test\nimport (\n\t\"os\"\n\t\"time\"\n\t\"" +
			moduleRoot + "/internal/adapters/runtime\"\n)\nvar _ = time.Now\n",
		"scripts/public-safety/main.go":      importing("scripts/lib/publicsafety", "scripts/lib/publicsafety/host"),
		"scripts/lib/publicsafety/host/g.go": importing("os/exec", "scripts/lib/publicsafety"),
		"tests/bdd/steps.go":                 importing("github.com/cucumber/godog", "internal/application/config"),
		"internal/gate/domain/x.go":          importing("fmt", "internal/repository/domain", "internal/policy/domain"),
		"internal/policy/domain/x.go":        importing("internal/repository/domain"),
		"internal/gate/application/x.go": importing("go.yaml.in/yaml/v3", "github.com/rivo/uniseg",
			"internal/gate/domain", "internal/repository/application", "internal/policy/application"),
		"internal/policy/application/x.go": importing("internal/repository/application", "internal/policy/domain"),
		"internal/gate/adapters/inbound/x.go": importing("os", "internal/gate/application",
			"internal/repository/domain", "internal/platform/cli"),
		"internal/gate/adapters/outbound/x.go": "package p\nimport (\n\t\"os/exec\"\n\t\"time\"\n\t\"" +
			moduleRoot + "/internal/platform/host\"\n)\nvar _ = time.Now\n",
		"internal/platform/cli/x.go": importing("os", "internal/platform/host", "internal/repository/domain",
			"internal/policy/application"),
		"internal/platform/host/x.go": importing("os", "syscall"),
		"internal/bdd/steps/gate/x.go": importing("github.com/cucumber/godog", "internal/gate/application",
			"internal/bdd/world"),
		"internal/gate/application/x_test.go": importing("internal/bdd/world", "internal/harness/application"),
		"internal/arch_test.go":               importing("internal/application"),
	}
}

func TestBreachesAcceptTheLayoutTheRulesAllow(t *testing.T) {
	t.Parallel()
	for name, src := range allowedFiles() {
		if found := treeBreaches([]sourceFile{mustParse(t, name, src)}, splitLayout()); len(found) != 0 {
			t.Errorf("%s: unexpected breaches %v", name, found)
		}
	}
}

// forbiddenLayout is one synthetic file and the one breach it must report.
type forbiddenLayout struct {
	name, src, want string
}

// layeredCases lists one synthetic file per rule the layer-based layout
// forbids.
func layeredCases() []forbiddenLayout {
	return []forbiddenLayout{
		{
			"internal/domain/planted.go", "package domain\nimport \"os\"\n",
			"internal/domain/planted.go:2: domain package internal/domain imports os, which reaches the host",
		},
		{
			"internal/domain/net.go", "package domain\nimport \"net/http\"\n",
			"internal/domain/net.go:2: domain package internal/domain imports net/http, which reaches the host",
		},
		{
			"internal/application/goos.go", "package application\nimport \"runtime\"\n",
			"internal/application/goos.go:2: application package internal/application imports runtime, which reaches the host",
		},
		{
			"internal/application/clock.go", "package application\nimport clock \"time\"\nvar now = clock.Now\n",
			"internal/application/clock.go:3: application package internal/application reads the clock through time.Now; " +
				"take time from a port",
		},
		{
			"internal/application/up.go", importing("internal/adapters/runtime"),
			"internal/application/up.go:2: application package internal/application imports internal/adapters/runtime, " +
				"an outbound adapter package",
		},
		{
			"internal/domain/up.go", importing("internal/application"),
			"internal/domain/up.go:2: domain package internal/domain imports internal/application, an application package",
		},
		{
			"internal/adapters/cli/app.go", importing("internal/adapters/runtime"),
			"internal/adapters/cli/app.go:2: inbound adapter package internal/adapters/cli imports " +
				"internal/adapters/runtime, an outbound adapter package",
		},
		{
			"internal/adapters/runtime/x.go", importing("internal/adapters/store"),
			"internal/adapters/runtime/x.go:2: outbound adapter package internal/adapters/runtime imports " +
				"internal/adapters/store, an outbound adapter package",
		},
		{
			"internal/adapters/runtime/y.go", importing("internal/bootstrap"),
			"internal/adapters/runtime/y.go:2: outbound adapter package internal/adapters/runtime imports " +
				"internal/bootstrap, a composition root package",
		},
		{
			"cmd/rhino/main.go", importing("internal/adapters/runtime"),
			"cmd/rhino/main.go:2: entry package cmd/rhino imports internal/adapters/runtime, an outbound adapter package",
		},
		{
			"cmd/rhino/core.go", importing("internal/application"),
			"cmd/rhino/core.go:2: entry package cmd/rhino imports internal/application, an application package",
		},
		{
			"internal/application/kit.go", importing("tests/bdd/vault"),
			"internal/application/kit.go:2: application package internal/application imports tests/bdd/vault, " +
				"a test-only package",
		},
		{
			"internal/application/new.go", importing("internal/widgets"),
			"internal/application/new.go:2: application package internal/application imports internal/widgets, " +
				"an unclassified package",
		},
		{
			"internal/adapters/runtime/dep.go", importing("github.com/cucumber/godog"),
			"internal/adapters/runtime/dep.go:2: outbound adapter package internal/adapters/runtime imports third-party " +
				"github.com/cucumber/godog, which its layer does not allow",
		},
		{
			"scripts/release-archive/main.go", importing("internal/domain"),
			"scripts/release-archive/main.go:2: tool entry package scripts/release-archive imports internal/domain, " +
				"a domain package",
		},
		{
			"scripts/build-release/main.go", importing("internal/domain"),
			"scripts/build-release/main.go:2: tool entry package scripts/build-release imports internal/domain, " +
				"a domain package",
		},
		{
			"scripts/lib/publicsafety/x.go", "package publicsafety\nimport \"os\"\n",
			"scripts/lib/publicsafety/x.go:2: gate core package scripts/lib/publicsafety imports os, which reaches the host",
		},
		{
			"scripts/lib/publicsafety/clock.go", "package publicsafety\nimport \"time\"\nvar now = time.Now\n",
			"scripts/lib/publicsafety/clock.go:3: gate core package scripts/lib/publicsafety reads the clock through " +
				"time.Now; take time from a port",
		},
		{
			"internal/application/gate.go", importing("scripts/lib/publicsafety"),
			"internal/application/gate.go:2: application package internal/application imports scripts/lib/publicsafety, " +
				"a gate core package",
		},
		{
			"cmd/rhino/script.go", importing("scripts/lib/publicsafety"),
			"cmd/rhino/script.go:2: entry package cmd/rhino imports scripts/lib/publicsafety, a gate core package",
		},
		{
			"cmd/rhino/dep.go", importing("go.yaml.in/yaml/v3"),
			"cmd/rhino/dep.go:2: entry package cmd/rhino imports third-party go.yaml.in/yaml/v3, which its layer " +
				"does not allow",
		},
	}
}

// innerCases lists one synthetic file per rule of a context's domain and
// application.
func innerCases() []forbiddenLayout {
	const gateDomain = ": domain package internal/gate/domain imports "
	const gateApplication = ": application package internal/gate/application imports "
	return []forbiddenLayout{
		{
			"internal/gate/domain/host.go", importing("path/filepath"),
			"internal/gate/domain/host.go:2" + gateDomain + "path/filepath, which reaches the host",
		},
		{
			"internal/gate/domain/clock.go", "package domain\nimport \"time\"\nvar since = time.Since\n",
			"internal/gate/domain/clock.go:3: domain package internal/gate/domain reads the clock through time.Since; " +
				"take time from a port",
		},
		{
			"internal/gate/application/clock.go", "package application\nimport \"time\"\nvar now = time.Now\n",
			"internal/gate/application/clock.go:3: application package internal/gate/application reads the clock " +
				"through time.Now; take time from a port",
		},
		{
			"internal/gate/domain/dep.go", importing("go.yaml.in/yaml/v3"),
			"internal/gate/domain/dep.go:2" + gateDomain + "third-party go.yaml.in/yaml/v3, which its layer does not allow",
		},
		{
			"internal/gate/domain/up.go", importing("internal/gate/application"),
			"internal/gate/domain/up.go:2" + gateDomain + "internal/gate/application, an application package",
		},
		{
			"internal/gate/domain/kernel.go", importing("internal/repository/application"),
			"internal/gate/domain/kernel.go:2" + gateDomain + "internal/repository/application, an application package",
		},
		{
			"internal/gate/domain/other.go", importing("internal/markdown/domain"),
			"internal/gate/domain/other.go:2" + gateDomain + "internal/markdown/domain, a domain package",
		},
		{
			"internal/gate/domain/legacy.go", importing("internal/domain"),
			"internal/gate/domain/legacy.go:2" + gateDomain + "internal/domain, a domain package",
		},
		{
			"internal/gate/application/other.go", importing("internal/harness/application"),
			"internal/gate/application/other.go:2" + gateApplication + "internal/harness/application, an application package",
		},
		{
			"internal/gate/application/down.go", importing("internal/gate/adapters/outbound"),
			"internal/gate/application/down.go:2" + gateApplication +
				"internal/gate/adapters/outbound, an outbound adapter package",
		},
		{
			"internal/gate/application/platform.go", importing("internal/platform/cli"),
			"internal/gate/application/platform.go:2" + gateApplication + "internal/platform/cli, a platform package",
		},
		{
			"internal/gate/application/dep.go", importing("github.com/cucumber/godog"),
			"internal/gate/application/dep.go:2" + gateApplication +
				"third-party github.com/cucumber/godog, which its layer does not allow",
		},
		{
			"internal/repository/domain/policy.go", importing("internal/policy/domain"),
			"internal/repository/domain/policy.go:2: domain package internal/repository/domain imports " +
				"internal/policy/domain, a domain package",
		},
		{
			"internal/policy/application/business.go", importing("internal/gate/domain"),
			"internal/policy/application/business.go:2: application package internal/policy/application imports " +
				"internal/gate/domain, a domain package",
		},
	}
}

// outerCases lists one synthetic file per rule of the adapters, platform, the
// command, and the step packages.
func outerCases() []forbiddenLayout {
	const inbound = ": inbound adapter package internal/gate/adapters/inbound imports "
	const outbound = ": outbound adapter package internal/gate/adapters/outbound imports "
	const platform = ": platform package internal/platform/cli imports "
	const onlyTests = "; only test files and internal/bdd import internal/bdd"
	return []forbiddenLayout{
		{
			"internal/gate/adapters/inbound/a.go", importing("internal/gate/adapters/outbound"),
			"internal/gate/adapters/inbound/a.go:2" + inbound + "internal/gate/adapters/outbound, an outbound adapter package",
		},
		{
			"internal/gate/adapters/outbound/a.go", importing("internal/gate/adapters/inbound"),
			"internal/gate/adapters/outbound/a.go:2" + outbound + "internal/gate/adapters/inbound, an inbound adapter package",
		},
		{
			"internal/gate/adapters/outbound/k.go", importing("internal/repository/adapters/outbound"),
			"internal/gate/adapters/outbound/k.go:2" + outbound +
				"internal/repository/adapters/outbound, an outbound adapter package",
		},
		{
			"internal/gate/adapters/outbound/o.go", importing("internal/markdown/application"),
			"internal/gate/adapters/outbound/o.go:2" + outbound + "internal/markdown/application, an application package",
		},
		{
			"internal/gate/adapters/outbound/l.go", importing("internal/application"),
			"internal/gate/adapters/outbound/l.go:2" + outbound + "internal/application, an application package",
		},
		{
			"internal/gate/adapters/outbound/d.go", importing("go.yaml.in/yaml/v3"),
			"internal/gate/adapters/outbound/d.go:2" + outbound +
				"third-party go.yaml.in/yaml/v3, which its layer does not allow",
		},
		{
			"internal/platform/cli/business.go", importing("internal/gate/application"),
			"internal/platform/cli/business.go:2" + platform + "internal/gate/application, an application package",
		},
		{
			"internal/platform/cli/legacy.go", importing("internal/application"),
			"internal/platform/cli/legacy.go:2" + platform + "internal/application, an application package",
		},
		{
			"internal/platform/cli/adapter.go", importing("internal/repository/adapters/outbound"),
			"internal/platform/cli/adapter.go:2" + platform +
				"internal/repository/adapters/outbound, an outbound adapter package",
		},
		{
			"internal/platform/cli/dep.go", importing("github.com/rivo/uniseg"),
			"internal/platform/cli/dep.go:2" + platform +
				"third-party github.com/rivo/uniseg, which its layer does not allow",
		},
		{
			"cmd/rhino/steps.go", importing("internal/bdd/world"),
			"cmd/rhino/steps.go:2: entry package cmd/rhino imports internal/bdd/world" + onlyTests,
		},
		{
			"internal/gate/application/steps.go", importing("internal/bdd/world"),
			"internal/gate/application/steps.go:2: application package internal/gate/application imports " +
				"internal/bdd/world" + onlyTests,
		},
		{
			"tests/bdd/steps.go", importing("internal/bdd/steps/gate"),
			"tests/bdd/steps.go:2: test-only package tests/bdd imports internal/bdd/steps/gate" + onlyTests,
		},
	}
}

func TestBreachesReportEachRuleTheLayoutForbids(t *testing.T) {
	t.Parallel()
	for _, c := range slices.Concat(layeredCases(), innerCases(), outerCases()) {
		found := breaches(mustParse(t, c.name, c.src), splitLayout())
		if len(found) != 1 || found[0] != c.want {
			t.Errorf("%s: breaches = %q, want [%q]", c.name, found, c.want)
		}
	}
}

func TestCommandReachesLegacyDirectoriesOnceNoLegacyCompositionRootRemains(t *testing.T) {
	t.Parallel()
	withoutRoot := []legacyDirectory{{dir: "internal/application", layer: layerApplication}}
	file := mustParse(t, "cmd/rhino/main.go", importing("internal/application"))
	if found := breaches(file, withoutRoot); len(found) != 0 {
		t.Errorf("breaches = %q, want none once cmd is the composition root", found)
	}
}

func TestTreeBreachesReportAPackageWithNoLayerAndProductSourceBesideTheRules(t *testing.T) {
	t.Parallel()
	files := []sourceFile{
		mustParse(t, "internal/widgets/a.go", "package widgets\n"),
		mustParse(t, "internal/widgets/b.go", "package widgets\n"),
		mustParse(t, "internal/planted.go", "package internal\n"),
		mustParse(t, "internal/arch_test.go", "package internal_test\n"),
	}
	want := []string{"package directory internal/widgets has no layer", "package directory internal has no layer"}
	if found := treeBreaches(files, splitLayout()); !slices.Equal(found, want) {
		t.Errorf("breaches = %q, want %q", found, want)
	}
}

func TestParseSourceRefusesAFileThatIsNotGo(t *testing.T) {
	t.Parallel()
	if _, err := parseSource("internal/domain/broken.go", []byte("package\n")); err == nil {
		t.Fatal("a file that is not Go parsed without an error")
	}
}

func TestCoverageGapsReportAMeasuredSetThatIsNotEveryProductionPackage(t *testing.T) {
	t.Parallel()
	script := func(pattern string) string {
		return "measured=$(printf '%s\\n' \"${packages}\" | grep -Ev '" + pattern + "' | paste -sd, -)\n" +
			"go test -coverpkg=\"${measured}\" ./...\n"
	}
	production := []string{"internal/gate/domain", "internal/bddish"}
	steps := []string{"internal/bdd/world"}
	cases := []struct {
		name, script string
		want         []string
	}{
		{"step packages alone left out", script("/internal/bdd(/|$)"), nil},
		{
			"a pattern that drops production too", script("/internal/bdd"),
			[]string{"coverage leaves out the production package internal/bddish"},
		},
		{
			"a pattern that drops no step package", script("/internal/none(/|$)"),
			[]string{"coverage measures the step package internal/bdd/world"},
		},
		{
			"a fixed coverage pattern", "go test -coverpkg=./internal/... ./...\n",
			[]string{`coverage must be measured through one -coverpkg="${measured}"`},
		},
		{
			"a list that drops nothing", "go test -coverpkg=\"${measured}\" ./...\n",
			[]string{"the measured list leaves out nothing through grep -Ev, so it measures the step packages"},
		},
	}
	for _, c := range cases {
		if got := coverageGaps(c.script, production, steps); !slices.Equal(got, c.want) {
			t.Errorf("%s: gaps = %q, want %q", c.name, got, c.want)
		}
	}
	if got := coverageGaps(script("("), production, steps); len(got) != 1 {
		t.Errorf("a pattern that does not compile reported %q", got)
	}
}
