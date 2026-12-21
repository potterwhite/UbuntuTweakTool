package grubcmdline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	runs   [][]string
	runErr error
}

func (f *fakeRunner) Output(_ context.Context, name string, _ ...string) (string, error) {
	return "", errors.New("unexpected Output call: " + name)
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	return f.runErr
}

func writeConfig(t *testing.T, content string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "grub")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path, filepath.Join(dir, "backups")
}

func newModule(t *testing.T, target, path, backups string, runner *fakeRunner) *Module {
	t.Helper()
	mod, err := New(target, runner, Options{ConfigPath: path, BackupRoot: backups})
	if err != nil {
		t.Fatal(err)
	}
	return mod
}

func TestSetEmptyCmdlineAndVerify(t *testing.T) {
	original := "GRUB_DEFAULT=0\nGRUB_CMDLINE_LINUX_DEFAULT=\"quiet splash\"\n"
	path, backups := writeConfig(t, original)
	runner := &fakeRunner{}
	mod := newModule(t, "", path, backups, runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed || change.Current != "quiet splash" || !change.NeedsReboot {
		t.Fatalf("unexpected change: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `GRUB_CMDLINE_LINUX_DEFAULT=""`) {
		t.Fatalf("target assignment missing:\n%s", data)
	}
	if len(runner.runs) != 1 || runner.runs[0][0] != "update-grub" {
		t.Fatalf("commands = %v, want update-grub", runner.runs)
	}
	if mod.LastBackup() == "" {
		t.Fatal("backup path was not recorded")
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestMatchingCmdlineSkipsWrite(t *testing.T) {
	path, backups := writeConfig(t, `GRUB_CMDLINE_LINUX_DEFAULT="crashkernel=512M"`+"\n")
	runner := &fakeRunner{}
	mod := newModule(t, "crashkernel=512M", path, backups, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if change.Needed {
		t.Fatalf("Needed = true: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if len(runner.runs) != 0 {
		t.Fatalf("unexpected commands: %v", runner.runs)
	}
}

func TestUnsafeCurrentConfigStops(t *testing.T) {
	for _, content := range []string{
		"GRUB_CMDLINE_LINUX_DEFAULT=\"$KERNEL_ARGS\"\n",
		"GRUB_CMDLINE_LINUX_DEFAULT=\"quiet\" # trailing comment\n",
		"GRUB_CMDLINE_LINUX_DEFAULT=\"quiet\"\nGRUB_CMDLINE_LINUX_DEFAULT=\"splash\"\n",
	} {
		path, backups := writeConfig(t, content)
		mod := newModule(t, "", path, backups, &fakeRunner{})
		if _, err := mod.Plan(context.Background()); err == nil {
			t.Errorf("Plan accepted unsupported config:\n%s", content)
		}
	}
}

func TestMissingAssignmentStops(t *testing.T) {
	path, backups := writeConfig(t, "GRUB_DEFAULT=0\n")
	mod := newModule(t, "", path, backups, &fakeRunner{})
	if _, err := mod.Plan(context.Background()); err == nil {
		t.Fatal("Plan accepted a missing assignment")
	}
}

func TestEmptyUnquotedAssignmentIsValid(t *testing.T) {
	path, backups := writeConfig(t, "GRUB_CMDLINE_LINUX_DEFAULT=\n")
	mod := newModule(t, "", path, backups, &fakeRunner{})
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if change.Current != "" || change.Needed {
		t.Fatalf("unexpected change: %+v", change)
	}
}

func TestDropInReferenceStops(t *testing.T) {
	path, backups := writeConfig(t, `GRUB_CMDLINE_LINUX_DEFAULT="quiet"`+"\n")
	dropInDir := path + ".d"
	if err := os.MkdirAll(dropInDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dropIn := `GRUB_CMDLINE_LINUX_DEFAULT="$GRUB_CMDLINE_LINUX_DEFAULT crashkernel=512M"` + "\n"
	if err := os.WriteFile(filepath.Join(dropInDir, "kdump.cfg"), []byte(dropIn), 0o644); err != nil {
		t.Fatal(err)
	}

	mod := newModule(t, "", path, backups, &fakeRunner{})
	if _, err := mod.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "drop-in") {
		t.Fatalf("Plan error = %v, want drop-in refusal", err)
	}
}

func TestInvalidTargetCharacters(t *testing.T) {
	path, backups := writeConfig(t, `GRUB_CMDLINE_LINUX_DEFAULT="quiet"`+"\n")
	for _, target := range []string{"quiet; reboot", "$(rm -rf /)", "a\nb"} {
		if _, err := New(target, &fakeRunner{}, Options{ConfigPath: path, BackupRoot: backups}); err == nil {
			t.Errorf("New accepted unsafe target %q", target)
		}
	}
}

func TestUpdateGrubFailureRestoresConfig(t *testing.T) {
	original := `GRUB_CMDLINE_LINUX_DEFAULT="quiet"` + "\n"
	path, backups := writeConfig(t, original)
	sentinel := errors.New("grub failed")
	runner := &fakeRunner{runErr: sentinel}
	mod := newModule(t, "", path, backups, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := mod.Apply(context.Background(), change); !errors.Is(err, sentinel) {
		t.Fatalf("Apply error = %v, want grub failure", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Errorf("config was not restored:\n%s", data)
	}
}
