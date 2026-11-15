package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const storeDirName = ".orbit"

// GetSavedStore reads this node's saved store data from ~/.orbit/<role>.json
// (master.json or worker.json). It only returns the raw file data; building
// the STORE object from it is the caller's job.
//
// found reports whether the disk had store info:
//   - true:  the file exists and is not empty; data holds its contents.
//   - false: nothing saved yet; data is nil. If the directory or file did not
//     exist, both are created (the file empty).
func GetSavedStore(role string) (data []byte, found bool, err error) {
	if role != "master" && role != "worker" {
		return nil, false, fmt.Errorf("invalid role %q: must be master or worker", role)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, false, fmt.Errorf("find home directory: %w", err)
	}
	dir := filepath.Join(home, storeDirName)
	path := filepath.Join(dir, role+".json")

	data, err = os.ReadFile(path)
	switch {
	case err == nil:
		if len(data) == 0 {
			return nil, false, nil // file exists but nothing saved yet
		}
		return data, true, nil

	case errors.Is(err, fs.ErrNotExist):
		// First start for this role: create the directory and an empty file below.

	default:
		return nil, false, fmt.Errorf("read store file %s: %w", path, err)
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, false, fmt.Errorf("create store directory %s: %w", dir, err)
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, false, fmt.Errorf("create store file %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return nil, false, fmt.Errorf("create store file %s: %w", path, err)
	}
	return nil, false, nil
}
