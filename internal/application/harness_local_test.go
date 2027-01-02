package application_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/bdd/world"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"

	"go.yaml.in/yaml/v3"

	"github.com/wahidyankf/rhino/internal/application"
)

// overlayTree adds the machine-local file boundary and the tracked-name query to the memory tree.
type overlayTree struct {
	*memoryTree

	localError   error
	tracked      []string
	trackedError error
}

func (t overlayTree) ReadLocalFile(name string) ([]byte, error) {
	if t.localError != nil {
		return nil, t.localError
	}
	text, ok := t.files[name]
	if !ok {
		return nil, application.ErrLocalFileMissing
	}
	return []byte(text), nil
}

func (t overlayTree) TrackedFiles() ([]string, error) { return t.tracked, t.trackedError }

// boundaryTree has the file boundary and cannot say what Git tracks.
type boundaryTree struct{ *memoryTree }

func (t boundaryTree) ReadLocalFile(string) ([]byte, error) {
	return nil, application.ErrLocalFileMissing
}

const overlayHead = `schema: rhino/repo-config/v2
harness:
  machine-local: {file: local.yml, example: example.yml}
  canonical:
    agents: {name: name, description: description, tier: tier, grants: capabilities, denials: denies, constraints: constraints}
  profiles:
`

const overlayProfile = `    - id: alpha
      instruction-adapter: {path: CLAUDE.md, route: "@{path}"}
      agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path}.", tier-fields: {model: model, effort: effort}}
`

func overlayRepository(configuration string) *memoryTree {
	tree := newMemoryTree("/root")
	tree.files["repo-config.yml"] = configuration
	tree.files["AGENTS.md"] = "Instruction"
	tree.files[".agents/agents/builder.md"] = "---\nname: builder\ndescription: Build\ntier: fast\n---\nBody"
	tree.files["example.yml"] = "agents: {}\n"
	return tree
}

func runOverlay(tree application.Tree, store application.AdapterStore, resolver application.ModelResolver, words ...string) platformcli.Outcome {
	return world.Execute(tree, words, nil, world.Ports{Adapters: store, Models: resolver})
}

// overlayGenerate and overlayValidate are the two harness leaves the overlay
// scenarios run.
func overlayGenerate() []string {
	return []string{"harness", "adapters", "generate"}
}

func overlayValidate() []string {
	return []string{"harness", "adapters", "validate"}
}

func TestHarnessLocalDeclarationRefusals(t *testing.T) {
	t.Parallel()

	adapter := func(extra string) string {
		return `    - id: alpha
      agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path}.", ` + extra + "}\n"
	}
	for name, testCase := range map[string]struct{ profile, want string }{
		"effort pinned without a field":     {adapter(`tier-fields: {model: model}`) + "      tiers: {fast: {model: m, effort: low}}\n", "pins an effort"},
		"empty-tier effort without a field": {adapter(`tier-fields: {model: model}, empty-tier: {effort: low}`), "empty-tier names an effort, but"},
		"empty-tier effort without a model": {adapter(`tier-fields: {model: model, effort-suffix: ":"}, empty-tier: {effort: low}`), "without a model"},
		"empty suffix":                      {adapter(`tier-fields: {model: model, effort-suffix: ""}`), "must be non-empty text on one line"},
		"suffix and effort":                 {adapter(`tier-fields: {model: model, effort: effort, effort-suffix: ":"}`), "both an effort field and an effort-suffix"},
		"suffix is not text":                {adapter(`tier-fields: {model: model, effort-suffix: [a]}`), "effort-suffix"},
		"effort is not text":                {adapter(`tier-fields: {model: model, effort: [a]}`), "names no effort"},
		"effort values empty":               {adapter(`tier-fields: {model: model, effort: effort}, effort-values: []`), "at least one non-empty effort"},
		"effort values not a list":          {adapter(`tier-fields: {model: model, effort: effort}, effort-values: low`), "effort values"},
		"effort values without a field":     {adapter(`tier-fields: {model: model}, effort-values: [low]`), "effort values without an effort field"},
		"unsupported is not a mapping":      {adapter(`tier-fields: {model: model}`) + "      unsupported: [grants]\n", "unsupported"},
		"unsupported route":                 {adapter(`tier-fields: {model: model}`) + "      unsupported: {routes: [body]}\n", "accepts only grants, denials, and constraints"},
		"unsupported without an agent":      {"    - id: alpha\n      unsupported: {grants: [network]}\n", "without an agent adapter"},
		"supported and unsupported":         {adapter(`tier-fields: {model: model}`) + "      supports: {grants: [network]}\n      unsupported: {grants: [network]}\n", "both supported and unsupported"},
		"reserved profile id":               {strings.Replace(adapter(`tier-fields: {model: model}`), "id: alpha", "id: tier", 1), "reserved"},
	} {
		outcome := runOverlay(overlayTree{memoryTree: overlayRepository(overlayHead + testCase.profile)}, nil, nil, overlayGenerate()...)
		if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, testCase.want) {
			t.Errorf("%s: outcome = %+v, want %q", name, outcome, testCase.want)
		}
	}
}

func TestHarnessKeysThatNeedTheLocalDeclarationStayUnknownWithoutIt(t *testing.T) {
	t.Parallel()

	head := strings.Replace(overlayHead, "  machine-local: {file: local.yml, example: example.yml}\n", "", 1)
	adapter := `    - id: alpha
      agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path}.", `
	for want, profile := range map[string]string{
		"unknown key `unsupported`":   adapter + "tier-fields: {model: model, effort: effort}}\n      unsupported: {grants: [network]}\n",
		"unknown key `effort-values`": adapter + "tier-fields: {model: model, effort: effort}, effort-values: [low]}\n",
		"unknown key `effort-suffix`": adapter + "tier-fields: {model: model, effort-suffix: \":\"}}\n",
	} {
		outcome := runOverlay(overlayTree{memoryTree: overlayRepository(head + profile)}, nil, nil, overlayGenerate()...)
		if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, want) {
			t.Errorf("outcome = %+v, want %q", outcome, want)
		}
	}
}

func TestHarnessLocalBindingRefusalsAndNotes(t *testing.T) {
	t.Parallel()

	profiles := overlayProfile + `    - id: plain
      instruction-adapter: {path: PLAIN.md, route: "@{path}"}
    - id: narrow
      agent-adapter: {path: ".narrow/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path}.", tier-fields: {model: model}, agents: []}
`
	tree := overlayRepository(overlayHead + profiles)
	tree.files["local.yml"] = "agent_tiers: {fast: {plain: {model: m}}}\n"
	outcome := runOverlay(overlayTree{memoryTree: tree}, nil, nil, overlayGenerate()...)
	if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, "declares no tier fields") {
		t.Fatalf("binding on a profile with no tier fields = %+v", outcome)
	}
	tree.files["local.yml"] = "agents: {builder: {narrow: {model: m}}}\n"
	outcome = runOverlay(overlayTree{memoryTree: tree}, &memoryHarnessStore{tree: tree}, nil, overlayGenerate()...)
	if outcome.ExitCode != 0 || !strings.Contains(outcome.Stderr, "its local binding has no effect") {
		t.Fatalf("binding on an agent the profile does not render = %+v", outcome)
	}
}

func TestHarnessLocalAgentWithoutATierTakesItsOwnBinding(t *testing.T) {
	t.Parallel()

	configuration := strings.Replace(overlayHead, " tier: tier,", "", 1) + overlayProfile
	tree := overlayRepository(configuration)
	tree.files[".agents/agents/builder.md"] = "---\nname: builder\ndescription: Build\n---\nBody"
	tree.files["local.yml"] = "agents: {builder: {alpha: {model: \"true\", effort: \"7\"}}}\n"
	outcome := runOverlay(overlayTree{memoryTree: tree}, &memoryHarnessStore{tree: tree}, nil, overlayGenerate()...)
	written := tree.files[".alpha/agents/builder.md"]
	if outcome.ExitCode != 0 || !strings.Contains(written, "model: \"true\"\n") || !strings.Contains(written, "effort: \"7\"\n") {
		t.Fatalf("outcome = %+v, adapter = %q", outcome, written)
	}
}

func TestHarnessLocalBoundaryFailures(t *testing.T) {
	t.Parallel()

	configuration := overlayHead + overlayProfile
	check := func(name string, outcome platformcli.Outcome, want string) {
		t.Helper()
		if outcome.ExitCode == 0 || !strings.Contains(outcome.Stderr, want) {
			t.Errorf("%s: outcome = %+v, want %q", name, outcome, want)
		}
	}
	check("generate without a boundary",
		runOverlay(overlayRepository(configuration), nil, nil, overlayGenerate()...), "no machine-local file boundary")
	check("validate without a boundary",
		runOverlay(overlayRepository(configuration), nil, nil, overlayValidate()...), "no machine-local file boundary")
	check("validate without tracked names",
		runOverlay(boundaryTree{overlayRepository(configuration)}, nil, nil, overlayValidate()...), "which files Git tracks")
	check("validate when Git fails",
		runOverlay(overlayTree{memoryTree: overlayRepository(configuration), trackedError: errors.New("not a repository")}, nil, nil, overlayValidate()...),
		"not a repository")
	check("example that cannot be read",
		runOverlay(overlayTree{memoryTree: overlayRepository(configuration), localError: application.ErrLocalFileUnsafe}, nil, nil, overlayValidate()...),
		"example.yml: invalid-example: must be a regular file")
	broken := overlayRepository(configuration)
	broken.files["example.yml"] = "unknown: 1\n"
	check("example with an unknown key",
		runOverlay(overlayTree{memoryTree: broken}, nil, nil, overlayValidate()...), "invalid-example: unknown: unknown key")
	check("context declaration that is unusable",
		runOverlay(overlayTree{memoryTree: overlayRepository("context: 7\n" + configuration)}, nil, nil, overlayValidate()...),
		"context must be a mapping")
	context := overlayRepository(configuration + "context: {file: c.yml, example: c.example.yml}\n")
	check("context example that is absent",
		runOverlay(overlayTree{memoryTree: context}, nil, nil, overlayValidate()...), "c.example.yml: missing-example")
}

func TestHarnessLocalModelResolution(t *testing.T) {
	t.Parallel()

	configuration := overlayHead + `    - id: alpha
      agent-adapter: {path: ".alpha/agents/{name}.md", format: front-matter, route-field: body, route: "Read {path}.", tier-fields: {model: model, effort: effort}}
      tiers: {fast: {model-resolve: {command: [./models], pattern: "model-*", fallback: model-1}, effort: low}}
`
	tree := overlayRepository(configuration)
	tree.files[".alpha/agents/provenance.json"] = `{"schemaVersion":1,"sources":[],"resolvedModels":{"fast":"model-7"}}`
	tree.files["local.yml"] = "agents: {builder: {alpha: {model: private}}}\n"
	resolver := &stubModelResolver{}
	outcome := runOverlay(overlayTree{memoryTree: tree}, &memoryHarnessStore{tree: tree}, resolver, overlayGenerate()...)
	provenance := tree.files[".alpha/agents/provenance.json"]
	if outcome.ExitCode != 0 || len(resolver.launches) != 0 || !strings.Contains(provenance, "model-7") || strings.Contains(provenance, "private") {
		t.Fatalf("outcome = %+v, launches = %v, provenance = %q", outcome, resolver.launches, provenance)
	}
}

func TestHarnessLocalPruningTrustsOnlyAReadableCatalog(t *testing.T) {
	t.Parallel()

	configuration := overlayHead + `    - id: nested
      agent-adapter: {path: ".agents/agents/{name}/AGENT.md", format: front-matter, route-field: body, route: "Read {path}."}
`
	// Only a catalog that reads as RHINO's own records anything. Another file there is not overwritten either.
	for name, testCase := range map[string]struct {
		catalog string
		exit    int
	}{
		"not JSON":       {"{", 2},
		"another schema": {`{"schemaVersion":2,"sources":[]}`, 2},
		"no sources":     {`{"schemaVersion":1}`, 2},
		"hostile name":   {`{"schemaVersion":1,"sources":[{"id":"agent/.."},{"id":"agent/a/b"},{"id":"skill/hand"},{"id":"agent/"}]}`, 0},
	} {
		tree := overlayRepository(configuration)
		tree.files[".agents/agents/hand/AGENT.md"] = "written by hand"
		tree.files[".agents/agents/catalog.json"] = testCase.catalog
		store := &memoryHarnessStore{tree: tree}
		outcome := runOverlay(overlayTree{memoryTree: tree}, store, nil, overlayGenerate()...)
		if outcome.ExitCode != testCase.exit || len(store.last.Removals) != 0 || (testCase.exit != 0 && len(store.last.Files) != 0) {
			t.Errorf("%s: outcome = %+v, transaction = %+v", name, outcome, store.last)
		}
	}
	tree := overlayRepository(configuration)
	tree.files["local.yml"] = ""
	outcome := runOverlay(overlayTree{memoryTree: tree, tracked: []string{".agents/agents/x/AGENT.md", ".agents/agents/builder.md", ".agents/agents/x/other.md", ".agents/agents/catalog.json"}},
		nil, nil, overlayValidate()...)
	for _, want := range []string{".agents/agents/x/AGENT.md: tracked-adapter", ".agents/agents/catalog.json: tracked-adapter"} {
		if !strings.Contains(outcome.Stderr, want) {
			t.Errorf("validate = %+v, want %q", outcome, want)
		}
	}
	for _, unwanted := range []string{"builder.md: tracked", "other.md: tracked"} {
		if strings.Contains(outcome.Stderr, unwanted) {
			t.Errorf("validate = %+v, must not report %q", outcome, unwanted)
		}
	}
}

// Every local model reaches a harness as one front-matter scalar, so a YAML parser must read back the same text,
// not a comment, a mapping, a tag, a boolean, or a number.
func TestHarnessLocalModelsReadBackThroughAYAMLParser(t *testing.T) {
	t.Parallel()

	models := []string{
		"example-provider/example-model", "example-provider/example-model#high", "example-model:high",
		"example-provider/example-model:off", "a: b", "a #b", "x:", "[x]", "{x}", "*x", "&x", "!x", "%x", "@x", "|x", ">x",
		"'x", "\"x", "- x", "? x", "~", "null", "NULL", "True", "off", "On", "y", "N", "123", "1.5", "1e3", "0x1F", ".inf",
		"2026-01-01", "café", "a<b>&c",
	}
	for _, model := range models {
		tree := overlayRepository(overlayHead + overlayProfile)
		quoted, err := yaml.Marshal(map[string]any{"agents": map[string]any{
			"builder": map[string]any{"alpha": map[string]any{"model": model, "effort": model}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		tree.files["local.yml"] = string(quoted)
		outcome := runOverlay(overlayTree{memoryTree: tree}, &memoryHarnessStore{tree: tree}, nil, overlayGenerate()...)
		if outcome.ExitCode != 0 {
			t.Errorf("%q: outcome = %+v", model, outcome)
			continue
		}
		parts := strings.SplitN(tree.files[".alpha/agents/builder.md"], "---\n", 3)
		var front map[string]any
		if err := yaml.Unmarshal([]byte(parts[1]), &front); err != nil {
			t.Errorf("%q: front matter does not parse: %v", model, err)
			continue
		}
		if front["model"] != model || front["effort"] != model {
			t.Errorf("%q: front matter reads model %#v effort %#v", model, front["model"], front["effort"])
		}
	}
}

func TestHarnessLocalMarkerSurfacesSkipMachineLocalPaths(t *testing.T) {
	t.Parallel()

	tree := overlayRepository(overlayHead + overlayProfile + "  marker-surfaces: [\".alpha/**\"]\n")
	tree.files[".alpha/agents/removed.md"] = "<!-- rhino generated -->\n"
	outcome := runOverlay(overlayTree{memoryTree: tree}, nil, nil, overlayValidate()...)
	if strings.Contains(outcome.Stderr, "stale-marker") {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestHarnessRefusesAnUnusableLocalDeclaration(t *testing.T) {
	t.Parallel()

	tree := overlayRepository("schema: rhino/repo-config/v2\nharness:\n  machine-local: {file: a/b, example: example.yml}\n  profiles: []\n")
	outcome := runOverlay(overlayTree{memoryTree: tree}, nil, nil, overlayValidate()...)
	if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, "harness.machine-local.file") {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestHarnessLocalStoreFailureIsRefused(t *testing.T) {
	t.Parallel()

	tree := overlayRepository(overlayHead + overlayProfile)
	store := &memoryHarnessStore{tree: tree, replaceError: errors.New("disk full")}
	outcome := runOverlay(overlayTree{memoryTree: tree}, store, nil, overlayGenerate()...)
	if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, "disk full") {
		t.Fatalf("outcome = %+v", outcome)
	}
}

// --local promises to touch no tracked file, so a run that cannot ask Git refuses before it writes.
func TestHarnessLocalGenerationRefusesWhenItCannotAskGit(t *testing.T) {
	t.Parallel()

	localOnly := append(append([]string(nil), overlayGenerate()...), "--local")
	tree := overlayRepository(overlayHead + overlayProfile)
	for name, testCase := range map[string]struct {
		tree application.Tree
		want string
	}{
		"no name query":      {boundaryTree{tree}, "this tree cannot answer"},
		"name query refused": {overlayTree{memoryTree: tree, trackedError: errors.New("git said no")}, "git said no"},
	} {
		store := &memoryHarnessStore{tree: tree}
		outcome := runOverlay(testCase.tree, store, nil, localOnly...)
		if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, "--local cannot tell which files Git tracks: ") ||
			!strings.Contains(outcome.Stderr, testCase.want) || len(store.last.Files) != 0 {
			t.Errorf("%s: outcome = %+v, wrote %v", name, outcome, store.last.Files)
		}
	}
}

// The marker scan must know which files are machine-local, so an unusable context declaration stops both commands.
func TestHarnessRefusesAnUnusableContextDeclaration(t *testing.T) {
	t.Parallel()

	tree := overlayRepository(overlayHead + overlayProfile + "context: {file: a/b, example: example.yml}\n")
	for _, words := range [][]string{overlayGenerate(), overlayValidate()} {
		outcome := runOverlay(overlayTree{memoryTree: tree}, nil, nil, words...)
		if outcome.ExitCode != 2 || !strings.Contains(outcome.Stderr, "context.file") {
			t.Errorf("%v: outcome = %+v", words, outcome)
		}
	}
}

// When every dispatched agent is left out, a translation that already wrote the dispatch field keeps its value, and
// an allow map nobody else wrote still denies every agent.
func TestHarnessEmptiedAllowMapKeepsATranslatedField(t *testing.T) {
	t.Parallel()

	head := strings.Replace(overlayHead, "constraints: constraints}", "constraints: constraints, dispatches: dispatches}", 1) +
		"    - id: alpha\n      unsupported: {grants: [network]}\n      agent-adapter:\n" +
		"        path: \".alpha/agents/{name}.md\"\n        format: front-matter\n        route-field: body\n" +
		"        route: \"Read {path}.\"\n"
	for name, testCase := range map[string]struct{ adapter, want string }{
		"held map key": {"        dispatches: {field: permission.task, format: allow-map}\n" +
			"        translations: [{when: no-dispatches, field: permission, entries: {task: ask}}]\n", "  task: ask\n"},
		"free map key": {"        dispatches: {field: permission.task, format: allow-map}\n" +
			"        translations: [{when: always, field: permission, entries: {read: allow}}]\n", "\"*\": deny\n"},
		"whole field": {"        dispatches: {field: task, format: allow-map}\n", "task:\n  \"*\": deny\n"},
	} {
		tree := overlayRepository(head + testCase.adapter)
		tree.files["AGENTS.md"] = "Instruction"
		tree.files[".agents/agents/builder.md"] = "---\nname: builder\ndescription: Build\ntier: fast\ndispatches:\n  - online\n---\nBody"
		tree.files[".agents/agents/online.md"] = "---\nname: online\ndescription: Look\ntier: fast\ncapabilities:\n  - network\n---\nBody"
		store := &memoryHarnessStore{tree: tree}
		outcome := runOverlay(overlayTree{memoryTree: tree}, store, nil, overlayGenerate()...)
		got := tree.files[".alpha/agents/builder.md"]
		if outcome.ExitCode != 0 || !strings.Contains(got, testCase.want) || strings.Contains(got, "online") {
			t.Errorf("%s: outcome = %+v, adapter = %q", name, outcome, got)
		}
	}
}
