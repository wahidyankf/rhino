// Package domain holds closed vocabularies shared by every boundary.
package domain

import (
	"fmt"
	"strings"
)

// ErrorCode is the closed refusal vocabulary in rhino.area.reason form.
type ErrorCode int

// The refusal codes; Code renders each in rhino.area.reason form.
const (
	ArgsUnrecognized ErrorCode = iota
	ArgsIncomplete
	InputUnreadable
	RepositoryUnusable
	ConfigUnusable
	ConfigUndeclared
	PathEscapesRoot
	FileMissing
	FileUnreadable
	FileExists
	FileUnwritable
	GateChildNotFound
	GateChildNotExecutable
	GateChildRefused
	GateUndeclared
	ToolchainFailed
	ToolchainUndeclared
	HarnessRefused
	VaultUnavailable
	VaultRefused
)

// All returns every member in --help publication order.
func All() []ErrorCode {
	return []ErrorCode{
		ArgsUnrecognized,
		ArgsIncomplete,
		InputUnreadable,
		RepositoryUnusable,
		ConfigUnusable,
		ConfigUndeclared,
		PathEscapesRoot,
		FileMissing,
		FileUnreadable,
		FileExists,
		FileUnwritable,
		GateChildNotFound,
		GateChildNotExecutable,
		GateChildRefused,
		GateUndeclared,
		ToolchainFailed,
		ToolchainUndeclared,
		HarnessRefused,
		VaultUnavailable,
		VaultRefused,
	}
}

// String returns the dotted code.
func (c ErrorCode) String() string {
	if name, known := errorCodeNames()[c]; known {
		return name
	}
	return "rhino.args.unrecognized"
}

// errorCodeNames maps each member to its published name.
func errorCodeNames() map[ErrorCode]string {
	return map[ErrorCode]string{
		ArgsUnrecognized:       "rhino.args.unrecognized",
		ArgsIncomplete:         "rhino.args.incomplete",
		InputUnreadable:        "rhino.input.unreadable",
		RepositoryUnusable:     "rhino.repository.unusable",
		ConfigUnusable:         "rhino.config.unusable",
		ConfigUndeclared:       "rhino.config.undeclared",
		PathEscapesRoot:        "rhino.path.escapes-root",
		FileMissing:            "rhino.file.missing",
		FileUnreadable:         "rhino.file.unreadable",
		FileExists:             "rhino.file.exists",
		FileUnwritable:         "rhino.file.unwritable",
		GateChildNotFound:      "rhino.gate.child-not-found",
		GateChildNotExecutable: "rhino.gate.child-not-executable",
		GateChildRefused:       "rhino.gate.child-refused",
		GateUndeclared:         "rhino.gate.undeclared",
		ToolchainFailed:        "rhino.toolchain.failed",
		ToolchainUndeclared:    "rhino.toolchain.undeclared",
		HarnessRefused:         "rhino.harness.refused",
		VaultUnavailable:       "rhino.vault.unavailable",
		VaultRefused:           "rhino.vault.refused",
	}
}

// Format selects the refusal rendering.
type Format int

// The two refusal renderings: plain text or one JSON document.
const (
	Text Format = iota
	JSON
)

// Quote renders a JSON string for one value.
func Quote(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, reader := range value {
		switch reader {
		case '"':
			out.WriteString("\\\"")
		case '\\':
			out.WriteString("\\\\")
		case '\n':
			out.WriteString("\\n")
		case '\r':
			out.WriteString("\\r")
		case '\t':
			out.WriteString("\\t")
		default:
			if reader < ' ' {
				fmt.Fprintf(&out, "\\u%04x", reader)
			} else {
				out.WriteRune(reader)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

// Body renders a refusal for the requested format.
func Body(format Format, code ErrorCode, message string) string {
	message = strings.TrimRight(message, "\n")
	if format == JSON {
		return fmt.Sprintf("{\"schemaVersion\":1,\"error\":{\"code\":%s,\"message\":%s}}\n",
			Quote(code.String()), Quote(message))
	}
	return fmt.Sprintf("rhino: %s\n", message)
}
