package filechange

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func Fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// Backup saves the exact pre-edit file under a timestamped directory. It never
// overwrites an existing backup for the same source path and timestamp.
func Backup(root, sourcePath string, data []byte) (string, error) {
	if root == "" {
		return "", fmt.Errorf("backup root cannot be empty")
	}
	if !filepath.IsAbs(sourcePath) {
		return "", fmt.Errorf("source path must be absolute: %q", sourcePath)
	}

	relative := strings.TrimPrefix(filepath.Clean(sourcePath), string(filepath.Separator))
	stamp := time.Now().UTC().Format("20060102T150405Z")
	basePath := filepath.Join(root, stamp, relative)
	if err := os.MkdirAll(filepath.Dir(basePath), 0o750); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}

	for attempt := 1; ; attempt++ {
		backupPath := basePath
		if attempt > 1 {
			backupPath = fmt.Sprintf("%s.%d", basePath, attempt-1)
		}

		file, err := os.OpenFile(backupPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if os.IsExist(err) {
			existing, readErr := os.ReadFile(backupPath)
			if readErr == nil && bytes.Equal(existing, data) {
				return backupPath, nil
			}
			continue
		}
		if err != nil {
			return "", fmt.Errorf("create backup %s: %w", backupPath, err)
		}

		if _, err := file.Write(data); err != nil {
			file.Close()
			os.Remove(backupPath)
			return "", fmt.Errorf("write backup %s: %w", backupPath, err)
		}
		if err := file.Close(); err != nil {
			os.Remove(backupPath)
			return "", fmt.Errorf("close backup %s: %w", backupPath, err)
		}

		return backupPath, nil
	}
}

// AtomicWrite replaces path through a temporary file in the same directory.
func AtomicWrite(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".utt-*")
	if err != nil {
		return fmt.Errorf("create temporary file beside %s: %w", path, err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		temp.Close()
		os.Remove(tempPath)
	}

	if err := temp.Chmod(mode.Perm()); err != nil {
		cleanup()
		return fmt.Errorf("set permissions on %s: %w", tempPath, err)
	}
	if _, err := temp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temporary file %s: %w", tempPath, err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temporary file %s: %w", tempPath, err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("close temporary file %s: %w", tempPath, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}
