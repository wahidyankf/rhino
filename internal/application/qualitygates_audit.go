// The quality-gate audit of the declared tree.

package application

import (
	"sort"
	"strings"

	repository "github.com/wahidyankf/rhino/internal/repository/domain"
)

// qualityAudit is one run over the declared workflow layout.
type qualityAudit struct {
	tree   Tree
	policy qualityGatesPolicy
	budget *wordBudget
	report *Report
	// scanned holds every path already listed as scanned: a gate that is
	// also a split workflow's entrypoint is read by two rules but
	// inspected once.
	scanned map[string]bool
}

// auditQualityGates checks the declared layout. A refusal reason with its
// code means the run could not happen at all; the report it returns then is
// never nil, but holds only what was checked before the refusal.
func auditQualityGates(tree Tree, policy qualityGatesPolicy, budget *wordBudget) (*Report, *string, repository.ErrorCode) {
	audit := &qualityAudit{
		tree:    tree,
		policy:  policy,
		budget:  budget,
		report:  NewReport(qualityGatesCategory, subjectFile),
		scanned: map[string]bool{},
	}
	for _, declared := range []string{policy.root, policy.agents} {
		if tree.PassesThroughLink(declared) {
			reason := declared + ": passes through a symbolic link, which RHINO never follows"
			return audit.report, &reason, repository.FileUnreadable
		}
	}
	audit.workflowRoot()
	if reason, code := audit.moduleDirectories(); reason != nil {
		return audit.report, reason, code
	}
	audit.placement()
	audit.families()
	if reason, code := audit.gates(); reason != nil {
		return audit.report, reason, code
	}
	if reason, code := audit.propagations(); reason != nil {
		return audit.report, reason, code
	}
	return audit.report, nil, repository.ConfigUnusable
}

// group names one declared workflow group under the workflow root.
func (a *qualityAudit) group(name string) string {
	return a.policy.root + "/" + name
}

// gateDirectory names the one group holding every gate and propagation.
func (a *qualityAudit) gateDirectory() string {
	return a.group(a.policy.gateGroup)
}

// present answers whether a path reads as a file: an unreadable file is
// present but unread, never absent.
func (a *qualityAudit) present(path string) bool {
	_, readErr := a.tree.Read(path)
	return readErr == nil || readErr.Kind != ReadMissing
}

// read reads one file as text, listing it as scanned exactly once.
func (a *qualityAudit) read(path string) (string, *string, repository.ErrorCode) {
	text, readErr := a.tree.Read(path)
	if readErr != nil {
		var reason string
		switch readErr.Kind {
		case ReadMissing:
			reason = path + ": vanished while it was read"
		case ReadNotText:
			reason = path + ": holds no text"
		default:
			reason = path + ": " + readErr.Reason
		}
		code := repository.FileUnreadable
		return "", &reason, code
	}
	if !a.scanned[path] {
		a.scanned[path] = true
		a.report.Scanned = append(a.report.Scanned, path)
		a.report.Inspected++
	}
	return text, nil, repository.ConfigUnusable
}

// found attaches the rule a finding answers to, then records it.
func (a *qualityAudit) found(rule string, finding Finding) {
	finding.Details = append(finding.Details, TextDetail("rule", rule))
	a.report.Findings = append(a.report.Findings, finding)
}

// workflowRoot applies QG01: the workflow root holds its index and the
// declared groups only.
func (a *qualityAudit) workflowRoot() {
	for _, entry := range a.tree.Children(a.policy.root) {
		name := baseName(entry)
		allowed := name == qualityIndexName
		if a.tree.IsDirectory(entry) {
			allowed = containsName(a.policy.groups, name)
		}
		if !allowed {
			a.found("QG01", NewFinding("unexpected-workflow-entry", entry,
				"the workflow root holds only its README and the declared groups"))
		}
	}
}

// moduleDirectories applies QG10 and QG11: every directory inside a group is
// one workflow's modules, beside that workflow's entrypoint and listed by
// its index.
func (a *qualityAudit) moduleDirectories() (*string, repository.ErrorCode) {
	for _, group := range a.policy.groups {
		for _, directory := range a.tree.Children(a.group(group)) {
			if a.tree.IsDirectory(directory) {
				if reason, code := a.moduleDirectory(directory); reason != nil {
					return reason, code
				}
			}
		}
	}
	return nil, repository.ConfigUnusable
}

func (a *qualityAudit) moduleDirectory(directory string) (*string, repository.ErrorCode) {
	entrypoint := directory + ".md"
	paired := a.present(entrypoint)
	if !paired {
		a.found("QG10", NewFinding("unpaired-workflow-module-directory", directory,
			"a module directory sits beside a workflow file of the same name"))
	}
	modules, indexed := a.moduleEntries(directory)
	if reason, code := a.moduleIndex(directory, indexed, modules); reason != nil {
		return reason, code
	}
	if a.budget == nil || !paired || len(modules) == 0 {
		return nil, repository.ConfigUnusable
	}
	return a.moduleSplit(entrypoint, modules)
}

// moduleEntries lists, sorted, the module files a module directory holds,
// reports whether it holds its README index, and flags any other entry.
func (a *qualityAudit) moduleEntries(directory string) ([]string, bool) {
	var modules []string
	indexed := false
	for _, entry := range a.tree.Children(directory) {
		file := !a.tree.IsDirectory(entry)
		name := baseName(entry)
		switch {
		case file && name == qualityIndexName:
			indexed = true
		case file && isModuleName(name):
			modules = append(modules, entry)
		default:
			a.found("QG10", NewFinding("unexpected-workflow-module-entry", entry,
				"a module directory holds only README.md and NNN-*.md modules"))
		}
	}
	sort.Strings(modules)
	return modules, indexed
}

// moduleIndex flags a missing README index and each module it does not list.
func (a *qualityAudit) moduleIndex(directory string, indexed bool, modules []string) (*string, repository.ErrorCode) {
	index := directory + "/" + qualityIndexName
	if !indexed {
		a.found("QG10", NewFinding("missing-workflow-module-index", index,
			"a module directory carries a README listing its modules"))
		return nil, repository.ConfigUnusable
	}
	text, reason, code := a.read(index)
	if reason != nil {
		return reason, code
	}
	listed := readmeTargets(index, text)
	for _, module := range modules {
		if !listed[module] {
			a.found("QG10", NewFinding("unlisted-workflow-module", module,
				"the module directory's README does not list this module"))
		}
	}
	return nil, repository.ConfigUnusable
}

// moduleSplit flags a workflow whose modules, joined back with it, would fit
// its word budget as one file.
func (a *qualityAudit) moduleSplit(entrypoint string, modules []string) (*string, repository.ErrorCode) {
	limit := a.budget.limit(entrypoint)
	if limit == nil {
		return nil, repository.ConfigUnusable
	}
	words := 0
	for _, path := range append([]string{entrypoint}, modules...) {
		text, reason, code := a.read(path)
		if reason != nil {
			return reason, code
		}
		words += a.budget.countWords(text)
	}
	if words <= *limit {
		finding := NewFinding("unnecessary-workflow-split", entrypoint,
			"the workflow and its modules fit the word budget as one file")
		finding.Details = append(finding.Details, CountDetail("words", words))
		finding.Details = append(finding.Details, CountDetail("limit", *limit))
		a.found("QG11", finding)
	}
	return nil, repository.ConfigUnusable
}

// placement applies QG03: a gate or propagation sits directly in the gate
// group, and only for a declared family.
func (a *qualityAudit) placement() {
	gateDirectory := a.gateDirectory()
	prefix := a.policy.root + "/"
	declared := a.declared()
	for _, path := range a.tree.Files() {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		family, ok := gateFamily(path)
		if !ok {
			continue
		}
		if parentDir(path) != gateDirectory {
			a.found("QG03", NewFinding("misplaced-quality-gate-file", path,
				"every gate and propagation sits directly in the gate group"))
		} else if !declared[family] {
			finding := NewFinding("undeclared-quality-gate-family", path, "the gate family is not declared")
			finding.Details = append(finding.Details, TextDetail("family", family))
			a.found("QG03", finding)
		}
	}
}

// declared lists every declared gate family.
func (a *qualityAudit) declared() map[string]bool {
	declared := map[string]bool{}
	for _, gate := range a.policy.gates {
		declared[gate.family] = true
	}
	return declared
}

// families applies QG02 and QG08: each declared family holds its gate, its
// propagation, its judge, and its repairer.
func (a *qualityAudit) families() {
	gateDirectory := a.gateDirectory()
	ordered := append([]qualityGateFamily(nil), a.policy.gates...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].family < ordered[j].family })
	for _, gate := range ordered {
		for _, suffix := range []string{qualityGateSuffix, qualityPropagationSfx} {
			path := gateDirectory + "/" + gate.family + suffix
			if !a.present(path) {
				finding := NewFinding("missing-quality-gate-file", path, "a declared gate family has no file here")
				finding.Details = append(finding.Details, TextDetail("family", gate.family))
				a.found("QG02", finding)
			}
		}
		roles := []struct {
			role  string
			agent string
		}{
			{"judge", gate.judgeAgent()},
			{"repairer", gate.repairAgent()},
		}
		for _, role := range roles {
			path := a.policy.agents + "/" + role.agent + ".md"
			if !a.present(path) {
				finding := NewFinding("missing-gate-agent", path, "a declared gate family has no agent here")
				finding.Details = append(finding.Details, TextDetail("family", gate.family))
				finding.Details = append(finding.Details, TextDetail("role", role.role))
				finding.Details = append(finding.Details, TextDetail("agent", role.agent))
				a.found("QG08", finding)
			}
		}
	}
}

// gateFiles lists the gate or propagation files directly in the gate group.
func (a *qualityAudit) gateFiles(suffix string) []string {
	var out []string
	for _, path := range a.tree.Children(a.gateDirectory()) {
		if a.tree.IsDirectory(path) {
			continue
		}
		if _, ok := gateFamily(path); !ok || !strings.HasSuffix(path, suffix) {
			continue
		}
		out = append(out, path)
	}
	return out
}

// gates applies QG04, QG06, and QG07, for every gate in the gate group.
func (a *qualityAudit) gates() (*string, repository.ErrorCode) {
	for _, path := range a.gateFiles(qualityGateSuffix) {
		text, reason, code := a.read(path)
		if reason != nil {
			return reason, code
		}
		document := parseQualityDocument(text)
		a.gateHeadings(path, document)
		a.cycleCeiling(path, document)
		a.retiredInputs(path, text)
		a.verdicts(path, document)
	}
	return nil, repository.ConfigUnusable
}

// gateHeadings applies QG04: the declared gate headings, all present, in
// declared order.
func (a *qualityAudit) gateHeadings(path string, document qualityDocument) {
	furthest := -1
	for _, heading := range a.policy.gateHeadings {
		position, line, ok := document.heading(heading)
		if !ok {
			finding := NewFinding("missing-gate-heading", path, "a required gate heading is absent")
			finding.Details = append(finding.Details, TextDetail("heading", heading))
			a.found("QG04", finding)
			continue
		}
		if position < furthest {
			finding := NewFinding("gate-heading-out-of-order", path, "a required gate heading appears before one it must follow")
			finding.Line = &line
			finding.Details = append(finding.Details, TextDetail("heading", heading))
			a.found("QG04", finding)
			continue
		}
		furthest = position
	}
}

// cycleCeiling applies QG06: the cycle input's values and default stay
// within 1 to 3.
func (a *qualityAudit) cycleCeiling(path string, document qualityDocument) {
	rows := qualityCycleRows(document)
	if len(rows) == 0 {
		a.found("QG06", NewFinding("unbounded-gate-cycles", path,
			"the gate declares no max-cycles input bounded by 1 to 3"))
	}
	for _, row := range rows {
		if !qualityCycleBounded(row.cells) {
			finding := NewFinding("unbounded-gate-cycles", path,
				"the max-cycles input allows a value or default outside 1 to 3")
			finding.Line = &row.line
			a.found("QG06", finding)
		}
	}
}

// retiredInputs applies QG06: no gate names a retired input anywhere in its
// text.
func (a *qualityAudit) retiredInputs(path, text string) {
	for _, input := range a.policy.retiredInputs {
		for number, line := range strings.Split(text, "\n") {
			if namesQualityToken(line, input) {
				at := number + 1
				finding := NewFinding("retired-gate-input", path, "the gate names a retired input")
				finding.Line = &at
				finding.Details = append(finding.Details, TextDetail("input", input))
				a.found("QG06", finding)
				break
			}
		}
	}
}

// verdicts applies QG07: the verdict section names only declared verdicts.
func (a *qualityAudit) verdicts(path string, document qualityDocument) {
	position, start, ok := document.heading(a.policy.verdictHeading)
	if !ok {
		return
	}
	end := -1
	if position+1 < len(document.headings) {
		end = document.headings[position+1].number
	}
	for _, line := range document.lines {
		if line.number <= start || (end >= 0 && line.number >= end) {
			continue
		}
		for _, span := range qualityCodeSpans(line.text) {
			if !isVerdictShape(span) {
				continue
			}
			if !containsName(a.policy.verdicts, span) {
				finding := NewFinding("unknown-gate-verdict", path,
					"the gate names a verdict outside the declared verdicts")
				finding.Line = &line.number
				finding.Details = append(finding.Details, TextDetail("verdict", span))
				a.found("QG07", finding)
			}
		}
	}
}

// propagations applies QG05: every declared propagation heading is present.
func (a *qualityAudit) propagations() (*string, repository.ErrorCode) {
	for _, path := range a.gateFiles(qualityPropagationSfx) {
		text, reason, code := a.read(path)
		if reason != nil {
			return reason, code
		}
		document := parseQualityDocument(text)
		for _, heading := range a.policy.propagationHeading {
			if _, _, ok := document.heading(heading); !ok {
				finding := NewFinding("missing-propagation-heading", path, "a required propagation heading is absent")
				finding.Details = append(finding.Details, TextDetail("heading", heading))
				a.found("QG05", finding)
			}
		}
	}
	return nil, repository.ConfigUnusable
}
