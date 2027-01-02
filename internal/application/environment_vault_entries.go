// Shape and ownership rules of vault manifest entries.

package application

import (
	"fmt"
	"slices"

	"github.com/wahidyankf/rhino/internal/application/config"
)

// entryLabel names an entry in a finding: its path, its consumer, or its index.
func entryLabel(index int, entry config.VaultEntry) string {
	switch {
	case entry.Path != "":
		return entry.Path
	case entry.Consumer != "":
		return entry.Consumer
	default:
		return fmt.Sprintf("environment.vault.entries[%d]", index)
	}
}

// isReasonedGlob reports whether an entry names a valid glob and says why.
func isReasonedGlob(entry config.VaultEntry) bool {
	return entry.Path != "" && validGlob(entry.Path) && entry.Reason != ""
}

// entryFields maps each manifest field of an entry to whether the entry sets it.
func entryFields(entry config.VaultEntry) map[string]bool {
	return map[string]bool{
		keyPath:    entry.Path != "",
		"form":     entry.Form != "",
		"app":      entry.App != "",
		formEnv:    entry.Env != "",
		"secret":   entry.Secret != "",
		"keys":     len(entry.Keys) > 0,
		"mode":     entry.Mode != "",
		"reason":   entry.Reason != "",
		"by":       entry.By != "",
		"consumer": entry.Consumer != "",
	}
}

// onlyFields reports whether an entry sets no field outside allowed. A class
// never reads the fields it does not name, so the manifest refuses them rather
// than ignore them silently.
func onlyFields(entry config.VaultEntry, allowed ...string) bool {
	permitted := map[string]bool{}
	for _, name := range allowed {
		permitted[name] = true
	}
	for name, set := range entryFields(entry) {
		if set && !permitted[name] {
			return false
		}
	}
	return true
}

// validEnvEntry checks an env entry. It reads its items from keys, so an
// entry-level secret would be ignored.
func validEnvEntry(entry config.VaultEntry) bool {
	return isExactPath(entry.Path) && entry.App != "" && entry.Env != "" && len(entry.Keys) != 0 &&
		!hasInvalidKey(entry.Keys) && !hasUnreadField(entry.Keys) &&
		onlyFields(entry, keyPath, "form", "app", formEnv, "keys", "mode")
}

// validFileEntry checks a file entry. It names one secret, so keys would be
// ignored.
func validFileEntry(entry config.VaultEntry) bool {
	return isExactPath(entry.Path) && entry.App != "" && entry.Env != "" && entry.Secret != "" &&
		onlyFields(entry, keyPath, "form", "app", formEnv, "secret", "mode")
}

// validResidentEntry checks a resident entry.
func validResidentEntry(entry config.VaultEntry) bool {
	return entry.App != "" && entry.Env != "" && entry.Secret != "" &&
		onlyFields(entry, "form", "app", formEnv, "secret", "consumer")
}

// ownedByOtherEntry reports whether the item is owned by some entry and by no
// entry at index: an own item resolves to the entry that references it, which
// the rules refuse, and an item nobody owns resolves to nothing.
func ownedByOtherEntry(ownerIndexes []int, index int) bool {
	if slices.Contains(ownerIndexes, index) {
		return false
	}
	return len(ownerIndexes) > 0
}
