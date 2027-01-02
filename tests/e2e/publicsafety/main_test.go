// Package publicsafety_test drives the built public-safety program as a child
// process, the way its shell wrappers do, and drives the wrappers themselves.
package publicsafety_test

import (
	"context"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// programName is the compiled program under test. TestMain builds it once into
// a directory of its own and puts that directory first on PATH.
const programName = "public-safety-under-test"

func TestMain(m *testing.M) {
	os.Exit(runWithBinary(m))
}

func runWithBinary(m *testing.M) int {
	directory, err := os.MkdirTemp("", "public-safety-e2e-binary-")
	if err != nil {
		log.Printf("create binary directory: %v", err)
		return 2
	}
	defer func() {
		if removeErr := os.RemoveAll(directory); removeErr != nil {
			log.Printf("remove binary directory: %v", removeErr)
		}
	}()

	binary := filepath.Join(directory, programName)
	search := directory + string(os.PathListSeparator) + os.Getenv("PATH")
	if err := os.Setenv("PATH", search); err != nil {
		log.Printf("put the program on PATH: %v", err)
		return 2
	}
	build := exec.CommandContext(context.Background(), "go", "build", "-o", binary, "./scripts/public-safety")
	build.Dir = filepath.Join("..", "..", "..")
	if output, err := build.CombinedOutput(); err != nil {
		log.Printf("build the public-safety program: %v\n%s", err, output)
		return 2
	}
	return m.Run()
}
