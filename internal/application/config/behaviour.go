package config

import (
	"fmt"
	"strings"
)

// BehaviourLevels returns the three levels a behaviour reference or exemption names.
func BehaviourLevels() []string {
	return []string{"unit", "integration", "e2e"}
}

// Behaviour is the declared policies.behaviour section: the corpus roots, the
// fixture directories, the whole-file globs a `*` reference may sit in, and the
// test-file globs of each level.
type Behaviour struct {
	Corpus    []string
	Fixtures  []string
	WholeFile []string
	Levels    map[string][]string
}

// Behaviour returns the declared policies.behaviour section. An omitted section
// is reported as undeclared; a malformed one is an error that names the field.
func (d *Document) Behaviour() (*Behaviour, bool, error) {
	raw, present := d.policies["behaviour"]
	if !present || raw == nil {
		return nil, false, nil
	}
	section, found := raw.(map[string]any)
	if !found {
		return nil, true, fmt.Errorf("%s: %w", Path, errPoliciesBehaviourMustBeA)
	}
	if unknown := unknownKeys(section, "corpus", "fixtures", "whole-file", "levels"); unknown != "" {
		return nil, true, fmt.Errorf("%s: %w `%s`", Path, errPoliciesBehaviourNamesUnknownKey, unknown)
	}
	behaviour := &Behaviour{Levels: map[string][]string{}}
	var err error
	if behaviour.Corpus, err = behaviourDirectories(section, "corpus", true); err != nil {
		return nil, true, err
	}
	if behaviour.Fixtures, err = behaviourDirectories(section, "fixtures", false); err != nil {
		return nil, true, err
	}
	if behaviour.WholeFile, err = behaviourItems(section, "whole-file", false); err != nil {
		return nil, true, err
	}
	if behaviour.Levels, err = behaviourLevels(section); err != nil {
		return nil, true, err
	}
	return behaviour, true, nil
}

// behaviourLevels reads the glob list each behaviour level declares.
func behaviourLevels(section map[string]any) (map[string][]string, error) {
	levels, found := section["levels"].(map[string]any)
	if !found {
		return nil, fmt.Errorf("%s: %w", Path, errPoliciesBehaviourLevelsNamesNo)
	}
	if unknown := unknownKeys(levels, BehaviourLevels()...); unknown != "" {
		return nil, fmt.Errorf("%s: %w `%s`", Path, errPoliciesBehaviourLevelsNamesUnknown, unknown)
	}
	decoded := make(map[string][]string, len(BehaviourLevels()))
	for _, level := range BehaviourLevels() {
		globs, err := behaviourItems(levels, level, true)
		if err != nil {
			return nil, err
		}
		decoded[level] = globs
	}
	return decoded, nil
}

// behaviourDirectories reads a list of repository-relative directories.
func behaviourDirectories(mapping map[string]any, key string, required bool) ([]string, error) {
	items, err := behaviourItems(mapping, key, required)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if !validRepositoryDirectory(item) {
			return nil, fmt.Errorf("%s: policies.behaviour.%s names `%s`, %w", Path, key, item, errWhichIsNotARepository)
		}
	}
	return items, nil
}

// behaviourItems reads one list of non-empty strings. A missing required key
// names the field; a missing optional key reads as an empty list.
func behaviourItems(mapping map[string]any, key string, required bool) ([]string, error) {
	raw, present := mapping[key]
	if !present || raw == nil {
		if required {
			return nil, fmt.Errorf("%s: %w.%s names no entry", Path, errPoliciesBehaviour, key)
		}
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: %w.%s must be a list", Path, errPoliciesBehaviour, key)
	}
	items := make([]string, 0, len(list))
	for _, item := range list {
		text, ok := item.(string)
		if !ok || strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("%s: %w.%s names an empty entry", Path, errPoliciesBehaviour, key)
		}
		items = append(items, text)
	}
	return items, nil
}
