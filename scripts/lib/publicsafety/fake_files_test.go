package publicsafety_test

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// worldRoot is the directory every relative name of a scenario starts from.
const worldRoot = "/world"

var errFake = errors.New("the fake refused")

// node is one entry of the fake file system.
type node struct {
	content    []byte
	directory  bool
	executable bool
	locked     bool
	dangling   bool
	link       bool
}

// rule makes one operation fail for the names that contain match.
type rule struct {
	operation string
	match     string
}

// disk is the in-memory file system that every run of one world shares.
type disk struct {
	lock    sync.Mutex
	nodes   map[string]*node
	rules   []rule
	counter int
}

func newDisk() *disk {
	files := &disk{lock: sync.Mutex{}, nodes: map[string]*node{}, rules: nil, counter: 0}
	files.makeDirectories(worldRoot + "/tmp")
	files.makeDirectories(worldRoot + "/home")
	return files
}

// failOn makes operation fail for the names that contain match, or that equal
// it when match starts with "=".
func (d *disk) failOn(operation, match string) {
	d.rules = append(d.rules, rule{operation: operation, match: match})
}

func (d *disk) fails(operation, name string) bool {
	return slices.ContainsFunc(d.rules, func(r rule) bool {
		exact, isExact := strings.CutPrefix(r.match, "=")
		return r.operation == operation && (isExact && name == exact || !isExact && strings.Contains(name, r.match))
	})
}

func (d *disk) makeDirectories(name string) {
	for name != "/" && name != "." {
		if d.nodes[name] == nil {
			d.nodes[name] = &node{
				content: nil, directory: true, executable: true, locked: false, dangling: false, link: false,
			}
		}
		name = path.Dir(name)
	}
}

func (d *disk) put(name string, content []byte, executable bool) {
	d.makeDirectories(path.Dir(name))
	d.nodes[name] = &node{
		content: slices.Clone(content), directory: false, executable: executable, locked: false, dangling: false,
		link: false,
	}
}

// symlink puts a symbolic link to target at name.
func (d *disk) symlink(name, target string) {
	d.makeDirectories(path.Dir(name))
	d.nodes[name] = &node{
		content: []byte(target), directory: false, executable: false, locked: false, dangling: false, link: true,
	}
}

// below returns the names under directory, sorted.
func (d *disk) below(directory string) []string {
	var names []string
	for name := range d.nodes {
		if strings.HasPrefix(name, directory+"/") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// files is one run's view of the disk, with its own working directory.
type files struct {
	disk      *disk
	directory string
}

func (f *files) resolve(name string) string {
	if path.IsAbs(name) {
		return path.Clean(name)
	}
	return path.Join(f.directory, name)
}

// at locks the disk and returns the node name resolves to, when it is there.
func (f *files) at(name string) (string, *node, func()) {
	f.disk.lock.Lock()
	resolved := f.resolve(name)
	found := f.disk.nodes[resolved]
	if found != nil && found.dangling {
		found = nil
	}
	return resolved, found, f.disk.lock.Unlock
}

func (f *files) Enter(directory string) { f.directory = f.resolve(directory) }

func (f *files) Readable(name string) bool {
	resolved, found, unlock := f.at(name)
	defer unlock()
	return found != nil && !found.locked && !f.disk.fails("Readable", resolved)
}

func (f *files) Executable(name string) bool {
	resolved, found, unlock := f.at(name)
	defer unlock()
	return found != nil && found.executable && !f.disk.fails("Executable", resolved)
}

func (f *files) Exists(name string) bool {
	resolved, found, unlock := f.at(name)
	defer unlock()
	return found != nil && !f.disk.fails("Exists", resolved)
}

func (f *files) Read(name string) ([]byte, error) {
	resolved, found, unlock := f.at(name)
	defer unlock()
	if found == nil || found.directory || found.locked || f.disk.fails("Read", resolved) {
		return nil, fmt.Errorf("read %s: %w", name, errFake)
	}
	return slices.Clone(found.content), nil
}

func (f *files) Write(name string, data []byte) error {
	resolved, _, unlock := f.at(name)
	defer unlock()
	if f.disk.nodes[path.Dir(resolved)] == nil || f.disk.fails("Write", resolved) {
		return fmt.Errorf("write %s: %w", name, errFake)
	}
	f.disk.put(resolved, data, false)
	return nil
}

func (f *files) MakeDirectories(name string) error {
	resolved, _, unlock := f.at(name)
	defer unlock()
	if f.disk.fails("MakeDirectories", resolved) {
		return fmt.Errorf("make %s: %w", name, errFake)
	}
	f.disk.makeDirectories(resolved)
	return nil
}

func (f *files) MakeTemporary(parent, pattern string) (string, error) {
	resolved, found, unlock := f.at(parent)
	defer unlock()
	f.disk.counter++
	made := resolved + "/" + strings.Replace(pattern, "*", strconv.Itoa(f.disk.counter), 1)
	if found == nil || f.disk.fails("MakeTemporary", made) {
		return "", fmt.Errorf("make a directory in %s: %w", parent, errFake)
	}
	f.disk.makeDirectories(made)
	return made, nil
}

func (f *files) MakeExecutable(name string) error {
	resolved, found, unlock := f.at(name)
	defer unlock()
	if found == nil || f.disk.fails("MakeExecutable", resolved) {
		return fmt.Errorf("make %s executable: %w", name, errFake)
	}
	found.executable = true
	return nil
}

func (f *files) Rename(from, onto string) error {
	f.disk.lock.Lock()
	defer f.disk.lock.Unlock()
	source, target := f.resolve(from), f.resolve(onto)
	if len(f.disk.below(target)) != 0 || f.disk.fails("Rename", target) {
		return fmt.Errorf("rename to %s: %w", onto, errFake)
	}
	for _, name := range append(f.disk.below(source), source) {
		f.disk.nodes[target+strings.TrimPrefix(name, source)] = f.disk.nodes[name]
		delete(f.disk.nodes, name)
	}
	return nil
}

func (f *files) ClearEmpty(name string) bool {
	resolved, found, unlock := f.at(name)
	defer unlock()
	if found == nil || !found.directory || len(f.disk.below(resolved)) != 0 {
		return false
	}
	delete(f.disk.nodes, resolved)
	return true
}

func (f *files) RemoveAll(name string) error {
	resolved, _, unlock := f.at(name)
	defer unlock()
	if f.disk.fails("RemoveAll", resolved) {
		return fmt.Errorf("remove %s: %w", name, errFake)
	}
	for _, below := range append(f.disk.below(resolved), resolved) {
		delete(f.disk.nodes, below)
	}
	return nil
}
