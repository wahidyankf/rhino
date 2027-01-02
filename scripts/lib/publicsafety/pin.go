package publicsafety

// The pinned scanner. No other source or version is approved.
const (
	scannerVersion = "3.97.1"
	scannerName    = "trufflehog"
	releaseURL     = "https://github.com/trufflesecurity/trufflehog/releases/download/v"
)

// pin is one supported platform and the digest of its release archive.
type pin struct {
	platform string
	digest   string
}

// pins lists the closed platform matrix with the GitHub release-asset digests.
// A mismatch is a scan error rather than a warning.
func pins() []pin {
	return []pin{
		{"darwin_amd64", "1515710bb16be5653ca9986c27ecd1a0e7536fc6e53ad46f7100992692f6a05f"},
		{"darwin_arm64", "1af86cf30c1cc5c1735ec6af9292b399ec9bed3ff1b30be13fcbfd4a30ab449a"},
		{"linux_amd64", "f863ea3a8d786f7d097870496c977944cce7372a2fe1e56707d965016e543ece"},
		{"linux_arm64", "57bfcc0988aae3f2ef97e74abe1138cf37a8fbd84dd26299062c77a6a6b125dd"},
	}
}

// approvedDigest returns the digest of the platform's archive.
func approvedDigest(platform string) (string, bool) {
	for _, candidate := range pins() {
		if candidate.platform == platform {
			return candidate.digest, true
		}
	}
	return "", false
}

// pinReport is what --print-pin prints.
func pinReport() []string {
	report := append(make([]string, 0, len(pins())+1), scannerName+" "+scannerVersion)
	for _, candidate := range pins() {
		report = append(report, candidate.platform+" "+candidate.digest)
	}
	return report
}

// platformName names the host's platform. The override can only narrow what
// runs: a platform outside the matrix has no digest, and one inside it still
// has to match.
func platformName(dependencies Dependencies) (string, bool) {
	if override := dependencies.Getenv("PUBLIC_SAFETY_PLATFORM"); override != "" {
		return override, true
	}
	system, machine := dependencies.System, dependencies.Machine
	if (system != "darwin" && system != "linux") || (machine != "amd64" && machine != "arm64") {
		return "", false
	}
	return system + "_" + machine, true
}
