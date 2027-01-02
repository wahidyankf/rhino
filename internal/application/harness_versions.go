// Harness model version order.

package application

import (
	"strings"
)

func isHarnessVersion(version string) bool {
	for _, character := range version {
		if (character < '0' || character > '9') && character != '.' {
			return false
		}
	}
	return true
}

type harnessVersionPart struct {
	length int
	digits string
}

// A version as dot-separated numbers, each compared by value however many
// digits it is written with.
func harnessVersionKey(version string) []harnessVersionPart {
	parts := strings.Split(version, ".")
	key := make([]harnessVersionPart, 0, len(parts))
	for _, part := range parts {
		digits := strings.TrimLeft(part, "0")
		key = append(key, harnessVersionPart{length: len(digits), digits: digits})
	}
	return key
}

func harnessVersionGreater(left, right []harnessVersionPart) bool {
	for i := 0; i < len(left) && i < len(right); i++ {
		if left[i].length != right[i].length {
			return left[i].length > right[i].length
		}
		if left[i].digits != right[i].digits {
			return left[i].digits > right[i].digits
		}
	}
	return len(left) > len(right)
}

func harnessVersionEqual(left, right []harnessVersionPart) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
