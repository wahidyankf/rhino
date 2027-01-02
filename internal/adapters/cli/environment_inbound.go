// The output of the environment commands: each function runs one use case and
// renders what it returns in the format the invocation asked for.

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

const (
	// jsonNull is the JSON literal of an absent value.
	jsonNull = "null"
	// vaultStatusCompleted and vaultStatusFlagged are the statuses of a
	// completed vault run: without findings, and with them.
	vaultStatusCompleted = "completed"
	vaultStatusFlagged   = "findings"
)

func environmentValidate(document *config.Document, tree repositoryapp.Tree, format platformcli.Format) platformcli.Outcome {
	validation, refused := application.CheckEnvironment(document, tree)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	return renderEnvironmentFindings(validation.Findings, validation.Inspected, format)
}

func environmentInit(document *config.Document, tree repositoryapp.Tree, store application.EnvironmentStore, apply bool, format platformcli.Format) platformcli.Outcome {
	targets, refused := application.InitEnvironment(document, tree, store, apply)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	if !apply {
		if format == platformcli.JSON {
			return platformcli.Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
				"\"status\":\"planned\",\"targets\":[%s]}\n",
				len(targets), quoteList(targets)))
		}
		return platformcli.Clean(fmt.Sprintf("[environment-init] planned %d declared targets; pass --apply to write\n", len(targets)))
	}
	if format == platformcli.JSON {
		return platformcli.Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(targets), quoteList(targets)))
	}
	return platformcli.Clean("[environment-init] created declared targets\n")
}

func environmentBackup(document *config.Document, tree repositoryapp.Tree, store application.EnvironmentStore,
	destination *string, format platformcli.Format,
) platformcli.Outcome {
	written, refused := application.BackUpEnvironment(document, tree, store, destination)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	if format == platformcli.JSON {
		return platformcli.Clean(fmt.Sprintf("{\"command\":\"environment-backup\",\"count\":%d,\"destination\":%s,"+
			"\"files\":[%s],\"schemaVersion\":1,\"status\":\"completed\"}\n",
			len(written), repository.Quote(*destination), quoteList(written)))
	}
	return platformcli.Clean(fmt.Sprintf("[environment-backup] completed %d declared files into %s\n", len(written), *destination))
}

func environmentRestore(document *config.Document, tree repositoryapp.Tree, store application.EnvironmentStore,
	directory *string, force bool, format platformcli.Format,
) platformcli.Outcome {
	written, refused := application.RestoreEnvironment(document, tree, store, directory, force)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	if format == platformcli.JSON {
		return platformcli.Clean(fmt.Sprintf("{\"command\":\"environment-restore\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(written), quoteList(written)))
	}
	return platformcli.Clean("[environment-restore] restored declared targets\n")
}

// environmentTransfer runs env pull, push, or diff.
func environmentTransfer(document *config.Document, tree repositoryapp.Tree, ports application.VaultPorts, invocation *platformcli.Invocation) platformcli.Outcome {
	result, failure := application.TransferEnvironment(document, tree, ports, application.TransferRequest{
		Operation: strings.TrimPrefix(invocation.Category, "environment-"),
		Entries:   invocation.Entries, Force: invocation.Force, Overwrite: invocation.Overwrite,
	})
	if failure != nil {
		return renderVaultFailure(failure, invocation.Format)
	}
	return renderTransfer(result, invocation.Format)
}

// renderEnvironmentRefusal renders a refused run.
func renderEnvironmentRefusal(refused *application.EnvironmentRefusal, format platformcli.Format) platformcli.Outcome {
	return platformcli.RefuseWith(format, refused.Code, refused.Message)
}

// renderEnvironmentFindings renders a validation: 0 clean, 1 findings.
func renderEnvironmentFindings(findings []application.EnvironmentFinding, inspected int, format platformcli.Format) platformcli.Outcome {
	if len(findings) == 0 {
		if format == platformcli.JSON {
			return platformcli.Clean(fmt.Sprintf("{\"command\":\"environment-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", inspected))
		}
		return platformcli.Clean(fmt.Sprintf("[environment-validate] checked %d declared files, no findings\n", inspected))
	}
	if format == platformcli.JSON {
		rendered := make([]string, 0, len(findings))
		for _, finding := range findings {
			key := jsonNull
			if finding.HasKey {
				key = repository.Quote(finding.Key)
			}
			rendered = append(rendered, fmt.Sprintf("{\"key\":%s,\"path\":%s,\"rule\":%s}",
				key, repository.Quote(finding.Path), repository.Quote(finding.Rule)))
		}
		return platformcli.Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"environment-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, finding := range findings {
		if finding.HasKey {
			fmt.Fprintf(&out, "[environment-validate] %s: %s (%s)\n", finding.Path, finding.Rule, finding.Key)
		} else {
			fmt.Fprintf(&out, "[environment-validate] %s: %s\n", finding.Path, finding.Rule)
		}
	}
	return platformcli.Outcome{ExitCode: 1, Stderr: out.String()}
}

// renderVaultFailure renders a transfer that did not complete: exit 2 under the
// code, or the failure's own status, with the same error document on standard
// error.
func renderVaultFailure(failure *application.VaultFailure, format platformcli.Format) platformcli.Outcome {
	if failure.Exit == 0 {
		return platformcli.RefuseWith(format, failure.Code, failure.Message)
	}
	return platformcli.Outcome{ExitCode: failure.Exit, Stderr: platformcli.Body(format, failure.Code, failure.Message)}
}

// renderTransfer renders a completed run: 0 clean, 1 findings. The text form
// prints one summary line and the findings on standard error; the JSON form
// carries the findings in its body.
func renderTransfer(result application.TransferResult, format platformcli.Format) platformcli.Outcome {
	findings := append([]application.TransferFinding(nil), result.Findings...)
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Class != findings[j].Class {
			return findings[i].Class < findings[j].Class
		}
		return findings[i].Name < findings[j].Name
	})
	code := 0
	if len(findings) > 0 {
		code = 1
	}
	if format == platformcli.JSON {
		rendered := make([]string, 0, len(findings))
		for _, finding := range findings {
			rendered = append(rendered, fmt.Sprintf("{\"class\":%s,\"name\":%s}",
				repository.Quote(finding.Class), repository.Quote(finding.Name)))
		}
		status := vaultStatusCompleted
		if code == 1 {
			status = vaultStatusFlagged
		}
		return platformcli.Outcome{ExitCode: code, Stdout: fmt.Sprintf(
			"{\"command\":%s,\"count\":%d,\"findings\":[%s],\"schemaVersion\":1,\"status\":%s}\n",
			repository.Quote("environment-"+result.Operation), len(findings), strings.Join(rendered, ","),
			repository.Quote(status))}
	}
	var stderr strings.Builder
	for _, finding := range findings {
		fmt.Fprintf(&stderr, "[env-%s] %s %s\n", result.Operation, finding.Class, finding.Name)
	}
	stdout := transferSummary(result)
	var stdoutSb478 strings.Builder
	for _, finding := range findings {
		if finding.Class == application.ClassItemMissing && result.Operation == application.VaultOperationDiff {
			stdoutSb478.WriteString("[env-diff] an item is missing: sync the vault in your own session if you expect it, then diff again\n")
			break
		}
	}
	stdout += stdoutSb478.String()
	return platformcli.Outcome{ExitCode: code, Stdout: stdout, Stderr: stderr.String()}
}

// transferSummary is the one line text mode prints first. A flagged count
// appears only when non-zero.
func transferSummary(result application.TransferResult) string {
	total := result.Tally[application.StatusChanged] + result.Tally[application.StatusIdentical] + result.Tally[application.StatusFlagged]
	var line string
	switch result.Operation {
	case application.VaultOperationPull:
		line = fmt.Sprintf("[env-pull] %d entries: %d written, %d identical", total, result.Tally[application.StatusChanged], result.Tally[application.StatusIdentical])
	case application.VaultOperationPush:
		line = fmt.Sprintf("[env-push] %d entries: %d pushed, %d identical", total, result.Tally[application.StatusChanged], result.Tally[application.StatusIdentical])
	default:
		line = fmt.Sprintf("[env-diff] %d entries: %d identical", total, result.Tally[application.StatusIdentical])
	}
	if flagged := result.Tally[application.StatusFlagged]; flagged > 0 {
		line += fmt.Sprintf(", %d flagged", flagged)
	}
	return line + "\n"
}

// quoteList renders values as the elements of a JSON string array.
func quoteList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, repository.Quote(value))
	}
	return strings.Join(quoted, ",")
}
