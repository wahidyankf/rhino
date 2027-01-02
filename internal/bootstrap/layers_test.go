package bootstrap_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The dependency rule of the hexagonal layout. Every package directory of the
// module has exactly one layer, and each layer may import only the layers its
// rule names. The checker is pure: it reads parsed source and returns the
// breaches, so these unit tests drive it with synthetic files, and the
// integration test runs it over the real tree.

// moduleRoot is the import path every package of this module starts with.
const moduleRoot = "github.com/wahidyankf/rhino"

// layer names the architectural role of one package directory.
type layer string

const (
	layerNone        layer = ""
	layerDomain      layer = "domain"
	layerApplication layer = "application"
	layerInbound     layer = "inbound adapter"
	layerOutbound    layer = "outbound adapter"
	layerComposition layer = "composition root"
	layerEntry       layer = "entry"
	layerTool        layer = "tool entry"
	layerTestOnly    layer = "test-only"
	// The public-safety gate is a repository tool with its own core and adapter.
	layerGateEntry   layer = "gate entry"
	layerGateCore    layer = "gate core"
	layerGateAdapter layer = "gate adapter"
)

// layerRule gives a layer to a directory and everything below it. A rule with
// below set matches only directories strictly below dir: each of them is a
// package of its own in that layer, such as one adapter or one command.
type layerRule struct {
	dir   string
	below bool
	layer layer
}

// layerRules is ordered: the first rule that matches a directory decides it.
func layerRules() []layerRule {
	return []layerRule{
		{dir: "internal/domain", below: false, layer: layerDomain},
		{dir: "internal/application", below: false, layer: layerApplication},
		{dir: "internal/adapters/cli", below: false, layer: layerInbound},
		{dir: "internal/adapters", below: true, layer: layerOutbound},
		{dir: "internal/bootstrap", below: false, layer: layerComposition},
		{dir: "tests", below: false, layer: layerTestOnly},
		{dir: "cmd", below: true, layer: layerEntry},
		{dir: "scripts/release-archive", below: false, layer: layerTool},
		{dir: "scripts/public-safety", below: false, layer: layerGateEntry},
		{dir: "scripts/lib/publicsafety/host", below: false, layer: layerGateAdapter},
		{dir: "scripts/lib/publicsafety", below: false, layer: layerGateCore},
	}
}

// layerOf returns the layer of a module-relative package directory, or
// layerNone when no rule names it.
func layerOf(dir string) layer {
	for _, rule := range layerRules() {
		inside := strings.HasPrefix(dir, rule.dir+"/")
		if inside || (!rule.below && dir == rule.dir) {
			return rule.layer
		}
	}
	return layerNone
}

// allowedLayers lists the module layers a production file of owner may import.
func allowedLayers(owner layer) []layer {
	switch owner {
	case layerDomain:
		return []layer{layerDomain}
	case layerApplication, layerInbound, layerOutbound:
		return []layer{layerDomain, layerApplication}
	case layerComposition:
		return []layer{layerDomain, layerApplication, layerInbound, layerOutbound}
	case layerEntry:
		return []layer{layerComposition, layerInbound}
	case layerGateEntry:
		return []layer{layerGateCore, layerGateAdapter}
	case layerGateCore, layerGateAdapter:
		return []layer{layerGateCore}
	case layerTestOnly:
		return []layer{
			layerDomain, layerApplication, layerInbound, layerOutbound,
			layerComposition, layerEntry, layerTool, layerTestOnly,
			layerGateEntry, layerGateCore, layerGateAdapter,
		}
	case layerTool, layerNone:
		return nil
	default:
		return nil
	}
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

// coreLayer reports whether owner must stay free of host access and the clock.
func coreLayer(owner layer) bool {
	return owner == layerDomain || owner == layerApplication || owner == layerGateCore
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

// sourceFile is what the checker needs from one parsed Go file.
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
func breaches(file sourceFile) []string {
	owner := layerOf(file.dir)
	var found []string
	for _, ref := range file.imports {
		if reason := importBreach(file, owner, ref.path); reason != "" {
			found = append(found, fmt.Sprintf("%s:%d: %s", file.path, ref.line, reason))
		}
	}
	if file.test || !coreLayer(owner) {
		return found
	}
	for _, ref := range file.clock {
		found = append(found, fmt.Sprintf("%s:%d: %s package %s reads the clock through time.%s; take time from a port",
			file.path, ref.line, owner, file.dir, ref.name))
	}
	return found
}

// importBreach returns why one import of a file breaks the rule, or "" when it
// keeps it. Test files compose their own fixtures, so only production files
// are judged.
func importBreach(file sourceFile, owner layer, importPath string) string {
	if file.test {
		return ""
	}
	modules := allowedModules(owner)
	switch {
	case importPath == moduleRoot || strings.HasPrefix(importPath, moduleRoot+"/"):
		return moduleBreach(file, owner, strings.TrimPrefix(strings.TrimPrefix(importPath, moduleRoot), "/"))
	case standardLibrary(importPath):
		if coreLayer(owner) && hostPackage(importPath) {
			return fmt.Sprintf("%s package %s imports %s, which reaches the host", owner, file.dir, importPath)
		}
		return ""
	case owner == layerTestOnly || slices.Contains(modules, moduleOf(importPath, modules)):
		return ""
	default:
		return fmt.Sprintf("%s package %s imports third-party %s, which its layer does not allow", owner, file.dir, importPath)
	}
}

// moduleBreach returns why importing the module package at target breaks the
// rule of owner, or "" when the rule allows it.
func moduleBreach(file sourceFile, owner layer, target string) string {
	if slices.Contains(allowedLayers(owner), layerOf(target)) {
		return ""
	}
	return fmt.Sprintf("%s package %s imports %s, %s package", owner, file.dir, target,
		withArticle(layerName(layerOf(target))))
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

func mustParse(t *testing.T, name, src string) sourceFile {
	t.Helper()
	parsed, err := parseSource(name, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestLayerOfClassifiesEveryKnownDirectoryAndNoUnknownOne(t *testing.T) {
	t.Parallel()
	cases := []struct {
		dir  string
		want layer
	}{
		{"internal/domain", layerDomain},
		{"internal/domain/vocabulary", layerDomain},
		{"internal/application", layerApplication},
		{"internal/application/config", layerApplication},
		{"internal/adapters/cli", layerInbound},
		{"internal/adapters/runtime", layerOutbound},
		{"internal/adapters/config", layerOutbound},
		{"internal/bootstrap", layerComposition},
		{"cmd/rhino", layerEntry},
		{"scripts/release-archive", layerTool},
		{"scripts/public-safety", layerGateEntry},
		{"scripts/lib/publicsafety", layerGateCore},
		{"scripts/lib/publicsafety/host", layerGateAdapter},
		{"tests/bdd", layerTestOnly},
		{"tests/bdd/vault/fakebw/cmd/fakebw", layerTestOnly},
		{"internal/adapters", layerNone},
		{"cmd", layerNone},
		{"internal/widgets", layerNone},
		{"internal/domainish", layerNone},
		{"scripts/other", layerNone},
		{".", layerNone},
	}
	for _, c := range cases {
		if got := layerOf(c.dir); got != c.want {
			t.Errorf("layerOf(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
}

func TestBreachesAcceptTheLayoutTheRuleAllows(t *testing.T) {
	t.Parallel()
	allowed := map[string]string{
		"internal/domain/errors.go":          "package domain\nimport (\n\t\"fmt\"\n\t\"time\"\n)\nvar _ = fmt.Sprint\nvar _ time.Duration\n",
		"internal/application/x.go":          "package application\nimport (\n\t\"go.yaml.in/yaml/v3\"\n\t\"github.com/rivo/uniseg\"\n\t\"github.com/wahidyankf/rhino/internal/domain\"\n\t\"github.com/wahidyankf/rhino/internal/application/config\"\n)\n",
		"internal/application/config/c.go":   "package config\nimport \"go.yaml.in/yaml/v3\"\n",
		"internal/adapters/cli/app.go":       "package cli\nimport (\n\t\"os\"\n\t\"github.com/wahidyankf/rhino/internal/application\"\n)\n",
		"internal/adapters/runtime/disk.go":  "package runtime\nimport (\n\t\"os/exec\"\n\t\"time\"\n\t\"github.com/wahidyankf/rhino/internal/domain\"\n)\nvar _ = time.Now\n",
		"internal/bootstrap/bootstrap.go":    "package bootstrap\nimport (\n\t\"github.com/wahidyankf/rhino/internal/adapters/cli\"\n\t\"github.com/wahidyankf/rhino/internal/adapters/runtime\"\n)\n",
		"cmd/rhino/main.go":                  "package main\nimport (\n\t\"github.com/wahidyankf/rhino/internal/adapters/cli\"\n\t\"github.com/wahidyankf/rhino/internal/bootstrap\"\n)\n",
		"internal/domain/errors_test.go":     "package domain_test\nimport (\n\t\"os\"\n\t\"time\"\n\t\"github.com/wahidyankf/rhino/internal/adapters/runtime\"\n)\nvar _ = time.Now\n",
		"scripts/public-safety/main.go":      "package main\nimport (\n\t\"github.com/wahidyankf/rhino/scripts/lib/publicsafety\"\n\t\"github.com/wahidyankf/rhino/scripts/lib/publicsafety/host\"\n)\n",
		"scripts/lib/publicsafety/host/g.go": "package host\nimport (\n\t\"os/exec\"\n\t\"github.com/wahidyankf/rhino/scripts/lib/publicsafety\"\n)\n",
		"tests/bdd/steps.go":                 "package bdd\nimport (\n\t\"github.com/cucumber/godog\"\n\t\"github.com/wahidyankf/rhino/internal/application/config\"\n)\n",
	}
	for name, src := range allowed {
		if found := breaches(mustParse(t, name, src)); len(found) != 0 {
			t.Errorf("%s: unexpected breaches %v", name, found)
		}
	}
}

// forbiddenLayout is one synthetic file and the one breach it must report.
type forbiddenLayout struct {
	name, src, want string
}

// forbiddenLayouts lists one synthetic file per rule the layout forbids.
func forbiddenLayouts() []forbiddenLayout {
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
			"internal/application/clock.go:3: application package internal/application reads the clock through time.Now; take time from a port",
		},
		{
			"internal/application/up.go", "package application\nimport \"github.com/wahidyankf/rhino/internal/adapters/runtime\"\n",
			"internal/application/up.go:2: application package internal/application imports internal/adapters/runtime, an outbound adapter package",
		},
		{
			"internal/domain/up.go", "package domain\nimport \"github.com/wahidyankf/rhino/internal/application\"\n",
			"internal/domain/up.go:2: domain package internal/domain imports internal/application, an application package",
		},
		{
			"internal/adapters/cli/app.go", "package cli\nimport \"github.com/wahidyankf/rhino/internal/adapters/runtime\"\n",
			"internal/adapters/cli/app.go:2: inbound adapter package internal/adapters/cli imports internal/adapters/runtime, an outbound adapter package",
		},
		{
			"internal/adapters/runtime/x.go", "package runtime\nimport \"github.com/wahidyankf/rhino/internal/adapters/store\"\n",
			"internal/adapters/runtime/x.go:2: outbound adapter package internal/adapters/runtime imports internal/adapters/store, an outbound adapter package",
		},
		{
			"internal/adapters/runtime/y.go", "package runtime\nimport \"github.com/wahidyankf/rhino/internal/bootstrap\"\n",
			"internal/adapters/runtime/y.go:2: outbound adapter package internal/adapters/runtime imports internal/bootstrap, a composition root package",
		},
		{
			"cmd/rhino/main.go", "package main\nimport \"github.com/wahidyankf/rhino/internal/adapters/runtime\"\n",
			"cmd/rhino/main.go:2: entry package cmd/rhino imports internal/adapters/runtime, an outbound adapter package",
		},
		{
			"internal/application/kit.go", "package application\nimport \"github.com/wahidyankf/rhino/tests/bdd/vault\"\n",
			"internal/application/kit.go:2: application package internal/application imports tests/bdd/vault, a test-only package",
		},
		{
			"internal/application/new.go", "package application\nimport \"github.com/wahidyankf/rhino/internal/widgets\"\n",
			"internal/application/new.go:2: application package internal/application imports internal/widgets, an unclassified package",
		},
		{
			"internal/adapters/runtime/dep.go", "package runtime\nimport \"github.com/cucumber/godog\"\n",
			"internal/adapters/runtime/dep.go:2: outbound adapter package internal/adapters/runtime imports third-party github.com/cucumber/godog, which its layer does not allow",
		},
		{
			"scripts/release-archive/main.go", "package main\nimport \"github.com/wahidyankf/rhino/internal/domain\"\n",
			"scripts/release-archive/main.go:2: tool entry package scripts/release-archive imports internal/domain, a domain package",
		},
	}
}

// forbiddenGateLayouts lists one synthetic file per rule of the gate's layers.
func forbiddenGateLayouts() []forbiddenLayout {
	return []forbiddenLayout{
		{
			"scripts/lib/publicsafety/x.go", "package publicsafety\nimport \"os\"\n",
			"scripts/lib/publicsafety/x.go:2: gate core package scripts/lib/publicsafety imports os, which reaches the host",
		},
		{
			"internal/application/gate.go", "package application\nimport \"github.com/wahidyankf/rhino/scripts/lib/publicsafety\"\n",
			"internal/application/gate.go:2: application package internal/application imports scripts/lib/publicsafety, a gate core package",
		},
	}
}

func TestBreachesReportEachRuleTheLayoutForbids(t *testing.T) {
	t.Parallel()
	for _, c := range append(forbiddenLayouts(), forbiddenGateLayouts()...) {
		found := breaches(mustParse(t, c.name, c.src))
		if len(found) != 1 || found[0] != c.want {
			t.Errorf("%s: breaches = %q, want [%q]", c.name, found, c.want)
		}
	}
}

func TestParseSourceRefusesAFileThatIsNotGo(t *testing.T) {
	t.Parallel()
	if _, err := parseSource("internal/domain/broken.go", []byte("package\n")); err == nil {
		t.Fatal("a file that is not Go parsed without an error")
	}
}
