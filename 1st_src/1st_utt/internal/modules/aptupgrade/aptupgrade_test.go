package aptupgrade

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	summary      string
	outputErr    error
	runErr       error
	updateOutput string
	runs         [][]string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name != "env" || len(args) != 5 || args[0] != "LC_ALL=C" || args[1] != "LANGUAGE=C" ||
		args[2] != "apt-get" || args[3] != "-s" || args[4] != "upgrade" {
		return "", errors.New("unexpected simulation command")
	}
	return f.summary, f.outputErr
}

func (f *fakeRunner) RunOutput(_ context.Context, name string, args ...string) (string, error) {
	if name != "env" || len(args) != 4 || args[0] != "LC_ALL=C" || args[1] != "LANGUAGE=C" ||
		args[2] != "apt-get" || args[3] != "update" {
		return "", errors.New("unexpected apt update command")
	}
	f.runs = append(f.runs, append([]string{name}, args...))
	return f.updateOutput, f.runErr
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	return f.runErr
}

func freshTestOptions(t *testing.T) Options {
	t.Helper()
	dir := t.TempDir()
	systemStamp := filepath.Join(dir, "system-stamp")
	now := time.Now()
	if err := os.WriteFile(systemStamp, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(systemStamp, now, now); err != nil {
		t.Fatal(err)
	}
	return Options{
		SystemStampPath: systemStamp,
		UTTStampPath:    filepath.Join(dir, "utt-stamp"),
		MaxIndexAge:     24 * time.Hour,
		Now:             func() time.Time { return now },
	}
}

func newTestModule(t *testing.T, runner *fakeRunner) *Module {
	t.Helper()
	return NewWithOptions(runner, freshTestOptions(t))
}

func TestParseSummary(t *testing.T) {
	out := "206 upgraded, 0 newly installed, 0 to remove and 3 not upgraded.\n"
	counts, err := parseSummary(out)
	if err != nil {
		t.Fatal(err)
	}
	if counts.upgraded != 206 || counts.notUpgraded != 3 {
		t.Fatalf("counts = %+v", counts)
	}
	if !counts.needed() {
		t.Fatal("needed() = false, want true")
	}
}

func TestPlanNoUpgradesWithFreshIndexes(t *testing.T) {
	runner := &fakeRunner{summary: "0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n"}
	mod := newTestModule(t, runner)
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
		t.Fatalf("commands ran for no-op: %v", runner.runs)
	}
}

func TestStaleIndexesTriggerUpdateEvenWithZeroUpgrades(t *testing.T) {
	runner := &fakeRunner{summary: "0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n"}
	options := freshTestOptions(t)
	options.SystemStampPath = filepath.Join(t.TempDir(), "missing-system")
	mod := NewWithOptions(runner, options)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed || !strings.Contains(change.Current, "no successful package-index update stamp") {
		t.Fatalf("stale plan = %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if len(runner.runs) != 2 {
		t.Fatalf("commands = %v, want update and upgrade", runner.runs)
	}
	if _, err := os.Stat(options.UTTStampPath); err != nil {
		t.Fatalf("UTT update stamp was not written: %v", err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatalf("Verify after recorded update failed: %v", err)
	}
}

func TestApplyUpdatesIndexesThenUpgrades(t *testing.T) {
	runner := &fakeRunner{summary: "2 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n"}
	mod := newTestModule(t, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if len(runner.runs) != 2 {
		t.Fatalf("commands = %v, want update and upgrade", runner.runs)
	}
	if strings.Join(runner.runs[0], " ") != "env LC_ALL=C LANGUAGE=C apt-get update" {
		t.Errorf("first command = %v, want checked apt-get update", runner.runs[0])
	}
	if runner.runs[1][0] != "env" || runner.runs[1][3] != "upgrade" {
		t.Errorf("second command = %v, want env apt-get upgrade", runner.runs[1])
	}
}

func TestUpdateZeroExitWithDownloadErrorsBlocksUpgradeAndStamp(t *testing.T) {
	runner := &fakeRunner{
		summary: "1 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n",
		updateOutput: "Err:1 http://mirror.example/ubuntu noble InRelease\n" +
			"W: Some index files failed to download. They have been ignored, or old ones used instead.\n",
	}
	mod := newTestModule(t, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	err = mod.Apply(context.Background(), change)
	if err == nil || !strings.Contains(err.Error(), "failed package-index downloads") {
		t.Fatalf("Apply error = %v, want hidden APT download failure", err)
	}
	if len(runner.runs) != 1 {
		t.Fatalf("commands = %v, upgrade must not run after failed index refresh", runner.runs)
	}
	if _, err := os.Stat(mod.uttStampPath); !os.IsNotExist(err) {
		t.Fatalf("update stamp exists after failed update; stat error = %v", err)
	}
}

func TestVerifyReportsRemainingUpgrades(t *testing.T) {
	runner := &fakeRunner{summary: "1 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.\n"}
	mod := newTestModule(t, runner)
	if err := mod.Verify(context.Background()); err == nil {
		t.Fatal("Verify accepted pending upgrades")
	}
}

func TestMalformedSummary(t *testing.T) {
	mod := newTestModule(t, &fakeRunner{summary: "apt output changed\n"})
	if _, err := mod.Plan(context.Background()); err == nil {
		t.Fatal("Plan accepted malformed apt output")
	}
}

func TestSimulationFailureIsWrapped(t *testing.T) {
	sentinel := errors.New("apt unavailable")
	mod := newTestModule(t, &fakeRunner{outputErr: sentinel})
	if _, err := mod.Plan(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("Plan error = %v, want wrapped failure", err)
	}
}

func TestHeldBackPackagesBlockPlanAndVerify(t *testing.T) {
	runner := &fakeRunner{summary: "0 upgraded, 0 newly installed, 0 to remove and 3 not upgraded.\n"}
	mod := newTestModule(t, runner)

	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "held/not upgraded") ||
		!strings.Contains(err.Error(), "full-upgrade") {
		t.Fatalf("Plan error = %v, want explicit held-back manual blocker", err)
	}
	for _, want := range []string{"Reason:", "Check:", "Next:", "  1. ", "  2. "} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("Plan error %q does not contain structured section %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "; UTT will not") {
		t.Fatalf("Plan error still uses the old compressed long sentence: %v", err)
	}
	if err := mod.Verify(context.Background()); err == nil ||
		!strings.Contains(err.Error(), "held/not upgraded") {
		t.Fatalf("Verify error = %v, want held-back failure", err)
	}
	if len(runner.runs) != 0 {
		t.Fatalf("commands ran while held-back state blocked planning: %v", runner.runs)
	}
}

func TestRecordUpdateStampMakesStateDirTraversable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "utt-state")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	mod := NewWithOptions(&fakeRunner{}, Options{
		UTTStampPath: filepath.Join(dir, "apt-update-success"),
	})
	if err := mod.recordUpdateStamp(); err != nil {
		t.Fatalf("recordUpdateStamp returned error: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o755 {
		t.Fatalf("state directory mode = %o, want 755", perm)
	}
}

func TestIndexStatusIgnoresUnreadableUTTStampWhenSystemStampIsFresh(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	options := freshTestOptions(t)
	dir := filepath.Join(t.TempDir(), "locked-state")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	stamp := filepath.Join(dir, "apt-update-success")
	if err := os.WriteFile(stamp, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	options.UTTStampPath = stamp
	mod := NewWithOptions(&fakeRunner{}, options)

	fresh, detail, err := mod.indexStatus()
	if err != nil {
		t.Fatalf("indexStatus returned permission error: %v", err)
	}
	if !fresh {
		t.Fatalf("fresh system stamp was ignored: %s", detail)
	}
}
