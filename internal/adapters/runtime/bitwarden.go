package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// BitwardenVault is the one adapter that starts the Bitwarden CLI, bw. It is
// the only place an explicit vault command reaches a process, and it follows
// the protocol the vault contract documents:
//
//   - every call is argv only, with --nointeraction; a value travels on
//     standard input, never in argv, and item JSON is encoded by `bw encode`;
//   - the child receives only the variables the allowlist names, so the session
//     key, the locale, the proxy and certificate settings, and the platform
//     basics reach it, and no other variable does;
//   - status must answer unlocked, for the declared server, before any call;
//   - an item is found by its exact name, then used by its ID;
//   - an attachment moves through a 0700 temporary directory under its own name;
//   - standard output is parsed strictly, with one trailing newline trimmed;
//   - `bw sync` is never called;
//   - standard error is discarded, and no provider answer reaches the output.
type BitwardenVault struct {
	// Ctx cancels every call the adapter starts; nil means background.
	Ctx context.Context //nolint:containedctx // The vault port takes no context, so the adapter built per invocation holds it.
}

// bitwardenTypeField is the JSON field that holds an item's type.
const bitwardenTypeField = "type"

// The item types the Bitwarden CLI numbers: a login and a secure note.
const (
	bitwardenLoginType = 1
	bitwardenNoteType  = 2
)

// bitwardenExecutable is the program name the adapter resolves on PATH.
const bitwardenExecutable = "bw"

// The fixed sentences the adapter reports. None names a value or a provider message.
const (
	reasonNoSession    = "no BW_SESSION is set; unlock the vault in your own session first"
	reasonNoExecutable = "the bw executable is not on PATH"
	// reasonNotExecutable names a bw that is on PATH but cannot be executed.
	reasonNotExecutable = "the bw executable cannot be executed"
	reasonLocked        = "the vault is not unlocked"
	reasonOtherServer   = "the vault serves another server than the declared one"
	reasonCallFailed    = "the vault provider did not complete the call"
	reasonAnswer        = "the vault provider answered something this build does not understand"
	reasonStaging       = "the attachment could not be staged for the vault provider"
	reasonNoAttachment  = "the vault provider did not name the uploaded attachment"
)

// bwItem is the part of one item JSON the adapter reads.
type bwItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  int    `json:"type"`
	Login *struct {
		Password *string `json:"password"`
	} `json:"login"`
	Attachments []struct {
		ID       string `json:"id"`
		FileName string `json:"fileName"`
	} `json:"attachments"`
}

// toVault maps one provider item to the application's view of it. Type 1 is a
// login and type 2 a secure note; any other type is held as "other" and never matches.
func (item bwItem) toVault() application.VaultItem {
	view := application.VaultItem{ID: item.ID, Name: item.Name, Kind: "other"}
	switch item.Type {
	case bitwardenLoginType:
		view.Kind = "login"
		if item.Login == nil || item.Login.Password == nil {
			view.NoPassword = true
		} else {
			view.Password = *item.Login.Password
		}
	case bitwardenNoteType:
		view.Kind = "note"
	}
	for _, attachment := range item.Attachments {
		view.Attachments = append(view.Attachments, application.VaultAttachment{ID: attachment.ID, FileName: attachment.FileName})
	}
	return view
}

// Status refuses unless a session key is set, bw is on PATH, the vault is
// unlocked, and it serves the declared server. Those checks run before any call
// that could change the vault.
func (v BitwardenVault) Status(server string) *application.VaultFault {
	if hostEnv.Getenv("BW_SESSION") == "" {
		return vaultUnavailable(reasonNoSession)
	}
	executable, fault := bitwardenPath()
	if fault != nil {
		return fault
	}
	out, err := v.call(executable, nil, "status")
	if err != nil {
		return vaultUnavailable(reasonCallFailed)
	}
	var answer struct {
		Status    string `json:"status"`
		ServerURL string `json:"serverUrl"`
	}
	if err := decodeStrict(out, &answer); err != nil {
		return vaultRefused(reasonAnswer)
	}
	if answer.Status != "unlocked" {
		return vaultUnavailable(reasonLocked)
	}
	if strings.TrimSuffix(answer.ServerURL, "/") != strings.TrimSuffix(server, "/") {
		return vaultUnavailable(reasonOtherServer)
	}
	return nil
}

// Find lists the items whose name equals name exactly. The provider's search
// is a case-insensitive substring match, so the adapter filters on the full name.
func (v BitwardenVault) Find(name string) ([]application.VaultItem, *application.VaultFault) {
	executable, fault := bitwardenPath()
	if fault != nil {
		return nil, fault
	}
	out, err := v.call(executable, nil, "list", "items", "--search", name)
	if err != nil {
		return nil, vaultUnavailable(reasonCallFailed)
	}
	var listed []bwItem
	if err := decodeStrict(out, &listed); err != nil {
		return nil, vaultRefused(reasonAnswer)
	}
	var found []application.VaultItem
	for _, item := range listed {
		if item.Name == name {
			found = append(found, item.toVault())
		}
	}
	return found, nil
}

// CreateLogin stores a login item whose password is password.
func (v BitwardenVault) CreateLogin(name, password string) (application.VaultItem, *application.VaultFault) {
	return v.create(map[string]any{
		bitwardenTypeField: 1, "name": name, "login": map[string]any{"password": password},
	})
}

// CreateNote stores a secure note with no attachment.
func (v BitwardenVault) CreateNote(name string) (application.VaultItem, *application.VaultFault) {
	return v.create(map[string]any{
		bitwardenTypeField: bitwardenNoteType, "name": name, "secureNote": map[string]any{bitwardenTypeField: 0},
	})
}

// create encodes one item on standard input and creates it.
func (v BitwardenVault) create(item map[string]any) (application.VaultItem, *application.VaultFault) {
	executable, fault := bitwardenPath()
	if fault != nil {
		return application.VaultItem{}, fault
	}
	encoded, fault := v.encode(executable, item)
	if fault != nil {
		return application.VaultItem{}, fault
	}
	out, err := v.call(executable, encoded, "create", "item")
	if err != nil {
		return application.VaultItem{}, vaultUnavailable(reasonCallFailed)
	}
	var created bwItem
	if err := decodeStrict(out, &created); err != nil {
		return application.VaultItem{}, vaultRefused(reasonAnswer)
	}
	return created.toVault(), nil
}

// UpdateLogin replaces the password of an existing login item. It reads the
// whole item first, so every field the item holds survives the edit.
func (v BitwardenVault) UpdateLogin(item application.VaultItem, password string) *application.VaultFault {
	executable, fault := bitwardenPath()
	if fault != nil {
		return fault
	}
	raw, err := v.call(executable, nil, "get", "item", item.ID)
	if err != nil {
		return vaultUnavailable(reasonCallFailed)
	}
	var current map[string]any
	if err := decodeStrict(raw, &current); err != nil || current == nil {
		return vaultRefused(reasonAnswer)
	}
	// A login that is absent or not an object is replaced by one that holds the
	// new password. The type check is the decision, not a discarded error.
	login := valueAs[map[string]any](current["login"])
	if login == nil {
		login = map[string]any{}
	}
	login["password"] = password
	current["login"] = login
	encoded, fault := v.encode(executable, current)
	if fault != nil {
		return fault
	}
	if _, err := v.call(executable, encoded, "edit", "item", item.ID); err != nil {
		return vaultUnavailable(reasonCallFailed)
	}
	return nil
}

// AddAttachment uploads contents under fileName, staged in a 0700 temporary
// directory. The file name must be a plain name; a path is never uploaded.
//
//nolint:nonamedreturns // The deferred cleanup replaces the fault when the staged copy cannot be removed.
func (v BitwardenVault) AddAttachment(itemID, fileName string, contents []byte) (_ application.VaultAttachment, fault *application.VaultFault) {
	executable, fault := bitwardenPath()
	if fault != nil {
		return application.VaultAttachment{}, fault
	}
	if !validAttachmentName(fileName) {
		return application.VaultAttachment{}, vaultRefused(reasonStaging)
	}
	dir, err := hostFiles.MkdirTemp("", "rhino-vault-attachment-")
	if err != nil {
		return application.VaultAttachment{}, vaultUnavailable(reasonStaging)
	}
	defer func() {
		// The staged copy holds the attachment's contents, so a leftover
		// is reported as a failure rather than left behind silently.
		if removal := hostFiles.RemoveAll(dir); removal != nil && fault == nil {
			fault = vaultUnavailable(reasonStaging)
		}
	}()
	staged := filepath.Join(dir, fileName)
	if writeErr := hostFiles.WriteFile(staged, contents, privateFileMode); writeErr != nil {
		return application.VaultAttachment{}, vaultUnavailable(reasonStaging)
	}
	out, err := v.call(executable, nil, "create", "attachment", "--file", staged, "--itemid", itemID)
	if err != nil {
		return application.VaultAttachment{}, vaultUnavailable(reasonCallFailed)
	}
	return namedAttachment(out, fileName)
}

// validAttachmentName reports whether a file name is one plain name, with
// no separator, that is not a dot entry.
func validAttachmentName(fileName string) bool {
	return fileName != "" && !strings.ContainsAny(fileName, `/\`) && fileName != "." && fileName != ".."
}

// namedAttachment reads the item the CLI answered with, and the last
// attachment of that name on it.
func namedAttachment(out []byte, fileName string) (application.VaultAttachment, *application.VaultFault) {
	var item bwItem
	if err := decodeStrict(out, &item); err != nil {
		return application.VaultAttachment{}, vaultRefused(reasonAnswer)
	}
	for _, attachment := range slices.Backward(item.toVault().Attachments) {
		if attachment.FileName == fileName {
			return attachment, nil
		}
	}
	return application.VaultAttachment{}, vaultRefused(reasonNoAttachment)
}

// ReadAttachment downloads one attachment into a 0700 temporary directory and
// returns its bytes. The provider names the file, so the directory must hold
// exactly one regular file.
//
//nolint:nonamedreturns // The deferred cleanup replaces both results when the downloaded copy cannot be removed.
func (v BitwardenVault) ReadAttachment(itemID, attachmentID string) (data []byte, fault *application.VaultFault) {
	executable, fault := bitwardenPath()
	if fault != nil {
		return nil, fault
	}
	dir, err := hostFiles.MkdirTemp("", "rhino-vault-attachment-")
	if err != nil {
		return nil, vaultUnavailable(reasonStaging)
	}
	defer func() {
		// The downloaded copy holds the attachment's contents, so a leftover
		// is reported as a failure rather than left behind silently.
		if removal := hostFiles.RemoveAll(dir); removal != nil && fault == nil {
			data, fault = nil, vaultUnavailable(reasonStaging)
		}
	}()
	if _, callErr := v.call(executable, nil, "get", "attachment", attachmentID, "--itemid", itemID,
		"--output", dir+string(filepath.Separator)); callErr != nil {
		return nil, vaultUnavailable(reasonCallFailed)
	}
	entries, err := hostFiles.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].Type().IsRegular() {
		return nil, vaultRefused(reasonAnswer)
	}
	data, err = hostFiles.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		return nil, vaultUnavailable(reasonStaging)
	}
	return data, nil
}

// DeleteAttachment removes one attachment from an item.
func (v BitwardenVault) DeleteAttachment(itemID, attachmentID string) *application.VaultFault {
	executable, fault := bitwardenPath()
	if fault != nil {
		return fault
	}
	if _, err := v.call(executable, nil, "delete", "attachment", attachmentID, "--itemid", itemID); err != nil {
		return vaultUnavailable(reasonCallFailed)
	}
	return nil
}

// encode runs `bw encode` on the item JSON, so a create or edit sends base64 on standard input.
func (v BitwardenVault) encode(executable string, item map[string]any) ([]byte, *application.VaultFault) {
	data, err := json.Marshal(item)
	if err != nil {
		return nil, vaultRefused(reasonAnswer)
	}
	encoded, err := v.call(executable, data, "encode")
	if err != nil {
		return nil, vaultUnavailable(reasonCallFailed)
	}
	return encoded, nil
}

// call starts bw with argv, --nointeraction last, and the given standard input.
// It returns standard output with one trailing newline trimmed. Standard error
// is discarded. The child environment is filtered before the start.
func (v BitwardenVault) call(executable string, stdin []byte, argv ...string) ([]byte, error) {
	ctx := v.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	command := hostCommands.CommandContext(ctx, executable, append(argv, "--nointeraction")...)
	command.Env = childEnvironment(hostEnv.Environ())
	command.Stdin = bytes.NewReader(stdin)
	var stdout bytes.Buffer
	command.Stdout = &stdout
	if err := hostCommands.Run(command); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(stdout.Bytes(), []byte("\n")), nil
}

// bitwardenPath resolves bw on the current PATH. An absent bw ends the run with
// status 127 and one that is on PATH but cannot be executed with 126, the statuses
// RHINO gives every child it requires; both keep the unavailable code. Any other
// lookup failure stays a refusal with status 2.
func bitwardenPath() (string, *application.VaultFault) {
	executable, err := hostCommands.LookPath(bitwardenExecutable)
	if err == nil {
		return executable, nil
	}
	if startStatus(err) != statusChildNotFound {
		return "", vaultUnavailable(reasonNoExecutable)
	}
	if bitwardenNotExecutableOnPath() {
		return "", &application.VaultFault{Code: repository.VaultUnavailable, Reason: reasonNotExecutable, Exit: statusChildNotExecutable}
	}
	return "", &application.VaultFault{Code: repository.VaultUnavailable, Reason: reasonNoExecutable, Exit: statusChildNotFound}
}

// bitwardenNotExecutableOnPath reports whether a PATH entry holds a bw that
// cannot be executed. LookPath cannot say so: it answers ErrNotFound for a bare
// name that only a non-executable file holds. Each entry's candidate is asked by
// its own path instead, where the operating system reports the permission
// failure that startStatus maps to 126.
func bitwardenNotExecutableOnPath() bool {
	for _, dir := range filepath.SplitList(hostEnv.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		candidate := filepath.Join(dir, bitwardenExecutable)
		if !strings.ContainsRune(candidate, filepath.Separator) {
			candidate = "." + string(filepath.Separator) + candidate
		}
		if _, err := hostCommands.LookPath(candidate); startStatus(err) == statusChildNotExecutable {
			return true
		}
	}
	return false
}

// childVariables is the allowlist of variables the provider child receives. A
// variable outside it is dropped, so a token or a cloud credential in the parent
// environment never reaches bw. BW_SESSION is the only BW_* variable kept, and
// BW_CLEANEXIT and BW_RESPONSE, which change the exit code and the output shape,
// are dropped with the rest.
func childVariables() map[string]bool {
	return map[string]bool{
		"BW_SESSION": true, "PATH": true, "HOME": true, "TMPDIR": true, "LANG": true,
		"TZ": true, "USER": true, "LOGNAME": true, "BITWARDENCLI_APPDATA_DIR": true,
		"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true,
		"http_proxy": true, "https_proxy": true, "no_proxy": true,
		"SSL_CERT_FILE": true, "SSL_CERT_DIR": true, "NODE_EXTRA_CA_CERTS": true,
		"SystemRoot": true, "APPDATA": true, "LOCALAPPDATA": true, "USERPROFILE": true,
		"ComSpec": true, "PATHEXT": true, "TEMP": true, "TMP": true,
	}
}

// childEnvironment keeps only the allowlisted variables of the parent environment.
func childEnvironment(parent []string) []string {
	var kept []string
	for _, entry := range parent {
		name, _, _ := strings.Cut(entry, "=")
		if keepChildVariable(name) {
			kept = append(kept, entry)
		}
	}
	return kept
}

// keepChildVariable reports whether a variable reaches the provider: an
// allowlisted name, a locale variable, or an XDG base-directory variable.
func keepChildVariable(name string) bool {
	return childVariables()[name] || strings.HasPrefix(name, "LC_") || strings.HasPrefix(name, "XDG_")
}

// decodeStrict reads exactly one JSON value and refuses any trailing content.
func decodeStrict(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("%w", err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errTrailingContentAfterTheJSON
	}
	return nil
}

func vaultUnavailable(reason string) *application.VaultFault {
	return &application.VaultFault{Code: repository.VaultUnavailable, Reason: reason}
}

func vaultRefused(reason string) *application.VaultFault {
	return &application.VaultFault{Code: repository.VaultRefused, Reason: reason}
}
