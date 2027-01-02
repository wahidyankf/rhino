package application

import "testing"

func TestDecodeErrorReadsAsItsReason(t *testing.T) {
	t.Parallel()

	var refused error = &decodeError{Message: "toolchains section is not declared"}
	if refused.Error() != "toolchains section is not declared" {
		t.Fatalf("error = %q", refused.Error())
	}
}
