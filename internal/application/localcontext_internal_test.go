package application

import "testing"

func TestLocalContextHelpersAgreeOnHosts(t *testing.T) {
	t.Parallel()

	if got := shortHostname("Box.Example.net"); got != "box" {
		t.Fatalf("shortHostname = %q", got)
	}
	if !appliesTo(nil, "box") || !appliesTo([]string{"Box"}, "box") || appliesTo([]string{"other"}, "box") {
		t.Fatal("appliesTo does not match hosts case-insensitively")
	}
}
