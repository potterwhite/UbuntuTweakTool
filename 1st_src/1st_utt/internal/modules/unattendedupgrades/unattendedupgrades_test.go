package unattendedupgrades

import (
	"context"
	"strings"
	"testing"
)

type fakeRunner struct {
	installed bool
	runs      [][]string
}

func (f *fakeRunner) Output(_ context.Context, name string, _ ...string) (string, error) {
	if f.installed {
		return "unattended-upgrades\tinstalled\n", nil
	}
	return "", nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	if len(args) > 2 && args[2] == "remove" {
		f.installed = false
	}
	if len(args) > 2 && args[2] == "install" {
		f.installed = true
	}
	return nil
}

func TestRemoveInstalledPackage(t *testing.T) {
	runner := &fakeRunner{installed: true}
	mod, err := New("remove", runner)
	if err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed || change.Current != "installed" {
		t.Fatalf("unexpected change: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if len(runner.runs) != 1 || strings.Join(runner.runs[0], " ") != "env DEBIAN_FRONTEND=noninteractive apt-get remove -y unattended-upgrades" {
		t.Fatalf("commands = %v", runner.runs)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestAlreadyRemovedSkipsApply(t *testing.T) {
	runner := &fakeRunner{installed: false}
	mod, _ := New("remove", runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if change.Needed {
		t.Fatal("Needed = true, want false")
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if len(runner.runs) != 0 {
		t.Fatalf("unexpected commands: %v", runner.runs)
	}
}

func TestInstallTarget(t *testing.T) {
	runner := &fakeRunner{installed: false}
	mod, _ := New("install", runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed {
		t.Fatal("Needed = false, want true")
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidTarget(t *testing.T) {
	if _, err := New("disable-service", &fakeRunner{}); err == nil {
		t.Fatal("New accepted unsupported target")
	}
}
