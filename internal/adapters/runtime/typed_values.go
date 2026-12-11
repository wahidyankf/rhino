package runtime

// valueAs returns value as a T, or the zero T when value holds another type.
// Decoded vault JSON arrives as untyped values; a missing or mistyped
// optional field reads as its zero value.
func valueAs[T any](value any) T {
	typed, ok := value.(T)
	if !ok {
		var zero T
		return zero
	}
	return typed
}
