package host

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

// command is a child process that has not started.
type command = exec.Cmd

// system is the operating-system calls the adapters forward to. A test
// replaces them; production keeps the real calls.
type system struct {
	access     func(path string, mode uint32) error
	stat       func(name string) (fs.FileInfo, error)
	readFile   func(name string) ([]byte, error)
	writeFile  func(name string, data []byte, perm fs.FileMode) error
	mkdirAll   func(path string, perm fs.FileMode) error
	mkdirTemp  func(dir, pattern string) (string, error)
	chmod      func(name string, mode fs.FileMode) error
	rename     func(oldpath, newpath string) error
	rmdir      func(path string) error
	removeAll  func(path string) error
	lookPath   func(file string) (string, error)
	newCommand func(ctx context.Context, name string, arguments ...string) *command
	run        func(child *command) error
}

func realSystem() system {
	return system{
		access:     syscall.Access,
		stat:       os.Stat,
		readFile:   os.ReadFile,
		writeFile:  os.WriteFile,
		mkdirAll:   os.MkdirAll,
		mkdirTemp:  os.MkdirTemp,
		chmod:      os.Chmod,
		rename:     os.Rename,
		rmdir:      syscall.Rmdir,
		removeAll:  os.RemoveAll,
		lookPath:   exec.LookPath,
		newCommand: exec.CommandContext,
		run:        (*exec.Cmd).Run,
	}
}
