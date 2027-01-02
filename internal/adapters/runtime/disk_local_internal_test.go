package runtime

import (
	"errors"
	"testing"

	repositoryapp "github.com/wahidyankf/rhino/internal/repository/application"
)

// recordedLocalFiles answers each read with the root it was asked about.
type recordedLocalFiles struct{}

func (recordedLocalFiles) ReadRootFile(root, name string) ([]byte, error) {
	return []byte("own " + root + " " + name), nil
}

func (recordedLocalFiles) ReadPrimaryRootFile(root, name string) ([]byte, error) {
	return []byte("primary " + root + " " + name), nil
}

func (recordedLocalFiles) MachineHostname() (string, error) { return "example-desktop", nil }

func TestDiskTreeReadsLocalFilesThroughItsSource(t *testing.T) {
	t.Parallel()

	tree := &DiskTree{Dir: "/repo", Local: recordedLocalFiles{}}
	if data, err := tree.ReadLocalFile("a.yml"); err != nil || string(data) != "own /repo a.yml" {
		t.Errorf("ReadLocalFile = %q, %v", data, err)
	}
	if data, err := tree.ReadPrimaryLocalFile("a.yml"); err != nil || string(data) != "primary /repo a.yml" {
		t.Errorf("ReadPrimaryLocalFile = %q, %v", data, err)
	}
	if host, err := tree.MachineHostname(); err != nil || host != "example-desktop" {
		t.Errorf("MachineHostname = %q, %v", host, err)
	}
}

func TestDiskTreeWithoutALocalFileSourceRefusesEveryLocalRead(t *testing.T) {
	t.Parallel()

	tree := &DiskTree{Dir: "/repo"}
	if _, err := tree.ReadLocalFile("a.yml"); !errors.Is(err, repositoryapp.ErrLocalFileUnreadable) {
		t.Errorf("ReadLocalFile error = %v", err)
	}
	if _, err := tree.ReadPrimaryLocalFile("a.yml"); !errors.Is(err, repositoryapp.ErrLocalFileUnreadable) {
		t.Errorf("ReadPrimaryLocalFile error = %v", err)
	}
	if host, err := tree.MachineHostname(); err == nil {
		t.Errorf("MachineHostname = %q with no source", host)
	}
}
