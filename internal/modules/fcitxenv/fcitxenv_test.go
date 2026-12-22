package fcitxenv

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct{}

func (fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name == "dpkg-query" {
		return "ubuntu-desktop\tinstalled\n", nil
	}
	return "", fmt.Errorf("unexpected command %s", name)
}

func (fakeRunner) Run(_ context.Context, name string, args ...string) error {
	return nil
}

func TestCreateVerifyAndRepairManagedDrift(t *testing.T) {
	path := filepath.Join(t.TempDir(), "utt-fcitx5.sh")
	mod := New(fakeRunner{}, Options{Path: path, BackupRoot: t.TempDir()})
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed {
		t.Fatal("missing file was not marked needed")
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}

	second, err := mod.Plan(context.Background())
	if err != nil || second.Needed {
		t.Fatalf("second Plan = %+v, %v", second, err)
	}

	if err := os.WriteFile(path, []byte(managedMarker+"\nexport GTK_IM_MODULE=wrong\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drift, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !drift.Needed {
		t.Fatal("managed drift was not detected")
	}
	if err := mod.Apply(context.Background(), drift); err != nil {
		t.Fatal(err)
	}
	if mod.LastBackup() == "" {
		t.Fatal("drift repair did not create a backup")
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestUnmanagedFileIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "utt-fcitx5.sh")
	if err := os.WriteFile(path, []byte("export GTK_IM_MODULE=manual\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mod := New(fakeRunner{}, Options{Path: path})
	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "lacks the UTT managed marker") {
		t.Fatalf("Plan error = %v, want unmanaged file refusal", err)
	}
}

func TestDisabledModuleSkipsRoleAndFileChecks(t *testing.T) {
	disabled := false
	mod := New(fakeRunner{}, Options{Path: filepath.Join(t.TempDir(), "missing"), Enabled: &disabled})
	change, err := mod.Plan(context.Background())
	if err != nil || change.Needed {
		t.Fatalf("disabled Plan = %+v, %v", change, err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}
