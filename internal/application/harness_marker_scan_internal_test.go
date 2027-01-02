package application

// harnessStaleMarkers runs the marker scan and renders its refusal, so the
// scan's tests read the outcome a command would give.
func harnessStaleMarkers(decoded *harnessConfig, tree Tree, plan *harnessPlanResult, excluded []string, format Format) ([]string, Outcome, bool) {
	markers, refused := harnessMarkerScan(decoded, tree, plan, excluded)
	if refused != nil {
		return nil, renderHarnessRefusal(refused, format), true
	}
	return markers, Outcome{}, false
}
