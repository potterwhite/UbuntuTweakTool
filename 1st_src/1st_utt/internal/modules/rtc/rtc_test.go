package rtc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

type fakeRunner struct {
	local     string
	outputErr error
	runErr    error
	runs      [][]string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if f.outputErr != nil {
		return "", f.outputErr
	}
	if name != "timedatectl" {
		return "", fmt.Errorf("unexpected command %s", name)
	}
	return f.local, nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	if f.runErr == nil && len(args) == 2 && args[0] == "set-local-rtc" {
		if args[1] == "1" {
			f.local = "yes"
		} else {
			f.local = "no"
		}
	}
	return f.runErr
}

func TestPlanAndApplyUTC(t *testing.T) {
	runner := &fakeRunner{local: "yes"}
	mod, err := New("utc", runner)
	if err != nil {
		t.Fatal(err)
	}

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed || change.Current != "local" || change.Target != "utc" {
		t.Fatalf("unexpected change: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"timedatectl", "set-local-rtc", "0"}
	if strings.Join(runner.runs[0], " ") != strings.Join(want, " ") {
		t.Errorf("command = %v, want %v", runner.runs[0], want)
	}
}

func TestAlreadyCorrectSkipsApply(t *testing.T) {
	runner := &fakeRunner{local: "no"}
	mod, _ := New("utc", runner)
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

func TestUnexpectedValueAndQueryFailure(t *testing.T) {
	mod, _ := New("local", &fakeRunner{local: "maybe"})
	if _, err := mod.Plan(context.Background()); err == nil {
		t.Fatal("Plan accepted unexpected LocalRTC value")
	}

	sentinel := errors.New("no systemd")
	mod, _ = New("local", &fakeRunner{outputErr: sentinel})
	if _, err := mod.Plan(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("Plan error = %v, want query failure", err)
	}
}

func TestInvalidTargetAndWrongChange(t *testing.T) {
	if _, err := New("hardware", &fakeRunner{}); err == nil {
		t.Fatal("New accepted invalid RTC target")
	}
	mod, _ := New("local", &fakeRunner{})
	err := mod.Apply(context.Background(), module.Change{Module: name, Target: "utc", Needed: true})
	if err == nil {
		t.Fatal("Apply accepted wrong target")
	}
}
