// The harness catalog and provenance documents.

package application

import (
	"sort"
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// harnessCatalogJSON renders one family's catalog the way the oracle's
// pretty JSON printer does: two-space indent, sorted keys, `": "` between
// every key and value. Every value it writes is a quoted string or an
// integer, so rendering cannot fail.
func harnessCatalogJSON(profile string, sources []harnessSource) string {
	var out strings.Builder
	out.WriteString("{\n")
	out.WriteString("  \"schemaVersion\": 1,\n")
	out.WriteString("  \"profile\": " + repository.Quote(profile) + ",\n")
	out.WriteString("  \"sources\": [")
	if len(sources) != 0 {
		out.WriteString("\n")
		for i, source := range sources {
			out.WriteString("    {\n")
			out.WriteString("      \"id\": " + repository.Quote(source.id) + ",\n")
			out.WriteString("      \"path\": " + repository.Quote(source.path) + ",\n")
			out.WriteString("      \"digest\": " + repository.Quote(source.digest) + "\n")
			if i+1 < len(sources) {
				out.WriteString("    },\n")
			} else {
				out.WriteString("    }\n")
			}
		}
		out.WriteString("  ]\n")
	} else {
		out.WriteString("]\n")
	}
	out.WriteString("}\n")
	return out.String()
}

// harnessProvenanceJSON renders the catalog and, when a model was recorded,
// the resolved model for each tier. Like the catalog, it cannot fail.
func harnessProvenanceJSON(profile string, sources []harnessSource, resolved map[string]string) string {
	catalog := harnessCatalogJSON(profile, sources)
	body := strings.TrimSuffix(catalog, "}\n")
	var out strings.Builder
	out.WriteString(body)
	names := make([]string, 0, len(resolved))
	for name := range resolved {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		out.WriteString("}\n")
		return out.String()
	}
	// The pretty printer joins siblings: the sources array closes with a
	// comma before the recorded models open, not on its own line.
	out.Reset()
	out.WriteString(strings.TrimSuffix(body, "\n") + ",\n")
	out.WriteString("  \"resolvedModels\": {\n")
	for i, name := range names {
		out.WriteString("    " + repository.Quote(name) + ": " + repository.Quote(resolved[name]))
		if i+1 < len(names) {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("  }\n}\n")
	return out.String()
}
