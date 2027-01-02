package domain_test

import (
	"strings"
	"testing"

	"github.com/wahidyankf/rhino/internal/domain"
	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

func TestBodyRendersTextAndJSON(t *testing.T) {
	t.Parallel()

	text := domain.Body(domain.Text, repository.ArgsUnrecognized, "no such flag\n")
	if text != "rhino: no such flag\n" {
		t.Fatalf("unexpected text body %q", text)
	}
	json := domain.Body(domain.JSON, repository.GateChildNotFound, "gate `a`: gone")
	expected := "{\"schemaVersion\":1,\"error\":{\"code\":\"rhino.gate.child-not-found\",\"message\":\"gate `a`: gone\"}}\n"
	if json != expected {
		t.Fatalf("unexpected json body %q", json)
	}
}

func TestBodyEscapesMessage(t *testing.T) {
	t.Parallel()

	json := domain.Body(domain.JSON, repository.FileUnreadable, "a \"quoted\" \\ path\twith\r\nbreaks\x01")
	if strings.Count(json, "\n") != 1 {
		t.Fatalf("message broke the document: %q", json)
	}
	for _, want := range []string{"\\\"quoted\\\"", "\\\\", "\\t", "\\r", "\\n", "\\u0001"} {
		if !strings.Contains(json, want) {
			t.Fatalf("missing escape %s in %q", want, json)
		}
	}
}
