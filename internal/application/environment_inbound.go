// The output of the environment commands: each function runs one use case and
// renders what it returns in the format the invocation asked for.

package application

import (
	"fmt"
	"sort"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	"github.com/wahidyankf/rhino/internal/domain"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func environmentValidate(document *config.Document, tree Tree, format Format) Outcome {
	validation, refused := checkEnvironment(document, tree)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	return renderEnvironmentFindings(validation.findings, validation.inspected, format)
}

func environmentInit(document *config.Document, tree Tree, store EnvironmentStore, apply bool, format Format) Outcome {
	targets, refused := initEnvironment(document, tree, store, apply)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	if !apply {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
				"\"status\":\"planned\",\"targets\":[%s]}\n",
				len(targets), quoteList(targets)))
		}
		return Clean(fmt.Sprintf("[environment-init] planned %d declared targets; pass --apply to write\n", len(targets)))
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-init\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(targets), quoteList(targets)))
	}
	return Clean("[environment-init] created declared targets\n")
}

func environmentBackup(document *config.Document, tree Tree, store EnvironmentStore,
	destination *string, format Format,
) Outcome {
	written, refused := backUpEnvironment(document, tree, store, destination)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-backup\",\"count\":%d,\"destination\":%s,"+
			"\"files\":[%s],\"schemaVersion\":1,\"status\":\"completed\"}\n",
			len(written), repository.Quote(*destination), quoteList(written)))
	}
	return Clean(fmt.Sprintf("[environment-backup] completed %d declared files into %s\n", len(written), *destination))
}

func environmentRestore(document *config.Document, tree Tree, store EnvironmentStore,
	directory *string, force bool, format Format,
) Outcome {
	written, refused := restoreEnvironment(document, tree, store, directory, force)
	if refused != nil {
		return renderEnvironmentRefusal(refused, format)
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"environment-restore\",\"count\":%d,\"schemaVersion\":1,"+
			"\"status\":\"completed\",\"targets\":[%s]}\n",
			len(written), quoteList(written)))
	}
	return Clean("[environment-restore] restored declared targets\n")
}

// environmentTransfer runs env pull, push, or diff.
func environmentTransfer(document *config.Document, tree Tree, ports VaultPorts, invocation *Invocation) Outcome {
	result, failure := transferEnvironment(document, tree, ports, transferRequest{
		operation: strings.TrimPrefix(invocation.Category, "environment-"),
		entries:   invocation.Entries, force: invocation.Force, overwrite: invocation.Overwrite,
	})
	if failure != nil {
		return renderVaultFailure(failure, invocation.Format)
	}
	return renderTransfer(result, invocation.Format)
}

// renderEnvironmentRefusal renders a refused run.
func renderEnvironmentRefusal(refused *environmentRefusal, format Format) Outcome {
	return RefuseWith(format, refused.code, refused.message)
}

// renderEnvironmentFindings renders a validation: 0 clean, 1 findings.
func renderEnvironmentFindings(findings []environmentFinding, inspected int, format Format) Outcome {
	if len(findings) == 0 {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"environment-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", inspected))
		}
		return Clean(fmt.Sprintf("[environment-validate] checked %d declared files, no findings\n", inspected))
	}
	if format == JSON {
		rendered := make([]string, 0, len(findings))
		for _, finding := range findings {
			key := yamlNull
			if finding.hasKey {
				key = repository.Quote(finding.key)
			}
			rendered = append(rendered, fmt.Sprintf("{\"key\":%s,\"path\":%s,\"rule\":%s}",
				key, repository.Quote(finding.path), repository.Quote(finding.rule)))
		}
		return Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"environment-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, finding := range findings {
		if finding.hasKey {
			fmt.Fprintf(&out, "[environment-validate] %s: %s (%s)\n", finding.path, finding.rule, finding.key)
		} else {
			fmt.Fprintf(&out, "[environment-validate] %s: %s\n", finding.path, finding.rule)
		}
	}
	return Outcome{ExitCode: 1, Stderr: out.String()}
}

// renderVaultFailure renders a transfer that did not complete: exit 2 under the
// code, or the failure's own status, with the same error document on standard
// error.
func renderVaultFailure(failure *vaultFailure, format Format) Outcome {
	if failure.exit == 0 {
		return RefuseWith(format, failure.code, failure.message)
	}
	return Outcome{ExitCode: failure.exit, Stderr: domain.Body(format, failure.code, failure.message)}
}

// renderTransfer renders a completed run: 0 clean, 1 findings. The text form
// prints one summary line and the findings on standard error; the JSON form
// carries the findings in its body.
func renderTransfer(result transferResult, format Format) Outcome {
	findings := append([]transferFinding(nil), result.findings...)
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].class != findings[j].class {
			return findings[i].class < findings[j].class
		}
		return findings[i].name < findings[j].name
	})
	code := 0
	if len(findings) > 0 {
		code = 1
	}
	if format == JSON {
		rendered := make([]string, 0, len(findings))
		for _, finding := range findings {
			rendered = append(rendered, fmt.Sprintf("{\"class\":%s,\"name\":%s}",
				repository.Quote(finding.class), repository.Quote(finding.name)))
		}
		status := vaultStatusCompleted
		if code == 1 {
			status = vaultStatusFlagged
		}
		return Outcome{ExitCode: code, Stdout: fmt.Sprintf(
			"{\"command\":%s,\"count\":%d,\"findings\":[%s],\"schemaVersion\":1,\"status\":%s}\n",
			repository.Quote("environment-"+result.operation), len(findings), strings.Join(rendered, ","),
			repository.Quote(status))}
	}
	var stderr strings.Builder
	for _, finding := range findings {
		fmt.Fprintf(&stderr, "[env-%s] %s %s\n", result.operation, finding.class, finding.name)
	}
	stdout := transferSummary(result)
	var stdoutSb478 strings.Builder
	for _, finding := range findings {
		if finding.class == classItemMissing && result.operation == vaultOperationDiff {
			stdoutSb478.WriteString("[env-diff] an item is missing: sync the vault in your own session if you expect it, then diff again\n")
			break
		}
	}
	stdout += stdoutSb478.String()
	return Outcome{ExitCode: code, Stdout: stdout, Stderr: stderr.String()}
}

// transferSummary is the one line text mode prints first. A flagged count
// appears only when non-zero.
func transferSummary(result transferResult) string {
	total := result.tally[statusChanged] + result.tally[statusIdentical] + result.tally[statusFlagged]
	var line string
	switch result.operation {
	case vaultOperationPull:
		line = fmt.Sprintf("[env-pull] %d entries: %d written, %d identical", total, result.tally[statusChanged], result.tally[statusIdentical])
	case vaultOperationPush:
		line = fmt.Sprintf("[env-push] %d entries: %d pushed, %d identical", total, result.tally[statusChanged], result.tally[statusIdentical])
	default:
		line = fmt.Sprintf("[env-diff] %d entries: %d identical", total, result.tally[statusIdentical])
	}
	if flagged := result.tally[statusFlagged]; flagged > 0 {
		line += fmt.Sprintf(", %d flagged", flagged)
	}
	return line + "\n"
}
