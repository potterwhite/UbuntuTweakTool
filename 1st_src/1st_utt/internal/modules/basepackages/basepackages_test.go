package basepackages

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

type fakeRunner struct {
	statuses  map[string]string
	rawOutput string
	outputErr error
	runErr    error
	runs      [][]string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name != "dpkg-query" {
		return "", fmt.Errorf("unexpected output command %s", name)
	}
	if f.outputErr != nil {
		return "", f.outputErr
	}
	if f.rawOutput != "" {
		return f.rawOutput, nil
	}

	var out strings.Builder
	for packageName, status := range f.statuses {
		fmt.Fprintf(&out, "%s\t%s\n", packageName, status)
	}
	return out.String(), nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	return f.runErr
}

func testInfo() platform.Info {
	return platform.Info{ID: "ubuntu", VersionID: "24.04", Arch: "amd64"}
}

func installedStatuses() map[string]string {
	statuses := make(map[string]string, len(commonPackages))
	for _, packageName := range commonPackages {
		statuses[packageName] = "installed"
	}
	return statuses
}

func newTestModule(t *testing.T, runner module.Runner) *Module {
	t.Helper()
	mod, err := New(testInfo(), runner)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return mod
}

func TestPlanAllInstalled(t *testing.T) {
	runner := &fakeRunner{statuses: installedStatuses()}
	mod := newTestModule(t, runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if change.Needed {
		t.Fatalf("Needed = true, want false: %+v", change)
	}
	if len(change.Pending) != 0 {
		t.Errorf("Pending = %v, want empty", change.Pending)
	}
	if !strings.Contains(change.Current, "Ubuntu 24.04 (amd64)") {
		t.Errorf("Current = %q, want OS and architecture", change.Current)
	}

	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if len(runner.runs) != 0 {
		t.Errorf("Apply ran commands for installed packages: %v", runner.runs)
	}
}

func TestPlanMissingPackagesAndApply(t *testing.T) {
	statuses := installedStatuses()
	delete(statuses, "curl")
	delete(statuses, "git")
	statuses["vim"] = "config-files"
	runner := &fakeRunner{statuses: statuses}
	mod := newTestModule(t, runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if !change.Needed {
		t.Fatal("Needed = false, want true")
	}
	wantPending := []string{"curl", "git", "vim"}
	if strings.Join(change.Pending, ",") != strings.Join(wantPending, ",") {
		t.Fatalf("Pending = %v, want %v", change.Pending, wantPending)
	}

	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	if len(runner.runs) != 1 {
		t.Fatalf("Run calls = %v, want one apt-get invocation", runner.runs)
	}
	wantCommand := []string{
		"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y",
		"curl", "git", "vim",
	}
	if strings.Join(runner.runs[0], " ") != strings.Join(wantCommand, " ") {
		t.Errorf("command = %v, want %v", runner.runs[0], wantCommand)
	}
}

func TestApplyRejectsChangedTargetOrUnknownPackage(t *testing.T) {
	mod := newTestModule(t, &fakeRunner{})
	valid := module.Change{
		Module:  name,
		Target:  mod.target(),
		Needed:  true,
		Pending: []string{"curl"},
	}

	wrongModule := valid
	wrongModule.Module = "timezone"
	if err := mod.Apply(context.Background(), wrongModule); err == nil {
		t.Error("Apply accepted a change for another module")
	}

	wrongTarget := valid
	wrongTarget.Target = "some other target"
	if err := mod.Apply(context.Background(), wrongTarget); err == nil {
		t.Error("Apply accepted a change with the wrong target")
	}

	unknownPackage := valid
	unknownPackage.Pending = []string{"not-in-catalog"}
	if err := mod.Apply(context.Background(), unknownPackage); err == nil {
		t.Error("Apply accepted a package outside the catalog")
	}

	duplicate := valid
	duplicate.Pending = []string{"curl", "curl"}
	if err := mod.Apply(context.Background(), duplicate); err == nil {
		t.Error("Apply accepted duplicate pending packages")
	}

	empty := valid
	empty.Pending = nil
	if err := mod.Apply(context.Background(), empty); err == nil {
		t.Error("Apply accepted Needed=true without pending packages")
	}
}

func TestQueryFailure(t *testing.T) {
	sentinel := errors.New("dpkg unavailable")
	runner := &fakeRunner{outputErr: sentinel}
	mod := newTestModule(t, runner)

	_, err := mod.Plan(context.Background())
	if !errors.Is(err, sentinel) {
		t.Fatalf("Plan error = %v, want wrapped query error", err)
	}
	if err := mod.Verify(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("Verify error = %v, want wrapped query error", err)
	}
}

func TestVerifyReportsMissingPackages(t *testing.T) {
	statuses := installedStatuses()
	delete(statuses, "nmap")
	runner := &fakeRunner{statuses: statuses}
	mod := newTestModule(t, runner)

	err := mod.Verify(context.Background())
	if err == nil || !strings.Contains(err.Error(), "nmap") {
		t.Fatalf("Verify error = %v, want nmap listed", err)
	}
}

func TestVerifyAcceptsInstalledPackages(t *testing.T) {
	runner := &fakeRunner{statuses: installedStatuses()}
	mod := newTestModule(t, runner)
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatalf("Verify returned error: %v", err)
	}
}

func TestMalformedDpkgOutput(t *testing.T) {
	runner := &fakeRunner{rawOutput: "this is not dpkg output\n"}
	mod := newTestModule(t, runner)
	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unexpected dpkg-query output") {
		t.Fatalf("Plan error = %v, want malformed output error", err)
	}
}

func TestAptFailureIsWrapped(t *testing.T) {
	sentinel := errors.New("apt failed")
	runner := &fakeRunner{runErr: sentinel}
	mod := newTestModule(t, runner)
	change := module.Change{
		Module:  name,
		Target:  mod.target(),
		Needed:  true,
		Pending: []string{"curl"},
	}

	err := mod.Apply(context.Background(), change)
	if !errors.Is(err, sentinel) {
		t.Fatalf("Apply error = %v, want wrapped apt failure", err)
	}
}

func TestNewRejectsUnsupportedSystem(t *testing.T) {
	if _, err := New(platform.Info{ID: "debian", VersionID: "12"}, &fakeRunner{}); err == nil {
		t.Error("New accepted Debian")
	}
	if _, err := New(platform.Info{ID: "ubuntu", VersionID: "20.04"}, &fakeRunner{}); err == nil {
		t.Error("New accepted unsupported Ubuntu 20.04")
	}
}

func TestNewAcceptsUbuntu2204(t *testing.T) {
	info := testInfo()
	info.VersionID = "22.04"
	if _, err := New(info, &fakeRunner{}); err != nil {
		t.Fatalf("New rejected Ubuntu 22.04: %v", err)
	}
}
