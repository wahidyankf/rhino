// Environment vault transfer: env pull, push, and diff.
//
// Each command runs in two phases. The plan phase reads the manifest, the local
// files, and the vault, and records every file write and provider change the
// run would make; a refusal in this phase changes nothing. The apply phase makes
// the recorded file writes in manifest order, then the recorded provider changes
// in the same order. The vault cannot be changed as one transaction, so an apply
// failure stops the run where it failed and keeps the changes made before it. A
// finding holds back the change it names. A pull writes no file for an entry
// with any finding. A push holds back only the key or file it names, so the
// other keys of an env entry still apply. Every other clean entry still applies.
// Names and counts are reported; no value, digest, length, item ID, or provider
// message is ever printed.
//
// The env form lives in environment_vault_env.go, the file form and its
// generations in environment_vault_file.go, and the env dialect in
// environment_vault_dialect.go.

package application

import (
	"strconv"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// vaultHeader is the first line of every file pull writes.
const vaultHeader = "# Written by rhino env pull from the vault; change the vault, not this file."

// vaultDefaultMode is the mode of a written file whose entry declares none. It
// is a safety invariant of the product, not a per-repository choice: a secret
// file is owner-only unless its entry declares another mode.
const vaultDefaultMode = 0o600

// vaultValueField is the one value field this build reads: the login password.
const vaultValueField = "password"

// The finding classes are public once released, so they are fixed here.
const (
	ClassItemMissing    = "item-missing"
	classItemAmbiguous  = "item-ambiguous"
	classLocalMissing   = "local-missing"
	classLocalDiffers   = "local-differs"
	classModeDiffers    = "mode-differs"
	classVaultDiffers   = "vault-differs"
	classUndeclaredKey  = "undeclared-key"
	classAttachmentMiss = "attachment-missing"
	vaultLoginKind      = "login"
	vaultNoteKind       = "note"
	VaultOperationPull  = "pull"
	VaultOperationPush  = "push"
	VaultOperationDiff  = "diff"
)

// TransferFinding is one class and the entry or key it names.
type TransferFinding struct {
	Class string
	Name  string
}

// EntryStatus is how one selected entry ended the plan. Each entry has exactly one.
type EntryStatus int

// The ways a selected entry can end the plan.
const (
	StatusIdentical EntryStatus = iota
	StatusChanged
	StatusFlagged
)

// vaultMutation is one provider change a push applies in the apply phase.
type vaultMutation func(SecretVault) *VaultFailure

// transfer is one run of env pull, push, or diff.
type transfer struct {
	operation string
	manifest  *config.VaultManifest
	tree      Tree
	vault     SecretVault
	files     VaultFileStore
	force     bool
	overwrite bool
	findings  []TransferFinding
	tally     map[EntryStatus]int
	writes    []VaultFile
	mutations []vaultMutation
}

// localFile is one declared local file as the run reads it: whether it exists,
// its text, and its permission bits.
type localFile struct {
	exists bool
	text   string
	mode   uint32
}

// TransferRequest is what one env pull, push, or diff run was asked to do.
type TransferRequest struct {
	Operation string
	Entries   []string
	Force     bool
	Overwrite bool
}

// TransferResult is what a completed run found and counted.
type TransferResult struct {
	Operation string
	Findings  []TransferFinding
	Tally     map[EntryStatus]int
}

// fileModeTree is the query a tree answers for the permission bits of one
// regular file. A path behind a link refuses, as a read of it does.
type fileModeTree interface {
	FileMode(path string) (uint32, *ReadError)
}

// TransferEnvironment runs env pull, push, or diff. It refuses before any
// write when the manifest breaks its rules, which include a key field other
// than password, when the selection names no vault entry, or when the vault
// session is not usable.
func TransferEnvironment(document *config.Document, tree Tree, ports VaultPorts, request TransferRequest) (TransferResult, *VaultFailure) {
	manifest, entries, failure := transferInputs(document, ports, request.Entries, request.Operation)
	if failure != nil {
		return TransferResult{}, failure
	}
	run := &transfer{
		operation: request.Operation, manifest: manifest, tree: tree,
		vault: ports.Vault, files: ports.Files,
		force: request.Force, overwrite: request.Overwrite,
		tally: make(map[EntryStatus]int),
	}
	if failure := run.plan(entries); failure != nil {
		return TransferResult{}, failure
	}
	if failure := run.apply(); failure != nil {
		return TransferResult{}, failure
	}
	return TransferResult{Operation: run.operation, Findings: run.findings, Tally: run.tally}, nil
}

// transferInputs reads the declared manifest and the selected entries, and
// checks that the ports the operation needs are wired and the vault is
// reachable.
func transferInputs(document *config.Document, ports VaultPorts, selected []string, operation string) (*config.VaultManifest, []config.VaultEntry, *VaultFailure) {
	manifest, failure := vaultManifest(document)
	if failure != nil {
		return nil, nil, failure
	}
	if manifest == nil {
		return nil, nil, &VaultFailure{
			Code:    repository.ConfigUndeclared,
			Message: "environment vault is not declared in repo-config.yml",
		}
	}
	if failure = transferUsable(manifest); failure != nil {
		return nil, nil, failure
	}
	entries, failure := selectVaultEntries(manifest, selected)
	switch {
	case failure != nil:
		return nil, nil, failure
	case ports.Vault == nil:
		return nil, nil, &VaultFailure{Code: repository.VaultUnavailable, Message: "no vault provider is wired into this run"}
	case operation == VaultOperationPull && ports.Files == nil:
		return nil, nil, &VaultFailure{Code: repository.FileUnwritable, Message: "no local file store is wired into this run"}
	}
	if failure = faultFailure(ports.Vault.Status(manifest.Server)); failure != nil {
		return nil, nil, failure
	}
	return manifest, entries, nil
}

// transferUsable applies the manifest rules that do not read Git. A manifest
// that breaks one refuses the run: a transfer never runs against a manifest
// `env validate` would reject.
func transferUsable(manifest *config.VaultManifest) *VaultFailure {
	rules := &vaultRules{manifest: manifest, found: map[EnvironmentFinding]bool{}, names: map[string]bool{}}
	rules.checkManifest()
	rules.checkItems()
	if len(rules.found) > 0 {
		return &VaultFailure{
			Code:    repository.ConfigUnusable,
			Message: "environment vault manifest breaks its rules; run `rhino env validate` to see which",
		}
	}
	return nil
}

// selectVaultEntries returns the vault entries a run covers, in manifest order:
// every one, or only the named ones. A named path that is not a declared vault
// entry with a path refuses the run; a resident entry has no path to name.
func selectVaultEntries(manifest *config.VaultManifest, selected []string) ([]config.VaultEntry, *VaultFailure) {
	var entries []config.VaultEntry
	for _, entry := range manifest.Entries {
		if entry.Class != classVault {
			continue
		}
		if len(selected) == 0 || contains(selected, entry.Path) {
			entries = append(entries, entry)
		}
	}
	for _, path := range selected {
		if !vaultEntryNamed(manifest, path) {
			return nil, &VaultFailure{
				Code:    repository.ConfigUndeclared,
				Message: "`--entry " + path + "` names no declared vault entry",
			}
		}
	}
	return entries, nil
}

// vaultEntryNamed reports whether path names a declared vault entry with a path, exactly.
func vaultEntryNamed(manifest *config.VaultManifest, path string) bool {
	if path == "" {
		return false
	}
	for _, entry := range manifest.Entries {
		if entry.Class == classVault && entry.Path == path {
			return true
		}
	}
	return false
}

// plan records every change and finding for every selected entry, in order. A
// resident entry has no file, so pull and push skip it; diff checks its item.
func (t *transfer) plan(entries []config.VaultEntry) *VaultFailure {
	for _, entry := range entries {
		// A resident entry has nothing to pull or push; only diff reads it.
		if entry.Form == formResident && t.operation != VaultOperationDiff {
			continue
		}
		findings, changed, failure := t.planEntry(entry)
		if failure != nil {
			return failure
		}
		t.findings = append(t.findings, findings...)
		switch {
		case len(findings) > 0:
			t.tally[StatusFlagged]++
		case changed:
			t.tally[StatusChanged]++
		default:
			t.tally[StatusIdentical]++
		}
	}
	return nil
}

// planEntry plans one entry for the run's operation.
func (t *transfer) planEntry(entry config.VaultEntry) ([]TransferFinding, bool, *VaultFailure) {
	switch {
	case entry.Form == formResident:
		findings, failure := t.planResident(entry)
		return findings, false, failure
	case t.operation == VaultOperationPull:
		return t.planPull(entry)
	case t.operation == VaultOperationPush:
		return t.planPush(entry)
	}
	findings, failure := t.planDiff(entry)
	return findings, false, failure
}

// apply makes the planned writes, then the planned provider changes. A failure
// stops the run and names the first change that could not be made.
func (t *transfer) apply() *VaultFailure {
	for _, file := range t.writes {
		if err := t.files.Write(t.tree.Root(), file); err != nil {
			return &VaultFailure{
				Code:    repository.FileUnwritable,
				Message: "cannot write `" + file.Path + "`: " + err.Error(),
			}
		}
	}
	for _, mutate := range t.mutations {
		if failure := mutate(t.vault); failure != nil {
			return failure
		}
	}
	return nil
}

// planPull plans one entry's file. A file that matches the vault in bytes and
// mode is identical; a file that matches in bytes but not mode is repaired in
// place, without force; a file whose bytes differ is a finding unless force
// replaces it.
func (t *transfer) planPull(entry config.VaultEntry) ([]TransferFinding, bool, *VaultFailure) {
	desired, findings, failure := t.desired(entry)
	if failure != nil || len(findings) > 0 {
		return findings, false, failure
	}
	local, failure := t.readLocal(entry.Path)
	if failure != nil {
		return nil, false, failure
	}
	findings, changed := t.pullWrite(entry, local, desired)
	return findings, changed, nil
}

// pullWrite plans the write that brings a local file to the vault's text
// and mode. A differing local file is a finding unless the run forces it.
func (t *transfer) pullWrite(entry config.VaultEntry, local localFile, desired string) ([]TransferFinding, bool) {
	want := entryMode(entry)
	switch {
	case local.exists && local.text == desired && local.mode == want:
		return nil, false
	case local.exists && local.text == desired:
		t.writes = append(t.writes, VaultFile{Path: entry.Path, Contents: []byte(desired), Mode: want, Replace: true})
		return nil, true
	case local.exists && !t.force:
		return []TransferFinding{{Class: classLocalDiffers, Name: entry.Path}}, false
	}
	t.writes = append(t.writes, VaultFile{
		Path: entry.Path, Contents: []byte(desired), Mode: want, Replace: local.exists,
	})
	return nil, true
}

// desired builds the bytes an entry's file must hold, from the vault alone.
// An entry with any finding has no desired bytes, so nothing is written for it.
func (t *transfer) desired(entry config.VaultEntry) (string, []TransferFinding, *VaultFailure) {
	if entry.Form == formFile {
		return t.desiredFile(entry)
	}
	return t.desiredEnv(entry)
}

// planPush plans one entry: seed what the vault lacks, and report what differs.
func (t *transfer) planPush(entry config.VaultEntry) ([]TransferFinding, bool, *VaultFailure) {
	local, failure := t.readLocal(entry.Path)
	if failure != nil {
		return nil, false, failure
	}
	if !local.exists {
		return []TransferFinding{{Class: classLocalMissing, Name: entry.Path}}, false, nil
	}
	if entry.Form == formFile {
		return t.pushFile(entry, local.text)
	}
	return t.pushEnv(entry, local.text)
}

// planDiff compares one entry with the vault and reports every difference by
// name. A local file whose permission bits differ from the declared or default
// mode is a difference of its own, whether or not its bytes match.
func (t *transfer) planDiff(entry config.VaultEntry) ([]TransferFinding, *VaultFailure) {
	local, failure := t.readLocal(entry.Path)
	if failure != nil {
		return nil, failure
	}
	if !local.exists {
		return []TransferFinding{{Class: classLocalMissing, Name: entry.Path}}, nil
	}
	var findings []TransferFinding
	if entry.Form == formFile {
		findings, failure = t.diffFile(entry, local.text)
	} else {
		findings, failure = t.diffEnv(entry, local.text)
	}
	if failure != nil {
		return nil, failure
	}
	if local.mode != entryMode(entry) {
		findings = append(findings, TransferFinding{Class: classModeDiffers, Name: entry.Path})
	}
	return findings, nil
}

// planResident checks that one resident entry's login item is held exactly once
// under its name. No file is read or written, and no value is compared.
func (t *transfer) planResident(entry config.VaultEntry) ([]TransferFinding, *VaultFailure) {
	name := fileItemName(t.manifest, entry)
	_, class, failure := t.lookup(name, vaultLoginKind)
	if failure != nil {
		return nil, failure
	}
	if class != "" {
		return []TransferFinding{{Class: class, Name: name}}, nil
	}
	return nil, nil
}

// lookup returns the one item of kind held under name exactly. Any other answer
// is a class: item-missing when no item holds the name, and item-ambiguous when
// more than one does, or when the one that does is of another kind. The
// provider's search matches substrings, so the exact filter happens here too.
func (t *transfer) lookup(name, kind string) (VaultItem, string, *VaultFailure) {
	found, fault := t.vault.Find(name)
	if fault != nil {
		return VaultItem{}, "", faultFailure(fault)
	}
	var exact []VaultItem
	for _, item := range found {
		if item.Name == name {
			exact = append(exact, item)
		}
	}
	switch {
	case len(exact) == 0:
		return VaultItem{}, ClassItemMissing, nil
	case len(exact) > 1 || exact[0].Kind != kind:
		return VaultItem{}, classItemAmbiguous, nil
	}
	return exact[0], "", nil
}

// readablePassword refuses a login whose password the vault holds as null. No
// value can be read from it, and an empty value would write a false KEY= line.
func readablePassword(item VaultItem) *VaultFailure {
	if item.NoPassword {
		return &VaultFailure{
			Code:    repository.VaultRefused,
			Message: "the vault holds a login item with no password under a declared name; no value is read from it",
		}
	}
	return nil
}

// readLocal reads one declared local file with its permission bits. A missing
// file is not an error; a link on the path, a file that holds no text, or a
// tree that cannot report a mode refuses the run.
func (t *transfer) readLocal(path string) (localFile, *VaultFailure) {
	text, readErr := t.tree.Read(path)
	if readErr != nil {
		switch readErr.Kind {
		case ReadMissing:
			return localFile{}, nil
		case ReadEscapes:
			return localFile{}, &VaultFailure{
				Code:    repository.PathEscapesRoot,
				Message: "`" + path + "` crosses a symbolic link",
			}
		case ReadNotText:
			return localFile{}, &VaultFailure{
				Code:    repository.FileUnreadable,
				Message: "`" + path + "` holds no text",
			}
		default:
			return localFile{}, &VaultFailure{
				Code:    repository.FileUnreadable,
				Message: "`" + path + "` cannot be read: " + readErr.Reason,
			}
		}
	}
	modes, ok := t.tree.(fileModeTree)
	if !ok {
		return localFile{}, &VaultFailure{
			Code:    repository.FileUnreadable,
			Message: "this tree cannot report the mode of `" + path + "`",
		}
	}
	mode, modeErr := modes.FileMode(path)
	if modeErr != nil {
		return localFile{}, &VaultFailure{
			Code:    repository.FileUnreadable,
			Message: "`" + path + "` cannot be read: " + modeErr.Reason,
		}
	}
	return localFile{exists: true, text: text, mode: mode}, nil
}

// keyItemName is the item an env key reads: its own item, or, for a reference,
// the item of the environment the key names.
func (t *transfer) keyItemName(entry config.VaultEntry, key config.VaultKey) string {
	return keyItem(t.manifest.Prefix, entry, key)
}

// fileItemName is the item a file entry, or a resident entry, names.
func fileItemName(manifest *config.VaultManifest, entry config.VaultEntry) string {
	return itemName(manifest.Prefix, entry.App, entry.Env, entry.Secret)
}

// entryMode is the mode a written file takes: the entry's, or the default.
func entryMode(entry config.VaultEntry) uint32 {
	if entry.Mode == "" {
		return vaultDefaultMode
	}
	// The manifest reader validated the mode, so a parse failure cannot occur;
	// it would read as no permission bits.
	mode, err := strconv.ParseUint(entry.Mode, 8, 32)
	if err != nil {
		return 0
	}
	return uint32(mode)
}

// faultFailure converts a provider fault into a refusal; nil stays nil.
func faultFailure(fault *VaultFault) *VaultFailure {
	if fault == nil {
		return nil
	}
	return &VaultFailure{Code: fault.Code, Message: fault.Reason, Exit: fault.Exit}
}
