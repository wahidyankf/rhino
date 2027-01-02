// The declared-scalar reading that more than one decoder uses.

package application

import (
	"time"
)

// environmentScalar reads one declared scalar the way the oracle does: plain
// strings stay strings, and an unquoted ISO date stays its calendar text
// rather than becoming a timestamp. Anything else is not a name.
func environmentScalar(raw any) (string, bool) {
	switch value := raw.(type) {
	case string:
		return value, true
	case time.Time:
		return value.Format("2006-01-02"), true
	default:
		return "", false
	}
}
