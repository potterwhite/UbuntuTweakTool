package filechange

import (
	"os"
	"path/filepath"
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

func TestFingerprintChangesWithContent(t *testing.T) {
	first := Fingerprint([]byte("one"))
	second := Fingerprint([]byte("two"))
	if first == second || first == "" {
		t.Fatalf("fingerprints = %q, %q", first, second)
	}
}
