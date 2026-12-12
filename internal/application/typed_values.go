package application

// valueAs returns value as a T, or the zero T when value holds another type.
// Decoded configuration reaches the validators as untyped values, and a
// missing or mistyped optional key reads as its zero value.
func valueAs[T any](value any) T {
	typed, ok := value.(T)
	if !ok {
		var zero T
		return zero
	}
	return typed
}
