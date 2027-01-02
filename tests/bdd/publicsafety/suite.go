package publicsafety

import (
	"testing"

	"github.com/cucumber/godog"
)

// RunFeature runs every scenario of the feature against the driver that open
// builds for it, in strict mode. A skipped or missing scenario fails the run.
func RunFeature[D Driver](t *testing.T, open func() (D, error)) {
	t.Helper()
	parser := godog.TestSuite{Options: &godog.Options{Paths: []string{FeaturePath}, Strict: true}}
	features, err := parser.RetrieveFeatures()
	if err != nil {
		t.Fatal(err)
	}
	expected := 0
	for _, feature := range features {
		expected += len(feature.Pickles)
	}
	executed := 0
	status := godog.TestSuite{
		Name: "public-safety",
		ScenarioInitializer: func(scenarios *godog.ScenarioContext) {
			Initialize(scenarios, func() (Driver, error) {
				executed++
				return open()
			})
		},
		Options: &godog.Options{
			Format:   "progress",
			Paths:    []string{FeaturePath},
			Strict:   true,
			NoColors: true,
			TestingT: t,
		},
	}.Run()
	if status != 0 {
		t.Fatalf("public-safety suite exited %d", status)
	}
	if expected == 0 || executed != expected {
		t.Fatalf("executed %d scenarios; the feature holds %d", executed, expected)
	}
}
