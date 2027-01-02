// Package main writes one release archive whose bytes depend only on its
// inputs: the binary, and the time recorded for it.
//
// The host's tar and gzip cannot do this. GNU tar and bsdtar lay out headers
// differently, each gzip implementation compresses differently, and both stamp
// the build time unless told otherwise, so the same binary archived on Linux
// and on macOS produced different checksums. Go's archive/tar and
// compress/gzip are the same code on every host, and scripts/build-release pins
// the Go toolchain that builds this program.
package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

// unixOS is the gzip header's operating-system byte for Unix, the value the
// archives carried when GNU tar on the Linux release runner wrote them.
const unixOS = 3

// sourceFile is an open file the archive reads and measures.
type sourceFile interface {
	io.ReadCloser
	Stat() (fs.FileInfo, error)
}

// fileSystem is the file access the archive uses. Tests substitute a double.
type fileSystem interface {
	Open(name string) (sourceFile, error)
	Create(name string) (io.WriteCloser, error)
}

// osFiles forwards each call to the operating system.
type osFiles struct{}

//nolint:ireturn // The file seam returns the source interface so a test double can stand in.
func (osFiles) Open(name string) (sourceFile, error) {
	//nolint:gosec // The name is a release input the build passes on the command line.
	file, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return file, nil
}

func (osFiles) Create(name string) (io.WriteCloser, error) {
	//nolint:gosec // The build names the archive it publishes, and a published archive is readable by all.
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, archiveMode)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return file, nil
}

// The modes of the archive file and of the executable inside it.
const (
	archiveMode    = 0o644
	executableMode = 0o755
)

// hostFiles is the file access production uses.
//
//nolint:gochecknoglobals // Tests replace this seam with a double; production never reassigns it.
var hostFiles fileSystem = osFiles{}

func main() {
	os.Exit(execute(os.Args[1:], os.Stderr))
}

// execute runs the archive for arguments, reports a failure on stderr, and
// returns the exit status.
func execute(arguments []string, stderr io.Writer) int {
	if err := run(arguments, stderr); err != nil {
		_, _ = fmt.Fprintln(stderr, "release-archive:", err) //nolint:errcheck // The exit status carries the failure; nothing is left to report a refused line to.
		return 1
	}
	return 0
}

// errUsage is the refusal for a malformed invocation; it names the one
// form the tool accepts.
var errUsage = errors.New("usage: release-archive -binary <path> -mtime <unix-seconds> -output <path>")

func run(arguments []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("release-archive", flag.ContinueOnError)
	flags.SetOutput(stderr)
	binary := flags.String("binary", "", "the binary to archive as rhino")
	modified := flags.Int64("mtime", -1, "the member's modification time, in Unix seconds")
	output := flags.String("output", "", "the .tar.gz file to write")
	if err := flags.Parse(arguments); err != nil {
		return fmt.Errorf("%w", err)
	}
	if *binary == "" || *output == "" || *modified < 0 || flags.NArg() != 0 {
		return errUsage
	}

	return write(*binary, time.Unix(*modified, 0), *output)
}

// write archives the binary as the single member rhino: a regular file, mode
// 0755, owned by root, in the ustar format every tar implementation reads.
func write(binary string, modified time.Time, output string) (err error) {
	source, err := hostFiles.Open(binary)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()

	info, err := source.Stat()
	if err != nil {
		return err
	}

	destination, err := hostFiles.Create(output)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, destination.Close()) }()

	compressed := gzip.NewWriter(destination)
	compressed.OS = unixOS

	archive := tar.NewWriter(compressed)
	header := &tar.Header{
		Typeflag: tar.TypeReg,
		Name:     "rhino",
		Mode:     executableMode,
		Uname:    "root",
		Gname:    "root",
		Size:     info.Size(),
		ModTime:  modified,
		Format:   tar.FormatUSTAR,
	}
	if err = archive.WriteHeader(header); err != nil {
		return fmt.Errorf("%w", err)
	}
	if _, err = io.Copy(archive, source); err != nil {
		return fmt.Errorf("%w", err)
	}
	if err = archive.Close(); err != nil {
		return fmt.Errorf("%w", err)
	}

	if err = compressed.Close(); err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}
