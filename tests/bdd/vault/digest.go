package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
)

// DigestTree fingerprints every entry under root: its relative path, its
// permission bits, and for a regular file its bytes. Two equal digests mean
// the run changed no byte and no mode, so a scenario can prove that a refused
// command wrote nothing. Links are described by their target, never followed.
func DigestTree(root string) (string, error) {
	hash := sha256.New()
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		return digestEntry(hash, root, path)
	})
	if err != nil {
		return "", fmt.Errorf("digest %s: %w", root, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// digestEntry adds one entry's relative path, mode and content to the
// digest; the root itself adds nothing.
func digestEntry(digest hash.Hash, root, path string) error {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(digest, "%s %s\n", filepath.ToSlash(rel), info.Mode()); err != nil {
		return err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(digest, "link %s\n", target)
		return err
	case info.Mode().IsRegular():
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		digest.Write(data)
		digest.Write([]byte{'\n'})
	}
	return nil
}
