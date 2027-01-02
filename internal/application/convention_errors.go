package application

import (
	"errors"
)

// The static errors of the convention context. Each keeps the exact text that its callers print and match.
var (
	errLicenseExclusionsNoExclusions          = errors.New("policies.conventions.license.exclusions names no exclusions")
	errLicenseExclusionsNoExclusion           = errors.New("policies.conventions.license.exclusions names no exclusion")
	errPoliciesConventionsLicenseNamesUnknown = errors.New("policies.conventions.license names unknown key")
	errLicensePathsNoLicensePaths             = errors.New("policies.conventions.license.paths names no license paths")
	errLicensePathsNoLicensePath              = errors.New("policies.conventions.license.paths names no license path")
	errLicensePathsUnknownKey                 = errors.New("policies.conventions.license.paths names unknown key")
	errLicensePathsNoLicenseIdentifiers       = errors.New("policies.conventions.license.paths names no license identifiers")
	errLicensePathsNoLicenseIdentifier        = errors.New("policies.conventions.license.paths names no license identifier")
	errLicensePathsNoLicenseDigest            = errors.New("policies.conventions.license.paths names no license digest")
)
