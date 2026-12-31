package happier

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

type fakeRunner struct {
	authOK bool
	runs   [][]string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name == "happier" && len(args) > 0 && args[0] == "auth" {
		if f.authOK {
			return `{"ok":true}`, nil
		}
		return `{"ok":false}`, nil
	}
	if name == "loginctl" {
		return "yes\n", nil
	}
	return "1.0.0\n", nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	return nil
}

func testConfig(t *testing.T) *hostconfig.HappierConfig {
	t.Helper()
	dir := t.TempDir()
	installer := filepath.Join(dir, "install-happier.sh")
	if err := os.WriteFile(installer, []byte("# fake installer for tests\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "agent.env")
	if err := os.WriteFile(profile, []byte("export MODEL=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &hostconfig.HappierConfig{
		Enabled:   true,
		Installer: installer,
		Profile:   profile,
		Mode:      "no-container",
		SkipPair:  true,
	}
}

func newTestModule(t *testing.T, config *hostconfig.HappierConfig, runner *fakeRunner) *Module {
	t.Helper()
	current, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := strconv.Atoi(current.Uid)
	if uid == 0 {
		t.Skip("enabled Happier tests need a non-root current user")
	}
	mod, err := New(config, runner, Options{
		EUID:        uid,
		DefaultUser: current.Username,
		StatePath:   filepath.Join(t.TempDir(), "state", "happier.json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return mod
}

func TestApplyRecordsSettingsAndSecondPlanSkips(t *testing.T) {
	config := testConfig(t)
	runner := &fakeRunner{authOK: true}
	mod := newTestModule(t, config, runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed {
		t.Fatal("first Plan without a success record should run the installer")
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(runner.runs) != 1 || runner.runs[0][0] != "bash" {
		t.Fatalf("installer runs = %v", runner.runs)
	}
	joined := strings.Join(runner.runs[0], " ")
	if !strings.Contains(joined, "--apply") || !strings.Contains(joined, "--skip-pair") || !strings.Contains(joined, "--profile") {
		t.Fatalf("installer command lacks safety/profile arguments: %v", runner.runs[0])
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	second, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second.Needed {
		t.Fatalf("second Plan should skip with matching state: %+v", second)
	}

	if err := os.WriteFile(config.Profile, []byte("export MODEL=changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !changed.Needed || changed.Fingerprint == change.Fingerprint {
		t.Fatal("profile content change did not invalidate the success record")
	}
}

func TestMissingAuthenticationStopsBeforeInstaller(t *testing.T) {
	config := testConfig(t)
	runner := &fakeRunner{authOK: false}
	mod := newTestModule(t, config, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	err = mod.Apply(context.Background(), change)
	if err == nil || !strings.Contains(err.Error(), "authenticate Happier") {
		t.Fatalf("Apply error = %v, want authentication stop", err)
	}
	if len(runner.runs) != 0 {
		t.Fatalf("installer ran despite missing auth: %v", runner.runs)
	}
}

func TestUnattendedModeRequiresSkipPair(t *testing.T) {
	config := testConfig(t)
	config.SkipPair = false
	if _, err := New(config, &fakeRunner{}, Options{}); err == nil {
		t.Fatal("New accepted happier without skip_pair")
	}
}

func TestDisabledModuleIsNoop(t *testing.T) {
	mod, err := New(nil, &fakeRunner{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil || change.Needed {
		t.Fatalf("disabled Plan = %+v, %v", change, err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}
