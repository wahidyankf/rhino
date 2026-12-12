package bdd

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/wahidyankf/rhino/tests/bdd/vault/fakebw"
)

// rhinoBinary is the compiled executable under test. TestMain assigns it once,
// before any test runs, and no test writes it afterwards.
//
//nolint:gochecknoglobals // TestMain builds the binary once, and every test reads its path.
var rhinoBinary string

// fakeBWBinary is the compiled fake of the Bitwarden CLI that vault scenarios
// install as bw. TestMain assigns it once, as it does rhinoBinary.
//
//nolint:gochecknoglobals // TestMain builds the fake once, and every test reads its path.
var fakeBWBinary string

// TestMain builds the rhino command and the fake bw once into a temporary
// directory and removes that directory after the run. Building in TestMain keeps
// the build out of every scenario's time budget and gives all scenarios the same
// binaries.
func TestMain(m *testing.M) {
	os.Exit(runWithBinary(m))
}

func runWithBinary(m *testing.M) int {
	dir, err := os.MkdirTemp("", "rhino-bdd-binary-")
	if err != nil {
		log.Printf("create binary directory: %v", err)
		return 2
	}
	defer func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			log.Printf("remove binary directory: %v", removeErr)
		}
	}()

	name := "rhino"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	rhinoBinary = filepath.Join(dir, name)
	if buildErr := buildRhino(rhinoBinary); buildErr != nil {
		log.Printf("build rhino for the behaviour suite: %v", buildErr)
		return 2
	}
	fake, err := fakebw.Build(dir)
	if err != nil {
		log.Printf("build the fake bw for the behaviour suite: %v", err)
		return 2
	}
	fakeBWBinary = fake
	return m.Run()
}

// buildRhino compiles ./cmd/rhino from the module root, two levels above this
// package. It passes argv directly, with no shell.
func buildRhino(output string) error {
	goTool, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("locate go toolchain: %w", err)
	}
	command := exec.CommandContext(context.Background(), goTool, "build", "-o", output, "./cmd/rhino")
	command.Dir = filepath.Join("..", "..")
	if out, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("go build ./cmd/rhino: %w\n%s", err, out)
	}
	return nil
}
