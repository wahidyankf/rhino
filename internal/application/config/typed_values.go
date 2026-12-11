package config

// valueAs returns value as a T, or the zero T when value holds another type.
// Decoded YAML arrives as untyped values; a missing or mistyped optional key
// reads as its zero value, and validation reports what it requires.
func valueAs[T any](value any) T {
	typed, ok := value.(T)
	if !ok {
		var zero T
		return zero
	}
	return typed
}
