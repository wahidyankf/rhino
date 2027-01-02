package publicsafety

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	"github.com/wahidyankf/rhino/tests/bdd/vault"
)

// expectation is what one of a step's calls has to say.
type expectation struct {
	call   Call
	says   string
	result Result
}

// scenario is the state one scenario carries.
type scenario struct {
	driver  Driver
	pending []expectation
	results []expectation
	held    Held
	second  Result
	ranges  rangeHistory
}

type scenarioKey struct{}

// WithDriver carries one scenario's driver through the godog context.
func WithDriver(ctx context.Context, driver Driver) context.Context {
	return context.WithValue(ctx, scenarioKey{}, &scenario{driver: driver})
}

func scenarioFrom(ctx context.Context) (*scenario, error) {
	current, ok := ctx.Value(scenarioKey{}).(*scenario)
	if !ok || current == nil {
		return nil, errors.New("no public-safety scenario in context")
	}
	return current, nil
}

// step adapts a handler of the scenario to godog's form.
func step(handler func(*scenario) error) func(context.Context) error {
	return func(ctx context.Context) error {
		current, err := scenarioFrom(ctx)
		if err != nil {
			return err
		}
		return handler(current)
	}
}

// Bindings returns every step the feature uses, each once.
func Bindings() []vault.Binding {
	bindings := []vault.Binding{
		{Pattern: `^it exits (\d)$`, Handler: exits},
	}
	for _, group := range [][]vault.Binding{pinBindings(), shapeBindings(), canaryBindings(), contentBindings(), rangeBindings()} {
		bindings = append(bindings, group...)
	}
	return bindings
}

// add plans one call and what its output has to say.
func (current *scenario) add(call Call, says string) {
	current.pending = append(current.pending, expectation{call: call, says: says, result: Result{Status: 0, Stdout: "", Stderr: ""}})
}

// runPending runs every planned call.
func runPending(current *scenario) error {
	if len(current.pending) == 0 {
		return errors.New("no call is planned")
	}
	for _, planned := range current.pending {
		result, err := current.driver.Run(planned.call)
		if err != nil {
			return err
		}
		planned.result = result
		current.results = append(current.results, planned)
	}
	current.pending = nil
	return nil
}

// each checks every result of the run.
func (current *scenario) each(check func(expectation) error) error {
	if len(current.results) == 0 {
		return errors.New("nothing has run")
	}
	for index, ran := range current.results {
		if err := check(ran); err != nil {
			return fmt.Errorf("run %d: %w\n%s", index+1, err, ran.result.Output())
		}
	}
	return nil
}

// wantStatus checks the exit status and what the output says.
func wantStatus(result Result, status int, says ...string) error {
	if result.Status != status {
		return fmt.Errorf("exit status %d, want %d\n%s", result.Status, status, result.Output())
	}
	for _, text := range says {
		if !strings.Contains(result.Output(), text) {
			return fmt.Errorf("the output does not say %q\n%s", text, result.Output())
		}
	}
	return nil
}

// absent checks that no value shows. It never prints one.
func absent(output string, values ...string) error {
	for index, value := range values {
		if strings.Contains(output, value) {
			return fmt.Errorf("the output discloses value %d, %d characters, not shown", index+1, len(value))
		}
	}
	return nil
}

func exits(ctx context.Context, status string) error {
	current, err := scenarioFrom(ctx)
	if err != nil {
		return err
	}
	want, err := strconv.Atoi(status)
	if err != nil {
		return err
	}
	return current.each(func(ran expectation) error { return wantStatus(ran.result, want, ran.says) })
}

// bind pairs a pattern with a handler of the scenario.
func bind(pattern string, handler func(*scenario) error) vault.Binding {
	return vault.Binding{Pattern: pattern, Handler: step(handler)}
}

// Initialize registers every step and gives each scenario the driver open builds.
func Initialize(scenarios *godog.ScenarioContext, open func() (Driver, error)) {
	scenarios.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		driver, err := open()
		if err != nil {
			return ctx, err
		}
		return WithDriver(ctx, driver), nil
	})
	scenarios.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		current, err := scenarioFrom(ctx)
		if err != nil {
			return ctx, err
		}
		return ctx, current.driver.Close()
	})
	for _, binding := range Bindings() {
		scenarios.Step(binding.Pattern, binding.Handler)
	}
}
