package host

import (
	"bytes"
	"context"
	"io"
	"strings"
)

const (
	grepProgram = "grep"
	// byteLocale makes grep read a line as bytes, so that a NUL byte or a broken
	// UTF-8 sequence hides nothing. With -a no file counts as binary.
	byteLocale = "LC_ALL=C"
	// grepMatched and grepUnmatched are grep's two answers; above them it failed.
	grepMatched   = 0
	grepUnmatched = 1
)

// Grep reads shapes with grep -E, which is what the shape set is written for.
// Every search reads text and bytes alike.
type Grep struct {
	processes processes
}

// grep runs one quiet or numbered search and returns its status and output.
func (g Grep) grep(ctx context.Context, input string, arguments ...string) (int, string) {
	var output bytes.Buffer
	status := g.processes.run(ctx, invocation{
		program: grepProgram, arguments: arguments, input: input, output: &output, errors: nil,
		environment: []string{byteLocale},
	})
	return status, output.String()
}

// Usable reports whether pattern is a usable expression.
func (g Grep) Usable(ctx context.Context, pattern string) bool {
	status, _ := g.grep(ctx, "", "-aqE", "--", pattern)
	return status == grepMatched || status == grepUnmatched
}

// Matches reports whether a line of text matches pattern.
func (g Grep) Matches(ctx context.Context, pattern, text string) (bool, error) {
	status, _ := g.grep(ctx, text, "-aqE", "--", pattern)
	if status != grepMatched && status != grepUnmatched {
		return false, failure{program: grepProgram, status: status}
	}
	return status == grepMatched, nil
}

// Lines returns the line number of every line of the file name that matches.
func (g Grep) Lines(ctx context.Context, pattern, name string) ([]string, error) {
	status, output := g.grep(ctx, "", "-anE", "--", pattern, name)
	if status == grepUnmatched {
		return nil, nil
	}
	if status != grepMatched {
		return nil, failure{program: grepProgram, status: status}
	}
	var lines []string
	for line := range strings.Lines(output) {
		number, _, _ := strings.Cut(strings.TrimSuffix(line, "\n"), ":")
		lines = append(lines, number)
	}
	return lines, nil
}

// Scanner runs the credential scanner.
type Scanner struct {
	processes processes
}

// Scan runs the scanner offline over directory. Its standard error is
// discarded, and its records go to the caller alone.
func (s Scanner) Scan(ctx context.Context, program, directory string) ([]byte, int) {
	var output bytes.Buffer
	status := s.processes.run(ctx, invocation{
		program: program,
		arguments: []string{
			"filesystem", directory,
			"--json", "--no-verification", "--no-update", "--fail", "--fail-on-scan-errors",
		},
		input: "", output: &output, errors: nil, environment: nil,
	})
	return output.Bytes(), status
}

// Tools bootstraps the scanner with curl, tar, and shasum or sha256sum.
type Tools struct {
	stdout    io.Writer
	stderr    io.Writer
	processes processes
}

// show runs a program whose output the user sees.
func (t Tools) show(ctx context.Context, program string, arguments ...string) error {
	status := t.processes.run(ctx, invocation{
		program: program, arguments: arguments, input: "", output: t.stdout, errors: t.stderr, environment: nil,
	})
	if status != 0 {
		return failure{program: program, status: status}
	}
	return nil
}

// Download fetches url into the file name.
func (t Tools) Download(ctx context.Context, url, name string) error {
	return t.show(ctx, "curl", "-sSfL", "--max-time", "180", "-o", name, url)
}

// Extract unpacks the scanner from archive into directory.
func (t Tools) Extract(ctx context.Context, archive, directory string) error {
	return t.show(ctx, "tar", "-xzf", archive, "-C", directory, "trufflehog")
}

// Digest returns the SHA-256 digest of the file name.
func (t Tools) Digest(ctx context.Context, name string) (string, error) {
	program, arguments := "shasum", []string{"-a", "256", name}
	if _, err := t.processes.system.lookPath(program); err != nil {
		program, arguments = "sha256sum", []string{name}
	}
	output, err := t.processes.capture(ctx, t.stderr, program, arguments...)
	if err != nil {
		return "", err
	}
	digest, _, _ := strings.Cut(strings.TrimRight(string(output), "\n"), " ")
	return digest, nil
}
