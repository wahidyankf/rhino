package application

import "testing"

// The platform names a provision declaration uses are the contract's names:
// the Rust oracle reads std::env::consts::OS, which says macos where Go says
// darwin.

func TestPlatformNameUsesTheContractSpelling(t *testing.T) {
	t.Parallel()

	for goos, want := range map[string]string{
		"darwin":    "macos",
		"linux":     "linux",
		"windows":   "windows",
		"freebsd":   "freebsd",
		"netbsd":    "netbsd",
		"openbsd":   "openbsd",
		"dragonfly": "dragonfly",
		"solaris":   "solaris",
		"illumos":   "illumos",
		"android":   "android",
		"ios":       "ios",
		"aix":       "aix",
		// Go targets the oracle has no platform name for pass through unchanged.
		"js":     "js",
		"plan9":  "plan9",
		"wasip1": "wasip1",
	} {
		if got := platformName(goos); got != want {
			t.Errorf("platformName(%q) = %q, want %q", goos, got, want)
		}
	}
}
