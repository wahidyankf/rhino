package cli

import (
	"fmt"
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// Format selects how a result or a refusal is written.
type Format int

// The two renderings: plain text or one JSON document.
const (
	Text Format = iota
	JSON
)

// Body renders a refusal for the requested format.
func Body(format Format, code repository.ErrorCode, message string) string {
	message = strings.TrimRight(message, "\n")
	if format == JSON {
		return fmt.Sprintf("{\"schemaVersion\":1,\"error\":{\"code\":%s,\"message\":%s}}\n",
			repository.Quote(code.String()), repository.Quote(message))
	}
	return fmt.Sprintf("rhino: %s\n", message)
}
