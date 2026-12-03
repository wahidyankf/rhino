package application

import "errors"

// readDeclaredLocalFile reads one declared root file. With fallback set, a checkout that lacks the file reads the
// primary checkout's copy, when the checkout is a linked worktree that RHINO recognises. This is the only product
// path to the primary checkout. The second result is false when the tree has no machine-local file boundary.
func readDeclaredLocalFile(tree Tree, name string, fallback bool) ([]byte, bool, error) {
	reader, readable := tree.(LocalFileReader)
	if !readable {
		return nil, false, nil
	}
	data, err := reader.ReadLocalFile(name)
	if errors.Is(err, ErrLocalFileMissing) && fallback {
		if primary, linked := tree.(PrimaryLocalFileReader); linked {
			data, err = primary.ReadPrimaryLocalFile(name)
		}
	}
	return data, true, err
}

// localFileReason says why a declared local file was refused, without a value or an absolute path.
func localFileReason(err error) string {
	switch {
	case errors.Is(err, ErrLocalFileNotOwned):
		return "in the primary checkout is not owned by the current user"
	case errors.Is(err, ErrLocalFileWritable):
		return "in the primary checkout is group- or other-writable; run chmod go-w on it"
	case errors.Is(err, ErrLocalFileTooLarge):
		return "is larger than the 64 KiB limit"
	case errors.Is(err, ErrLocalFileUnsafe):
		return "must be a regular file, not a link or a special file"
	}
	return "cannot be read"
}
