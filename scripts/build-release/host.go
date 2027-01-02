package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
)

// command is a child process that has not started.
type command = exec.Cmd

// system is the operating-system calls the build makes. A test replaces them; production keeps the real calls.
type system struct {
	environ    func() []string
	newCommand func(ctx context.Context, name string, arguments ...string) *command
	start      func(child *command) error
	wait       func(child *command) error
	signal     func(process *os.Process, received os.Signal) error
	notify     func(to chan<- os.Signal, signals ...os.Signal)
	stop       func(to chan<- os.Signal)
	readFile   func(name string) ([]byte, error)
	writeFile  func(name string, data []byte, perm fs.FileMode) error
	readDir    func(name string) ([]os.DirEntry, error)
	mkdirAll   func(path string, perm fs.FileMode) error
	mkdirTemp  func(dir, pattern string) (string, error)
	removeAll  func(path string) error
	abs        func(path string) (string, error)
}

func realSystem() system {
	return system{
		environ:    os.Environ,
		newCommand: exec.CommandContext,
		start:      (*exec.Cmd).Start,
		wait:       (*exec.Cmd).Wait,
		signal:     (*os.Process).Signal,
		notify:     signal.Notify,
		stop:       signal.Stop,
		readFile:   os.ReadFile,
		writeFile:  os.WriteFile,
		readDir:    os.ReadDir,
		mkdirAll:   os.MkdirAll,
		mkdirTemp:  os.MkdirTemp,
		removeAll:  os.RemoveAll,
		abs:        filepath.Abs,
	}
}

// childError is a program that did not exit with status zero. One that started has said why itself.
type childError struct {
	status    int
	unstarted error
}

// Error names the status the program ended with.
func (f childError) Error() string { return "a program failed" }

// startStatus is the status a shell reports for a program that could not start.
func startStatus(err error) int {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return statusNotFound
	}
	return statusNotRunnable
}

// finished is the error a program that started returns, as os/exec reports it.
type finished interface {
	error
	ExitCode() int
	Sys() any
}

// endStatus is the status a shell reports for a program that failed: its own, or 128 plus the signal that ended it.
func endStatus(err error) int {
	var ended finished
	if !errors.As(err, &ended) {
		return statusFailed
	}
	if waited, ok := ended.Sys().(syscall.WaitStatus); ok && waited.Signaled() {
		return signalStatusBase + int(waited.Signal())
	}
	return ended.ExitCode()
}
