// Vault manifest rules that need no tree.

package application

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// The six vault rule names are public once released, so they are fixed here.
const (
	ruleVaultManifestInvalid         = "vault-manifest-invalid"
	ruleVaultNameGrammar             = "vault-name-grammar"
	ruleVaultUnclassifiedIgnoredFile = "vault-unclassified-ignored-file"
	ruleVaultUnclassifiedTemplate    = "vault-unclassified-template"
	ruleVaultGitHubUnlistedReference = "vault-github-unlisted-reference"
	ruleVaultGitHubSourceUnknown     = "vault-github-source-unknown"
)

// vaultProvider is the only provider the first release names.
const vaultProvider = "bitwarden"

var (
	kebabSegment = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// vaultFileMode is an octal file mode, written quoted in the manifest.
	vaultFileMode = regexp.MustCompile(`^0[0-7]{3}$`)
	// workflowExpression is one ${{ }} expression of a workflow.
	workflowExpression = regexp.MustCompile(`(?s)\$\{\{(.*?)\}\}`)
	// workflowIf is a bare if: value. GitHub reads it as an expression with no ${{ }}.
	workflowIf = regexp.MustCompile(`(?m)^\s*(?:-\s+)?if:[ \t]*(.+?)[ \t]*$`)
	// workflowName is a key after a dot, or the text inside a quoted bracket key.
	workflowName = regexp.MustCompile(`^[A-Za-z0-9_-]+`)
	// workflowBracketKey is a quoted key in a bracket index, such as secrets['X'].
	// Group 1 is the single-quoted form, group 2 the double-quoted form.
	workflowBracketKey = regexp.MustCompile(`^\[\s*(?:'([A-Za-z0-9_-]+)'|"([A-Za-z0-9_-]+)")\s*\]`)
	// inheritedSecrets is a job that passes every secret on: a block key, or an entry of a flow mapping.
	inheritedSecrets = regexp.MustCompile(`(?m)^\s*(?:-\s+)?secrets:[ \t]*inherit[ \t]*$|[{,]\s*secrets:\s*inherit\s*[,}]`)
)

// VaultFailure is a refusal the vault rules end the run with. exit is the status
// it ends with when that is not 2: a Bitwarden executable that is absent or cannot
// run ends with 127 or 126. Zero means 2.
type VaultFailure struct {
	Code    repository.ErrorCode
	Message string
	Exit    int
}

// nameRefusal is the refusal for a check that cannot read the Git names it needs.
func nameRefusal(reason string) *VaultFailure {
	return &VaultFailure{Code: repository.RepositoryUnusable, Message: "environment vault check refused: " + reason}
}

// claims reports whether one declared path covers path: an exact match, or a
// match of the declared glob.
func claims(declared, path string) bool {
	if !isGlob(declared) {
		return declared == path
	}
	ok, err := Match(declared, path)
	return err == nil && ok
}

// validGlob reports whether a declared pattern compiles and stays inside the repository.
func validGlob(pattern string) bool {
	_, err := Match(pattern, pattern)
	return err == nil
}

// isPrefix accepts a namespace of one or more kebab-case segments, such as
// `org/example-repo` or `example-repo`. How many segments a prefix carries is
// the manifest's choice, so the rule does not fix a count.
func isPrefix(prefix string) bool {
	for segment := range strings.SplitSeq(prefix, "/") {
		if !kebabSegment.MatchString(segment) {
			return false
		}
	}
	return true
}

// isDistinctKebab accepts a non-empty list of unique kebab-case names.
func isDistinctKebab(values []string) bool {
	if len(values) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, value := range values {
		if !kebabSegment.MatchString(value) || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

// hasUnreadField reports whether one env key names a field this build does not read.
// Only the login password is read; a field the build would silently ignore is refused.
func hasUnreadField(keys []config.VaultKey) bool {
	for _, key := range keys {
		if key.Field != "" && key.Field != vaultValueField {
			return true
		}
	}
	return false
}

// hasInvalidKey reports whether one env entry names a key blank or declares a
// key twice. Either one leaves no single item per key.
func hasInvalidKey(keys []config.VaultKey) bool {
	seen := map[string]bool{}
	for _, key := range keys {
		if key.Key == "" || seen[key.Key] {
			return true
		}
		seen[key.Key] = true
	}
	return false
}

// deriveSecretSegment is the default secret segment of an env key: the key,
// lowercased, with each underscore written as a hyphen.
func deriveSecretSegment(key string) string {
	return strings.ReplaceAll(strings.ToLower(key), "_", "-")
}

// itemName joins the parts of a vault item name, `<prefix>/<app>/<env>/<secret>`.
func itemName(prefix, app, env, secret string) string {
	return prefix + "/" + app + "/" + env + "/" + secret
}

// keyApp is the app of one env key: its own override, or the entry's app.
func keyApp(entry config.VaultEntry, key config.VaultKey) string {
	if key.App != "" {
		return key.App
	}
	return entry.App
}

// keySegment is the secret segment of one env key: its own override, or the
// segment derived from the key name.
func keySegment(key config.VaultKey) string {
	if key.Secret != "" {
		return key.Secret
	}
	return deriveSecretSegment(key.Key)
}

// keyItem is the vault item one env key names. It takes the entry's environment,
// or, for a reference, the environment the key sets, so it can name the item of
// another entry.
func keyItem(prefix string, entry config.VaultEntry, key config.VaultKey) string {
	env := entry.Env
	if key.Reference {
		env = key.Env
	}
	return itemName(prefix, keyApp(entry, key), env, keySegment(key))
}

// isGlob reports whether a declared path is a pattern rather than one exact path.
func isGlob(path string) bool {
	return strings.ContainsAny(path, "*?[")
}

// templateLabel names a templates row in a finding: its path when the path is
// exact, otherwise its index.
func templateLabel(index int, template config.VaultTemplate) string {
	if isExactPath(template.Path) {
		return template.Path
	}
	return fmt.Sprintf("environment.vault.templates[%d]", index)
}

// listedNames returns the secret and variable names the GitHub block lists,
// with the built-in secrets included.
func listedNames(github *config.VaultGitHub) (map[string]bool, map[string]bool) {
	secrets := map[string]bool{}
	for _, name := range github.Builtin {
		secrets[strings.ToLower(name)] = true
	}
	for _, secret := range github.Secrets {
		secrets[strings.ToLower(secret.Name)] = true
	}
	variables := map[string]bool{}
	for _, variable := range github.Variables {
		variables[strings.ToLower(variable.Name)] = true
	}
	return secrets, variables
}
