package filechange

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupPreservesFirstCopy(t *testing.T) {
	root := t.TempDir()
	source := "/etc/default/grub"
	first := []byte("original\n")

	firstPath, err := Backup(root, source, first)
	if err != nil {
		t.Fatal(err)
	}
	secondPath, err := Backup(root, source, []byte("later edit\n"))
	if err != nil {
		t.Fatal(err)
	}
	_ = secondPath

	data, err := os.ReadFile(firstPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(first) {
		t.Fatalf("backup content = %q, want original", data)
	}
	if filepath.Base(firstPath) != "grub" {
		t.Fatalf("backup path = %s, want source basename", firstPath)
	}
	index, err := os.ReadFile(filepath.Join(root, "index.jsonl"))
	if err != nil {
		t.Fatalf("read backup index: %v", err)
	}
	if !strings.Contains(string(index), `"source":"/etc/default/grub"`) ||
		!strings.Contains(string(index), `"backup":"`+firstPath+`"`) {
		t.Fatalf("backup index does not identify source and backup: %s", index)
	}
}

func TestAtomicWriteReplacesFileAndMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(path, []byte("after\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(path)
	if string(data) != "after\n" {
		t.Fatalf("content = %q", data)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %o, want 644", info.Mode().Perm())
	}
}

func TestReadRegularPreservesZeroMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fstab")
	if err := os.WriteFile(path, []byte("fixed\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	_, mode, exists, err := ReadRegular(path)
	if os.IsPermission(err) {
		t.Skip("reading a mode-000 file requires root")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !exists || mode != 0 {
		t.Fatalf("exists=%t mode=%o, want true and 0", exists, mode)
	}
}

func TestFingerprintChangesWithContent(t *testing.T) {
	first := Fingerprint([]byte("one"))
	second := Fingerprint([]byte("two"))
	if first == second || first == "" {
		t.Fatalf("fingerprints = %q, %q", first, second)
	}
}

func TestAtomicWriteRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("target"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWrite(link, []byte("replacement"), 0o600); err == nil {
		t.Fatal("AtomicWrite accepted a symlink")
	}
	data, _ := os.ReadFile(target)
	if string(data) != "target" {
		t.Fatalf("symlink target was modified: %q", data)
	}
}
