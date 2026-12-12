package store

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

const storeFileMode os.FileMode = 0644

// ProcessDiskWrites is the only goroutine that touches store files on disk.
// Start it before InitStore: first-start AddPort and restart ResetStatuses save immediately.
func ProcessDiskWrites(rootCtx context.Context, log *slog.Logger, sysErr *system_error.SystemError, writes <-chan types.DiskWrite) {
	log.Info("DISK WRITER STARTING")
	for {
		select {
		case msg := <-writes:
			writeOne(rootCtx, sysErr, msg)

		case <-rootCtx.Done():
			log.Info("DISK WRITER STOPPING")
			for {
				select {
				case msg := <-writes:
					writeOne(rootCtx, sysErr, msg)
				default:
					return
				}
			}
		}
	}
}

func writeOne(rootCtx context.Context, sysErr *system_error.SystemError, msg types.DiskWrite) {
	err := writeFileAtomic(msg.Path, msg.Data, storeFileMode)
	if err != nil {
		sysErr.NewError(rootCtx, "UNABLE TO WRITE STORE FILE", 2, err)
	}
	if msg.Done != nil {
		msg.Done <- err
	}
}

// writeFileAtomic writes data to path via a sibling temp file and rename, so a
// crash cannot leave a half-written JSON file as the store.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create store directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp store file: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp store file %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp store file %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp store file %s: %w", tmpName, err)
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("chmod temp store file %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replace store file %s: %w", path, err)
	}
	return nil
}
