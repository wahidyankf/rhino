// Environment vault rules: the checks that keep a repository's vault manifest
// honest, under environment.vault.
//
// Every rule is network-free and reads names only. The names come from two
// read-only Git queries, the tracked paths and the ignored paths. The one
// file body a rule reads is a tracked workflow, and only for its secret and
// variable references. No ignored file is ever opened.

package application

import (
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// vaultChecks runs the vault rules when a manifest is declared. An undeclared
// manifest checks nothing and changes nothing. It returns the findings, the
// number of declared files it inspected, and a refusal when a check could not run.
// The phases run in order: decode the manifest, read the Git names, check the
// manifest, derive and check the item names, check the ignored files and the
// templates, then read the workflows.
func vaultChecks(document *config.Document, tree Tree) ([]environmentFinding, int, *vaultFailure) {
	manifest, failure := vaultManifest(document)
	if failure != nil || manifest == nil {
		return nil, 0, failure
	}
	rules, failure := newVaultRules(manifest, tree)
	if failure != nil {
		return nil, 0, failure
	}
	rules.checkManifest()
	rules.checkItems()
	rules.checkIgnored()
	rules.checkTemplates()
	if failure := rules.checkGitHub(); failure != nil {
		return nil, 0, failure
	}
	return rules.findings(), rules.inspected, nil
}

// vaultManifest decodes environment.vault. A manifest that does not decode is a
// refusal, not a finding.
func vaultManifest(document *config.Document) (*config.VaultManifest, *vaultFailure) {
	manifest, err := document.Vault()
	if err != nil {
		return nil, &vaultFailure{code: repository.ConfigUnusable, message: "environment vault: " + err.Error()}
	}
	return manifest, nil
}

// newVaultRules reads the tracked and ignored names once. A tree without a Git
// name boundary, or a name query that fails, refuses the check; the rules
// it returns then hold no names, and are never nil.
func newVaultRules(manifest *config.VaultManifest, tree Tree) (*vaultRules, *vaultFailure) {
	rules := &vaultRules{
		manifest:  manifest,
		tree:      tree,
		tracked:   nil,
		ignored:   nil,
		found:     map[environmentFinding]bool{},
		names:     map[string]bool{},
		inspected: len(manifest.Entries) + len(manifest.Templates),
	}
	names, ok := tree.(gitNameTree)
	if !ok {
		return rules, nameRefusal("this tree has no Git name boundary")
	}
	tracked, err := names.TrackedFiles()
	if err != nil {
		return rules, nameRefusal(err.Error())
	}
	ignored, err := names.IgnoredFiles()
	if err != nil {
		return rules, nameRefusal(err.Error())
	}
	rules.tracked, rules.ignored = tracked, ignored
	return rules, nil
}

// findings returns the findings the run collected, in no particular order.
func (r *vaultRules) findings() []environmentFinding {
	out := make([]environmentFinding, 0, len(r.found))
	for finding := range r.found {
		out = append(out, finding)
	}
	return out
}

// vaultRules holds one run's manifest, its Git names, and the findings so far.
// Findings are a set, so a rule that fires twice for one path reports it once.
type vaultRules struct {
	manifest  *config.VaultManifest
	tree      Tree
	tracked   []string
	ignored   []string
	found     map[environmentFinding]bool
	names     map[string]bool
	owners    map[string][]int
	inspected int
}

func (r *vaultRules) flag(rule, path, key string) {
	r.found[environmentFinding{rule: rule, path: path, key: key, hasKey: key != ""}] = true
}

func (r *vaultRules) invalid(path string) {
	r.flag(ruleVaultManifestInvalid, path, "")
}

// checkManifest applies the shape rules that do not depend on Git: the
// provider, the server, the prefix, the environment set, every entry, and every
// template and GitHub declaration.
func (r *vaultRules) checkManifest() {
	vaultManifest := r.manifest
	if vaultManifest.Provider != vaultProvider {
		r.invalid("environment.vault.provider")
	}
	if !strings.HasPrefix(vaultManifest.Server, "https://") {
		r.invalid("environment.vault.server")
	}
	if !isPrefix(vaultManifest.Prefix) {
		r.invalid("environment.vault.prefix")
	}
	if !isDistinctKebab(vaultManifest.Environments) {
		r.invalid("environment.vault.environments")
	}
	for _, pattern := range vaultManifest.Patterns {
		if !validGlob(pattern) {
			r.flag(ruleVaultManifestInvalid, "environment.vault.patterns", pattern)
		}
	}
	r.checkEntries()
	r.checkGlobOverlaps()
	r.checkTemplateRows()
	if vaultManifest.GitHub != nil {
		r.checkGitHubDeclarations()
	}
}

// checkEntries checks each entry, then each path more than one entry
// claims.
func (r *vaultRules) checkEntries() {
	claims := map[string]int{}
	for index, entry := range r.manifest.Entries {
		r.checkEntry(entryLabel(index, entry), entry)
		if entry.Path != "" {
			claims[entry.Path]++
		}
	}
	for path, count := range claims {
		if count > 1 {
			r.invalid(path)
		}
	}
}

// checkEntry applies the rules of one entry's class and form, and the file mode
// when one is declared. Each class refuses every field it never reads.
func (r *vaultRules) checkEntry(label string, entry config.VaultEntry) {
	if entry.Mode != "" && !vaultFileMode.MatchString(entry.Mode) {
		r.invalid(label)
	}
	valid := false
	switch entry.Class {
	case classVault:
		r.checkVaultEntry(label, entry)
		return
	case "derived", "generated":
		valid = isReasonedGlob(entry) && entry.By != "" && onlyFields(entry, keyPath, "reason", "by")
	case "machine-local":
		valid = isReasonedGlob(entry) && onlyFields(entry, keyPath, "reason")
	}
	if !valid {
		r.invalid(label)
	}
}

// checkVaultEntry applies the rules of a vault entry: an exact path for a file
// or an env file, no path for a resident item, unique keys in an env entry, and
// only the fields its form reads.
func (r *vaultRules) checkVaultEntry(label string, entry config.VaultEntry) {
	valid := false
	switch entry.Form {
	case formEnv:
		valid = validEnvEntry(entry)
	case formFile:
		valid = validFileEntry(entry)
	case formResident:
		valid = validResidentEntry(entry)
	}
	if !valid {
		r.invalid(label)
	}
}

// checkGitHubDeclarations applies the shape rules of the GitHub block: every
// listed secret names a source and every listed name is non-empty.
func (r *vaultRules) checkGitHubDeclarations() {
	for _, glob := range r.manifest.GitHub.Workflows {
		if !validGlob(glob) {
			r.flag(ruleVaultManifestInvalid, "github.workflows", glob)
		}
	}
	for _, secret := range r.manifest.GitHub.Secrets {
		if secret.Name == "" || secret.Source.App == "" || secret.Source.Env == "" || secret.Source.Secret == "" {
			r.flag(ruleVaultManifestInvalid, "github.secrets", secret.Name)
		}
	}
	for _, variable := range r.manifest.GitHub.Variables {
		if variable.Name == "" {
			r.invalid("github.variables")
		}
	}
}

// checkItems derives every vault item name from the entries and checks it
// against the grammar: the closed environment set and kebab-case segments. A
// name two entries both derive is reported as a second claim on one name. A
// reference key names an item another entry owns, so it claims no name: it is
// checked against the owners instead.
func (r *vaultRules) checkItems() {
	r.owners = r.itemOwners()
	for index, entry := range r.manifest.Entries {
		if entry.Class != classVault {
			continue
		}
		label := entryLabel(index, entry)
		switch entry.Form {
		case formEnv:
			for _, key := range entry.Keys {
				if key.Key == "" {
					continue
				}
				if key.Reference {
					r.reference(label, index, entry, key)
					continue
				}
				r.item(label, keyApp(entry, key), entry.Env, keySegment(key))
			}
		case formFile, formResident:
			r.item(label, entry.App, entry.Env, entry.Secret)
		}
	}
}

// itemOwners maps each item name that a declared entry owns to the indexes of
// the entries that own it: every key of an env entry that is not a reference,
// and every resident entry. A reference resolves through this map only.
func (r *vaultRules) itemOwners() map[string][]int {
	owners := map[string][]int{}
	for index, entry := range r.manifest.Entries {
		if entry.Class != classVault {
			continue
		}
		switch entry.Form {
		case formEnv:
			for _, key := range entry.Keys {
				if key.Key == "" || key.Reference {
					continue
				}
				name := keyItem(r.manifest.Prefix, entry, key)
				owners[name] = append(owners[name], index)
			}
		case formResident:
			name := itemName(r.manifest.Prefix, entry.App, entry.Env, entry.Secret)
			owners[name] = append(owners[name], index)
		}
	}
	return owners
}

// reference checks one reference key of the entry at index. Its item name must
// follow the grammar, and it must resolve to an item that another entry owns.
// The two rules fire on their own conditions, so a name outside the grammar
// that also resolves to nothing reports both. A reference with no app is an
// entry shape finding already, so its name is not derived. Its secret segment
// is never empty: the caller skips a key with no name, and a name always
// derives a non-empty segment.
func (r *vaultRules) reference(label string, index int, entry config.VaultEntry, key config.VaultKey) {
	app, segment := keyApp(entry, key), keySegment(key)
	if app == "" {
		return
	}
	name := keyItem(r.manifest.Prefix, entry, key)
	if !kebabSegment.MatchString(app) || !kebabSegment.MatchString(segment) || !kebabSegment.MatchString(key.Env) ||
		!contains(r.manifest.Environments, key.Env) {
		r.flag(ruleVaultNameGrammar, label, name)
	}
	if !ownedByOtherEntry(r.owners[name], index) {
		r.flag(ruleVaultManifestInvalid, label, name)
	}
}

// item checks one derived name. An entry missing a segment is a manifest
// finding already, so a name is derived only when every segment is present.
func (r *vaultRules) item(label, app, env, secret string) {
	if app == "" || env == "" || secret == "" {
		return
	}
	name := itemName(r.manifest.Prefix, app, env, secret)
	if r.names[name] {
		r.flag(ruleVaultManifestInvalid, label, name)
	}
	r.names[name] = true
	if !kebabSegment.MatchString(app) || !kebabSegment.MatchString(secret) || !kebabSegment.MatchString(env) ||
		!contains(r.manifest.Environments, env) {
		r.flag(ruleVaultNameGrammar, label, name)
	}
}

// checkIgnored reports every ignored file a declared pattern matches when no
// entry classifies it. Only the name is read; the file is never opened.
func (r *vaultRules) checkIgnored() {
	for _, path := range r.ignored {
		if matchAny(r.manifest.Patterns, path) && !r.claimed(path) {
			r.flag(ruleVaultUnclassifiedIgnoredFile, path, "")
		}
	}
}

// checkTemplates reports every tracked example template that neither a
// templates row nor an entry names.
func (r *vaultRules) checkTemplates() {
	for _, path := range r.tracked {
		if !strings.HasSuffix(path, ".example") || r.templated(path) || r.namesExactly(path) {
			continue
		}
		r.flag(ruleVaultUnclassifiedTemplate, path, "")
	}
}

// checkGitHub reads each tracked workflow the manifest names and reports every
// secret or variable it references that the manifest does not list. It then
// checks that every listed secret's source names a derived item.
func (r *vaultRules) checkGitHub() *vaultFailure {
	github := r.manifest.GitHub
	if github == nil {
		return nil
	}
	listedSecrets, listedVariables := listedNames(github)
	for _, path := range r.tracked {
		if !matchAny(github.Workflows, path) {
			continue
		}
		text, readErr := r.tree.Read(path)
		if readErr != nil {
			return &vaultFailure{
				code:    repository.FileUnreadable,
				message: "environment vault workflow `" + path + "` could not be read: " + readErr.Reason,
			}
		}
		r.inspected++
		r.checkWorkflow(path, text, listedSecrets, listedVariables)
	}
	for _, secret := range github.Secrets {
		source := secret.Source
		if source.App == "" || source.Env == "" || source.Secret == "" {
			continue
		}
		if !r.names[itemName(r.manifest.Prefix, source.App, source.Env, source.Secret)] {
			r.flag(ruleVaultGitHubSourceUnknown, "github.secrets", secret.Name)
		}
	}
	return nil
}

// claimed reports whether an entry's path, exact or a glob, covers path.
func (r *vaultRules) claimed(path string) bool {
	for _, entry := range r.manifest.Entries {
		if entry.Path != "" && claims(entry.Path, path) {
			return true
		}
	}
	return false
}

// templated reports whether a templates row names path exactly.
func (r *vaultRules) templated(path string) bool {
	for _, template := range r.manifest.Templates {
		if template.Path == path {
			return true
		}
	}
	return false
}

// namesExactly reports whether an entry names path exactly. A glob names the
// files it matches, but a tracked template is named by its own path, so a broad
// glob cannot swallow it.
func (r *vaultRules) namesExactly(path string) bool {
	for _, entry := range r.manifest.Entries {
		if entry.Path == path {
			return true
		}
	}
	return false
}

// checkGlobOverlaps reports an exact entry path that another entry's glob
// covers, so one file would carry two classifications. Two globs that overlap
// each other are not compared; that limit is documented in findings.md.
func (r *vaultRules) checkGlobOverlaps() {
	for _, exact := range r.manifest.Entries {
		if exact.Path == "" || isGlob(exact.Path) {
			continue
		}
		for _, glob := range r.manifest.Entries {
			if glob.Path != "" && isGlob(glob.Path) && claims(glob.Path, exact.Path) {
				r.invalid(exact.Path)
			}
		}
	}
}

// checkTemplateRows checks each templates row: its path is exact, and its for
// names the exact path of an entry.
func (r *vaultRules) checkTemplateRows() {
	entries := map[string]bool{}
	for _, entry := range r.manifest.Entries {
		if entry.Path != "" {
			entries[entry.Path] = true
		}
	}
	for index, template := range r.manifest.Templates {
		if !isExactPath(template.Path) || !isExactPath(template.For) || !entries[template.For] {
			r.invalid(templateLabel(index, template))
		}
	}
}

// checkWorkflow reports, for one tracked workflow, every secrets or vars read the
// manifest does not list. The scanned surface is each ${{ }} expression and each
// bare if: value; the rest of the text, including comments and free text, is not
// read. A read that cannot resolve to one name is reported too: a dynamic index,
// a whole-context read, or an inherited secret set.
func (r *vaultRules) checkWorkflow(path, text string, listedSecrets, listedVariables map[string]bool) {
	for _, body := range workflowBodies(text) {
		for _, read := range workflowReads(body) {
			if read.name == "" || !listedRead(read, listedSecrets, listedVariables) {
				r.flag(ruleVaultGitHubUnlistedReference, path, read.label())
			}
		}
	}
	if inheritedSecrets.MatchString(text) {
		r.flag(ruleVaultGitHubUnlistedReference, path, "secrets: inherit")
	}
}
