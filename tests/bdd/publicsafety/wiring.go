package publicsafety

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const moduleRootPath = "../../../"

// ReadFile reads one of the repository's declarations, named from its root.
type ReadFile func(name string) ([]byte, error)

// RepositoryFile reads a declaration of this repository.
func RepositoryFile(name string) ([]byte, error) {
	content, err := os.ReadFile(moduleRootPath + name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return content, nil
}

// gatesOn returns the IDs of the gates declared on surface, in declared order.
// Two gates on one surface are ordered by where they appear.
func gatesOn(read ReadFile, surface string) ([]string, error) {
	content, err := read("repo-config.yml")
	if err != nil {
		return nil, err
	}
	var document struct {
		Gates struct {
			Entries []struct {
				ID    string               `yaml:"id"`
				RunOn map[string]yaml.Node `yaml:"run-on"`
			} `yaml:"entries"`
		} `yaml:"gates"`
	}
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("parse repo-config.yml: %w", err)
	}
	var gates []string
	for _, entry := range document.Gates.Entries {
		if _, declared := entry.RunOn[surface]; declared {
			gates = append(gates, entry.ID)
		}
	}
	return gates, nil
}

// dispatch checks that a hook stops on a failing gate and dispatches its own
// surface. A gate that reports without stopping is the one failure a gate
// cannot have.
func dispatch(read ReadFile, hook string) error {
	content, err := read(".husky/" + hook)
	if err != nil {
		return err
	}
	lines := strings.Split(string(content), "\n")
	if !slices.Contains(lines, "set -e") {
		return fmt.Errorf("the %s hook does not stop on a failing gate", hook)
	}
	at := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "exec ") })
	if at < 0 || !strings.Contains(lines[at], "gate run --surface "+hook) {
		return fmt.Errorf("the %s hook does not dispatch its own surface", hook)
	}
	return nil
}

// CheckWiring checks a repository's declaration: each hook dispatches its
// surface, the first gate of each surface is the expected one, and the message
// screen also runs at pull-request.
func CheckWiring(read ReadFile) error {
	first := map[string]string{
		"commit-msg": "commit-message",
		"pre-commit": "format-staged",
		prePush:      "public-safety-range",
		pullRequest:  "public-safety-tree",
	}
	for surface, expected := range first {
		gates, err := gatesOn(read, surface)
		if err != nil {
			return err
		}
		if len(gates) == 0 || gates[0] != expected {
			return fmt.Errorf("the first gate on %s is not %s: %v", surface, expected, gates)
		}
		if surface == pullRequest {
			if !slices.Contains(gates, "public-safety-message") {
				return fmt.Errorf("public-safety-message is not declared on %s", surface)
			}
			continue
		}
		if err := dispatch(read, surface); err != nil {
			return err
		}
	}
	return messageIsText(read)
}

// messageIsText checks that the message screen receives the message, not the
// path of Git's message file.
func messageIsText(read ReadFile) error {
	content, err := read("scripts/public-safety/check-commit-message.sh")
	if err != nil {
		return err
	}
	if strings.Contains(string(content), `surface commit --file "$1"`) {
		return errors.New("check-commit-message.sh screens Git's message path instead of the message")
	}
	return nil
}
