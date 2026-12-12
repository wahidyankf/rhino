package fakebw

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Run is the command-line face of the fake. argv is `--state <file> --log
// <file> -- <bw arguments>`. The wrapper that InstallWrapper writes supplies
// the first four words, so a caller of the adapter sees only bw's argv.
//
// Each process appends one record to the log: its bw arguments and the names
// of the environment variables it received, never a value and never standard
// input. Run also enforces the adapter's documented rules, and refuses a call
// that breaks one: every call needs --nointeraction, a value must arrive on
// standard input and never as an argument, and no call may be sync.
//
// Two parent variables change the fake the way the real bw's do, so a test
// proves the adapter strips them. BW_RESPONSE wraps every answer in the
// response envelope the adapter cannot parse. BW_CLEANEXIT turns a failure
// into a silent success.
func Run(argv []string, stdin io.Reader, stdout, stderr io.Writer, environ []string) int {
	statePath, logPath, words, err := splitWrapperArgs(argv)
	if err != nil {
		diagnose(stderr, err)
		return 2
	}
	env := environmentNames(environ)
	if appendErr := appendRecord(logPath, words, env); appendErr != nil {
		diagnose(stderr, appendErr)
		return 2
	}
	vault, err := Load(statePath)
	if err != nil {
		diagnose(stderr, err)
		return 2
	}
	outcome := dispatch(vault, words, env, stdin)
	if outcome.changed {
		if err := vault.Save(statePath); err != nil {
			diagnose(stderr, err)
			return 2
		}
	}
	if outcome.code != 0 {
		if _, cleanExit := env["BW_CLEANEXIT"]; cleanExit {
			return 0
		}
		diagnose(stderr, outcome.message)
		return outcome.code
	}
	answer := outcome.stdout
	if _, wrapped := env["BW_RESPONSE"]; wrapped {
		answer = `{"success":true,"data":` + answer + `}`
	}
	if _, err := io.WriteString(stdout, answer); err != nil {
		return 1
	}
	return 0
}

// outcome is one command's answer: its exit code, its standard output with no
// trailing newline (the non-terminal shape), and whether it changed the vault.
type outcome struct {
	code    int
	stdout  string
	message string
	changed bool
}

func fail(message string) outcome { return outcome{code: 1, message: message} }

// diagnose writes one line to the caller's standard error. The exit code that
// Run returns carries the failure, so a stream that refuses the line leaves
// the caller nothing it could act on.
func diagnose(stderr io.Writer, message any) {
	_, _ = fmt.Fprintln(stderr, message) //nolint:errcheck // The exit code carries the failure; a refused line leaves the caller nothing to act on.
}

// The command words the fake dispatches on.
const (
	nounItem       = "item"
	nounAttachment = "attachment"
	flagItemID     = "--itemid"
)

// dispatch answers one bw call against the vault. Every call carries
// --nointeraction. Only status answers without a session key, as the real bw does.
func dispatch(vault *Vault, words []string, env map[string]bool, stdin io.Reader) outcome {
	if refused, done := admit(vault, words, env); done {
		return refused
	}
	args := withoutFlags(words, "--nointeraction")
	switch {
	case argsMatch(args, "list", "items", "--search", ""):
		return jsonOutcome(vault.Search(args[3]))
	case argsMatch(args, "get", nounItem, ""):
		return getOutcome(vault, args[2])
	case argsMatch(args, "get", nounAttachment, "", flagItemID, "", "--output", ""):
		return downloadOutcome(vault, args[2], args[4], args[6])
	case argsMatch(args, "encode"):
		return encodeOutcome(stdin)
	case argsMatch(args, "create", nounItem):
		return createOutcome(vault, stdin)
	case argsMatch(args, "edit", nounItem, ""):
		return editOutcome(vault, args[2], stdin)
	case argsMatch(args, "create", nounAttachment, "--file", "", flagItemID, ""):
		return addAttachmentOutcome(vault, args[3], args[5])
	case argsMatch(args, "delete", nounAttachment, "", flagItemID, ""):
		return deleteOutcome(vault, args[4], args[2])
	}
	return fail("unsupported command: " + strings.Join(args, " "))
}

// admit checks what every call needs: a command, --nointeraction, and an
// unlocked session for anything but status. It returns the outcome that
// ends the call, if any.
func admit(vault *Vault, words []string, env map[string]bool) (outcome, bool) {
	if len(words) == 0 {
		return fail("missing command"), true
	}
	if !hasFlag(words, "--nointeraction") {
		return fail("--nointeraction is required"), true
	}
	if args := withoutFlags(words, "--nointeraction"); args[0] == "status" {
		return statusOutcome(vault, args), true
	}
	if _, session := env["BW_SESSION"]; !session {
		return fail("Vault is locked."), true
	}
	return outcome{}, false
}

// argsMatch reports whether the arguments have the pattern's length and
// its words; an empty pattern word matches any argument.
func argsMatch(args []string, pattern ...string) bool {
	if len(args) != len(pattern) {
		return false
	}
	for i, want := range pattern {
		if want != "" && args[i] != want {
			return false
		}
	}
	return true
}

// getOutcome answers one item by ID.
func getOutcome(vault *Vault, id string) outcome {
	item, ok := vault.Get(id)
	if !ok {
		return fail("Not found.")
	}
	return jsonOutcome(item)
}

// deleteOutcome deletes one attachment from an item.
func deleteOutcome(vault *Vault, itemID, attachmentID string) outcome {
	if !vault.DeleteAttachment(itemID, attachmentID) {
		return fail("Not found.")
	}
	return outcome{changed: true}
}

func statusOutcome(vault *Vault, args []string) outcome {
	if len(args) != 1 {
		return fail("unsupported status arguments")
	}
	data, err := json.Marshal(map[string]string{"serverUrl": vault.ServerURL, "status": vault.Status})
	if err != nil {
		return fail(err.Error())
	}
	return outcome{stdout: string(data)}
}

func jsonOutcome(value any) outcome {
	data, err := json.Marshal(value)
	if err != nil {
		return fail(err.Error())
	}
	return outcome{stdout: string(data)}
}

// downloadOutcome writes one attachment into the directory named by --output,
// under the file name the attachment carries, as the real bw does.
func downloadOutcome(vault *Vault, attachmentID, itemID, directory string) outcome {
	item, found := vault.Get(itemID)
	if !found {
		return fail("Not found.")
	}
	var fileName string
	for _, attachment := range item.Attachments {
		if attachment.ID == attachmentID {
			fileName = attachment.FileName
		}
	}
	data, found := vault.ReadAttachment(itemID, attachmentID)
	if !found || fileName == "" {
		return fail("Not found.")
	}
	if err := os.WriteFile(filepath.Join(directory, fileName), data, 0o600); err != nil {
		return fail(err.Error())
	}
	return outcome{}
}

// encodeOutcome base64-encodes standard input, the way bw encode does.
func encodeOutcome(stdin io.Reader) outcome {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return fail(err.Error())
	}
	return outcome{stdout: base64.StdEncoding.EncodeToString(data)}
}

// decodeItem reads the encoded item JSON that standard input carries.
func decodeItem(stdin io.Reader) (Item, string) {
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return Item{}, err.Error()
	}
	decoded, err := base64.StdEncoding.DecodeString(string(raw))
	if err != nil {
		return Item{}, "input is not an encoded item"
	}
	var item Item
	if err := json.Unmarshal(decoded, &item); err != nil {
		return Item{}, "input is not item JSON"
	}
	return item, ""
}

func createOutcome(vault *Vault, stdin io.Reader) outcome {
	item, problem := decodeItem(stdin)
	if problem != "" {
		return fail(problem)
	}
	created := vault.Create(item)
	out := jsonOutcome(created)
	out.changed = true
	return out
}

func editOutcome(vault *Vault, ident string, stdin io.Reader) outcome {
	item, problem := decodeItem(stdin)
	if problem != "" {
		return fail(problem)
	}
	item.ID = ident
	if !vault.Edit(item) {
		return fail("Not found.")
	}
	updated, _ := vault.Get(ident)
	out := jsonOutcome(updated)
	out.changed = true
	return out
}

// addAttachmentOutcome attaches the file at path to the item, under the
// file's base name, which is how the real bw names it.
func addAttachmentOutcome(vault *Vault, path, itemID string) outcome {
	data, err := os.ReadFile(path)
	if err != nil {
		return fail(err.Error())
	}
	item, ok := vault.AddAttachment(itemID, filepath.Base(path), data)
	if !ok {
		return fail("Not found.")
	}
	out := jsonOutcome(item)
	out.changed = true
	return out
}

// splitWrapperArgs separates the wrapper's state and log paths from the bw
// words that follow the `--` marker.
func splitWrapperArgs(argv []string) (string, string, []string, error) {
	var statePath, logPath string
	for index := 0; index < len(argv); index++ {
		switch argv[index] {
		case "--state":
			if index+1 >= len(argv) {
				return "", "", nil, errors.New("--state needs a path")
			}
			statePath = argv[index+1]
			index++
		case "--log":
			if index+1 >= len(argv) {
				return "", "", nil, errors.New("--log needs a path")
			}
			logPath = argv[index+1]
			index++
		case "--":
			if statePath == "" || logPath == "" {
				return "", "", nil, errors.New("the wrapper must name --state and --log")
			}
			return statePath, logPath, argv[index+1:], nil
		default:
			return "", "", nil, errors.New("unexpected wrapper argument")
		}
	}
	return "", "", nil, errors.New("the wrapper must end its flags with --")
}

// environmentNames returns the set of variable names in environ, never their
// values, so no record ever holds a value.
func environmentNames(environ []string) map[string]bool {
	names := map[string]bool{}
	for _, entry := range environ {
		name, _, _ := strings.Cut(entry, "=")
		names[name] = true
	}
	return names
}

// record is one line of the call log: the bw arguments and the sorted names of
// the environment variables the process received.
type record struct {
	Argv        []string `json:"argv"`
	Environment []string `json:"environment"`
}

func appendRecord(logPath string, words []string, env map[string]bool) error {
	names := make([]string, 0, len(env))
	for name := range env {
		names = append(names, name)
	}
	sort.Strings(names)
	line, err := json.Marshal(record{Argv: words, Environment: names})
	if err != nil {
		return err
	}
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		return errors.Join(err, file.Close())
	}
	return file.Close()
}

// ReadLog returns the calls the fake received, in order, from a log file.
func ReadLog(logPath string) ([]record, error) {
	data, err := os.ReadFile(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []record{}, nil
		}
		return nil, err
	}
	calls := []record{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var call record
		if err := json.Unmarshal([]byte(line), &call); err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, nil
}

func hasFlag(words []string, flag string) bool {
	return slices.Contains(words, flag)
}

func withoutFlags(words []string, flag string) []string {
	kept := make([]string, 0, len(words))
	for _, word := range words {
		if word != flag {
			kept = append(kept, word)
		}
	}
	return kept
}
