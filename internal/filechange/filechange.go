package filechange

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ReadRegular refuses symlinks and special files when UTT is about to manage a
// configuration path. Missing is not an error and is reported with exists=false.
func ReadRegular(path string) (data []byte, mode fs.FileMode, exists bool, err error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, 0o644, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, false, fmt.Errorf("%s is not a regular file; refusing to manage a symlink or special file", path)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, 0, false, err
	}
	mode = info.Mode().Perm()
	return data, mode, true, nil
}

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
				if err := appendBackupRecord(root, sourcePath, backupPath, data); err != nil {
					return "", err
				}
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
		if err := appendBackupRecord(root, sourcePath, backupPath, data); err != nil {
			return "", err
		}

		return backupPath, nil
	}
}

type backupRecord struct {
	Timestamp string `json:"timestamp"`
	Source    string `json:"source"`
	Backup    string `json:"backup"`
	SHA256    string `json:"sha256"`
	Bytes     int    `json:"bytes"`
}

func appendBackupRecord(root, sourcePath, backupPath string, data []byte) error {
	record := backupRecord{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Source:    sourcePath,
		Backup:    backupPath,
		SHA256:    Fingerprint(data),
		Bytes:     len(data),
	}
	line, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode backup record: %w", err)
	}
	indexPath := filepath.Join(root, "index.jsonl")
	file, err := os.OpenFile(indexPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open backup index %s: %w", indexPath, err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		file.Close()
		return fmt.Errorf("append backup index %s: %w", indexPath, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close backup index %s: %w", indexPath, err)
	}
	return nil
}

// AtomicWrite replaces path through a temporary file in the same directory.
func AtomicWrite(path string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(path)
	var original *syscall.Stat_t
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing to replace non-regular path %s", path)
		}
		if stat, ok := info.Sys().(*syscall.Stat_t); ok {
			original = stat
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect %s before replacement: %w", path, err)
	}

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
	if original != nil && os.Geteuid() == 0 {
		if err := temp.Chown(int(original.Uid), int(original.Gid)); err != nil {
			cleanup()
			return fmt.Errorf("preserve owner/group on %s: %w", tempPath, err)
		}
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
