package timezone

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

type fakeRunner struct {
	timezone  string
	outputErr error
	runErr    error
	commands  [][]string
	runCalls  int
}

func (f *fakeRunner) Output(_ context.Context, _ string, args ...string) (string, error) {
	f.commands = append(f.commands, append([]string(nil), args...))
	if f.outputErr != nil {
		return "", f.outputErr
	}

	return f.timezone + "\n", nil
}

func (f *fakeRunner) Run(_ context.Context, _ string, args ...string) error {
	f.commands = append(f.commands, append([]string(nil), args...))
	f.runCalls++
	if f.runErr != nil {
		return f.runErr
	}

	if len(args) == 2 && args[0] == "set-timezone" {
		f.timezone = args[1]
	}

	return nil
}

func TestPlanMarksMatchingTimezoneAsCurrent(t *testing.T) {
	runner := &fakeRunner{timezone: "Asia/Shanghai"}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	if change.Needed {
		t.Fatalf("Needed = true, want false: %+v", change)
	}
	if change.Current != "Asia/Shanghai" || change.Target != "Asia/Shanghai" {
		t.Fatalf("unexpected change: %+v", change)
	}
}

func TestPlanShowsTimezoneDifference(t *testing.T) {
	runner := &fakeRunner{timezone: "Asia/Hong_Kong"}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	if !change.Needed {
		t.Fatalf("Needed = false, want true")
	}
	if change.Current != "Asia/Hong_Kong" || change.Target != "Asia/Shanghai" {
		t.Fatalf("unexpected change: %+v", change)
	}
}

func TestApplySkipsSetWhenAlreadyCorrect(t *testing.T) {
	runner := &fakeRunner{timezone: "Asia/Shanghai"}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	if runner.runCalls != 0 {
		t.Fatalf("Run() calls = %d, want 0", runner.runCalls)
	}
}

func TestApplySetsTimezoneAndVerifySucceeds(t *testing.T) {
	runner := &fakeRunner{timezone: "Asia/Hong_Kong"}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx := context.Background()
	change, err := mod.Plan(ctx)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if err := mod.Apply(ctx, change); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	if err := mod.Verify(ctx); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}

	want := []string{"set-timezone", "Asia/Shanghai"}
	if !reflect.DeepEqual(runner.commands[1], want) {
		t.Fatalf("set command = %v, want %v", runner.commands[1], want)
	}
	if runner.timezone != "Asia/Shanghai" {
		t.Fatalf("fake timezone = %q, want Asia/Shanghai", runner.timezone)
	}
}

func TestVerifyFailsWhenTimezoneDidNotChange(t *testing.T) {
	runner := &fakeRunner{timezone: "Asia/Hong_Kong"}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := mod.Verify(context.Background()); err == nil {
		t.Fatalf("Verify() error = nil, want mismatch error")
	}
}

func TestApplyRejectsPlanForAnotherTarget(t *testing.T) {
	runner := &fakeRunner{timezone: "Asia/Hong_Kong"}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	change := module.Change{
		Module:  name,
		Current: "Asia/Hong_Kong",
		Target:  "Asia/Tokyo",
		Needed:  true,
	}
	if err := mod.Apply(context.Background(), change); err == nil {
		t.Fatalf("Apply() error = nil, want target mismatch")
	}
}

func TestPlanReturnsCommandError(t *testing.T) {
	wantErr := errors.New("timedatectl unavailable")
	runner := &fakeRunner{outputErr: wantErr}
	mod, err := New("Asia/Shanghai", runner)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := mod.Plan(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("Plan() error = %v, want wrapped %v", err, wantErr)
	}
}

func TestNewRejectsInvalidTimezone(t *testing.T) {
	runner := &fakeRunner{}
	for _, target := range []string{"", "Local", "../etc/passwd", "Not/A_Real_Zone"} {
		if _, err := New(target, runner); err == nil {
			t.Errorf("New(%q) error = nil, want rejection", target)
		}
	}
}
