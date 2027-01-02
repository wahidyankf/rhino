package application

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// desiredEnv renders KEY=value lines in manifest order under the header. Each
// key reads its own login item; a key with any finding has no desired bytes.
func (t *transfer) desiredEnv(entry config.VaultEntry) (string, []TransferFinding, *VaultFailure) {
	var out strings.Builder
	out.WriteString(vaultHeader + "\n")
	var findings []TransferFinding
	for _, key := range entry.Keys {
		item, class, failure := t.lookup(t.keyItemName(entry, key), vaultLoginKind)
		if failure != nil {
			return "", nil, failure
		}
		if class != "" {
			findings = append(findings, TransferFinding{Class: class, Name: key.Key})
			continue
		}
		if failure := readablePassword(item); failure != nil {
			return "", nil, failure
		}
		if strings.ContainsAny(item.Password, "\r\n") {
			return "", nil, &VaultFailure{
				Code:    repository.VaultRefused,
				Message: "the vault holds a value of `" + key.Key + "` that an env file cannot hold on one line",
			}
		}
		fmt.Fprintf(&out, "%s=%s\n", key.Key, encodeEnvValue(item.Password))
	}
	if len(findings) > 0 {
		return "", findings, nil
	}
	return out.String(), nil, nil
}

// pushEnv plans the login items of an env entry, one per declared key. A key
// the vault lacks is created; a differing one is a finding unless overwrite is set.
// A reference is skipped: its item belongs to another entry, which is the only
// writer of it, so this push never creates, edits, or compares it.
func (t *transfer) pushEnv(entry config.VaultEntry, text string) ([]TransferFinding, bool, *VaultFailure) {
	values, failure := envValues(entry, text)
	if failure != nil {
		return nil, false, failure
	}
	findings := undeclaredFindings(entry, values)
	changed := false
	for _, key := range entry.Keys {
		if key.Reference {
			continue
		}
		value, present := values[key.Key]
		if !present {
			findings = append(findings, TransferFinding{Class: classLocalMissing, Name: key.Key})
			continue
		}
		finding, keyChanged, failure := t.pushEnvKey(entry, key, value)
		if failure != nil {
			return nil, false, failure
		}
		if finding != "" {
			findings = append(findings, TransferFinding{Class: finding, Name: key.Key})
		}
		changed = changed || keyChanged
	}
	return findings, changed, nil
}

// pushEnvKey plans the push of one key's value: a missing item is created,
// a differing one updated only when the run overwrites. It returns the
// finding class, if any, and whether the vault changes.
func (t *transfer) pushEnvKey(entry config.VaultEntry, key config.VaultKey, value string) (string, bool, *VaultFailure) {
	name := t.keyItemName(entry, key)
	item, class, failure := t.lookup(name, vaultLoginKind)
	switch {
	case failure != nil:
		return "", false, failure
	case class == ClassItemMissing:
		t.mutations = append(t.mutations, createLoginMutation(name, value))
		return "", true, nil
	case class != "":
		return class, false, nil
	}
	if failure := readablePassword(item); failure != nil {
		return "", false, failure
	}
	switch {
	case item.Password == value:
		return "", false, nil
	case !t.overwrite:
		return classVaultDiffers, false, nil
	}
	t.mutations = append(t.mutations, updateLoginMutation(item, value))
	return "", true, nil
}

// diffEnv compares each declared key's local value with its login item.
func (t *transfer) diffEnv(entry config.VaultEntry, text string) ([]TransferFinding, *VaultFailure) {
	values, failure := envValues(entry, text)
	if failure != nil {
		return nil, failure
	}
	findings := undeclaredFindings(entry, values)
	for _, key := range entry.Keys {
		value, present := values[key.Key]
		if !present {
			findings = append(findings, TransferFinding{Class: classLocalMissing, Name: key.Key})
			continue
		}
		item, class, failure := t.lookup(t.keyItemName(entry, key), vaultLoginKind)
		if failure != nil {
			return nil, failure
		}
		if class != "" {
			findings = append(findings, TransferFinding{Class: class, Name: key.Key})
			continue
		}
		if failure := readablePassword(item); failure != nil {
			return nil, failure
		}
		if item.Password != value {
			findings = append(findings, TransferFinding{Class: classVaultDiffers, Name: key.Key})
		}
	}
	return findings, nil
}

// envValues reads a local env file. A line the dialect cannot read refuses the
// run and names only its line number, never the line.
func envValues(entry config.VaultEntry, text string) (map[string]string, *VaultFailure) {
	values, bad := parseEnvDialect(text)
	if bad > 0 {
		return nil, &VaultFailure{
			Code:    repository.FileUnreadable,
			Message: "`" + entry.Path + "` line " + strconv.Itoa(bad) + " is not an env line this build reads",
		}
	}
	return values, nil
}

// undeclaredFindings reports every key a local env file holds that the entry does not declare.
func undeclaredFindings(entry config.VaultEntry, values map[string]string) []TransferFinding {
	declared := map[string]bool{}
	for _, key := range entry.Keys {
		declared[key.Key] = true
	}
	var findings []TransferFinding
	for _, name := range sortedValueNames(values) {
		if !declared[name] {
			findings = append(findings, TransferFinding{Class: classUndeclaredKey, Name: name})
		}
	}
	return findings
}

func createLoginMutation(name, password string) vaultMutation {
	return func(vault SecretVault) *VaultFailure {
		_, fault := vault.CreateLogin(name, password)
		return faultFailure(fault)
	}
}

func updateLoginMutation(item VaultItem, password string) vaultMutation {
	return func(vault SecretVault) *VaultFailure {
		return faultFailure(vault.UpdateLogin(item, password))
	}
}
