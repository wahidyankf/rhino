// The output of the toolchain commands: each function runs one use case and
// renders what it returns in the format the invocation asked for.

package application

import (
	"errors"
	"fmt"
	"strings"

	"github.com/wahidyankf/rhino/internal/application/config"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func toolchainValidate(document *config.Document, runner ToolchainRunner, format Format) Outcome {
	validation, failure := checkToolchains(document, runner)
	if failure != nil {
		return renderToolchainFailure(failure, format)
	}
	if len(validation.findings) == 0 {
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"toolchain-validate\",\"exitCode\":0,"+
				"\"inspected\":%d,\"schemaVersion\":1}\n", validation.inspected))
		}
		return Clean(fmt.Sprintf("[toolchain-validate] checked %d declared toolchains, no findings\n",
			validation.inspected))
	}
	return renderToolchainFindings(validation.findings, format)
}

// renderToolchainFailure renders a refused run. A child that could not be
// started keeps its own exit status.
func renderToolchainFailure(failure *toolchainFailure, format Format) Outcome {
	outcome := RefuseWith(format, failure.code, failure.message)
	if start, ok := errors.AsType[*ChildStartError](failure.cause); ok {
		outcome.ExitCode = start.Status
	}
	return outcome
}

// renderToolchainFindings reports the failed probes with exit status 1.
func renderToolchainFindings(findings []toolchainFinding, format Format) Outcome {
	if format == JSON {
		rendered := make([]string, 0, len(findings))
		for _, found := range findings {
			rendered = append(rendered, fmt.Sprintf("{\"rule\":%s,\"toolchain\":%s}",
				repository.Quote(found.rule), repository.Quote(found.id)))
		}
		return Outcome{ExitCode: 1, Stdout: fmt.Sprintf(
			"{\"command\":\"toolchain-validate\",\"exitCode\":1,\"findings\":[%s],\"schemaVersion\":1}\n",
			strings.Join(rendered, ","))}
	}
	var out strings.Builder
	for _, found := range findings {
		fmt.Fprintf(&out, "[toolchain-validate] %s: %s\n", found.id, found.rule)
	}
	return Outcome{ExitCode: 1, Stderr: out.String()}
}

// provisionToolchains plans each supported provision vector by default.
// --apply is the explicit confirmation that starts the declared no-shell
// children in declaration order. goos is the host's Go GOOS value.
func provisionToolchains(document *config.Document, runner ToolchainRunner, goos string, apply bool, format Format) Outcome {
	planned, failure := provisionDeclared(document, runner, goos, apply)
	if failure != nil {
		return renderToolchainFailure(failure, format)
	}
	if !apply {
		ids := make([]string, 0, len(planned))
		for _, item := range planned {
			ids = append(ids, item.entry.id)
		}
		if format == JSON {
			return Clean(fmt.Sprintf("{\"command\":\"toolchain-provision\",\"count\":%d,"+
				"\"schemaVersion\":1,\"status\":\"planned\",\"toolchains\":[%s]}\n",
				len(planned), quoteList(ids)))
		}
		return Clean(fmt.Sprintf("[toolchain-provision] planned %d declared toolchains; pass --apply to run\n",
			len(planned)))
	}
	if format == JSON {
		return Clean(fmt.Sprintf("{\"command\":\"toolchain-provision\",\"count\":%d,"+
			"\"schemaVersion\":1,\"status\":\"completed\"}\n", len(planned)))
	}
	return Clean(fmt.Sprintf("[toolchain-provision] completed %d declared toolchains\n", len(planned)))
}
