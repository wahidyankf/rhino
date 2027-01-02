// The output of the toolchain commands: each function runs one use case and
// renders what it returns in the format the invocation asked for.

package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application"
	"github.com/wahidyankf/rhino/internal/application/config"
	platformcli "github.com/wahidyankf/rhino/internal/platform/cli"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func toolchainValidate(document *config.Document, runner application.ToolchainRunner, format platformcli.Format) platformcli.Outcome {
	validation, failure := application.CheckToolchains(document, runner)
	if failure != nil {
		return renderToolchainFailure(failure, format)
	}
	if len(validation.Findings) == 0 {
		if format == platformcli.JSON {
			return platformcli.Clean(fmt.Sprintf("{\"command\":\"toolchain-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", validation.Inspected))
		}
		return platformcli.Clean(fmt.Sprintf("[toolchain-validate] checked %d declared toolchains, no findings\n",
			validation.Inspected))
	}
	return renderToolchainFindings(validation.Findings, format)
}

// renderToolchainFailure renders a refused run. A child that could not be
// started keeps its own exit status.
func renderToolchainFailure(failure *application.ToolchainFailure, format platformcli.Format) platformcli.Outcome {
	outcome := platformcli.RefuseWith(format, failure.Code, failure.Message)
	if start, ok := errors.AsType[*application.ChildStartError](failure.Cause); ok {
		outcome.ExitCode = start.Status
	}
	return outcome
}

// renderToolchainFindings reports the failed probes with exit status 1.
func renderToolchainFindings(findings []application.ToolchainFinding, format platformcli.Format) platformcli.Outcome {
	if format == platformcli.JSON {
		rendered := make([]string, 0, len(findings))
		for _, found := range findings {
			rendered = append(rendered, fmt.Sprintf("{\"rule\":%s,\"toolchain\":%s}",
				repository.Quote(found.Rule), repository.Quote(found.ID)))
		}
		return platformcli.Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"toolchain-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, found := range findings {
		fmt.Fprintf(&out, "[toolchain-validate] %s: %s\n", found.ID, found.Rule)
	}
	return platformcli.Outcome{ExitCode: 1, Stderr: out.String()}
}

// provisionToolchains plans each supported provision vector by default.
// --apply is the explicit confirmation that starts the declared no-shell
// children in declaration order. goos is the host's Go GOOS value.
func provisionToolchains(document *config.Document, runner application.ToolchainRunner, goos string, apply bool, format platformcli.Format) platformcli.Outcome {
	planned, failure := application.ProvisionDeclared(document, runner, goos, apply)
	if failure != nil {
		return renderToolchainFailure(failure, format)
	}
	if !apply {
		ids := make([]string, 0, len(planned))
		for _, item := range planned {
			ids = append(ids, item.ID())
		}
		if format == platformcli.JSON {
			return platformcli.Clean(fmt.Sprintf("{\"command\":\"toolchain-provision\",\"count\":%d,"+
				"\"schemaVersion\":1,\"status\":\"planned\",\"toolchains\":[%s]}\n",
				len(planned), quoteList(ids)))
		}
		return platformcli.Clean(fmt.Sprintf("[toolchain-provision] planned %d declared toolchains; pass --apply to run\n",
			len(planned)))
	}
	if format == platformcli.JSON {
		return platformcli.Clean(fmt.Sprintf("{\"command\":\"toolchain-provision\",\"count\":%d,"+
			"\"schemaVersion\":1,\"status\":\"completed\"}\n", len(planned)))
	}
	return platformcli.Clean(fmt.Sprintf("[toolchain-provision] completed %d declared toolchains\n", len(planned)))
}
