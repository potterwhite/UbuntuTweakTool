package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

type fakeModule struct {
	name      string
	change    module.Change
	planErr   error
	applyErr  error
	verifyErr error
	plans     int
	applies   int
	verifies  int
}

func (f *fakeModule) Name() string {
	return f.name
}

func (f *fakeModule) Plan(_ context.Context) (module.Change, error) {
	f.plans++
	if f.planErr != nil {
		return module.Change{}, f.planErr
	}
	return f.change, nil
}

func (f *fakeModule) Apply(_ context.Context, _ module.Change) error {
	f.applies++
	return f.applyErr
}

func (f *fakeModule) Verify(_ context.Context) error {
	f.verifies++
	return f.verifyErr
}

func neededFake(name string) *fakeModule {
	return &fakeModule{
		name: name,
		change: module.Change{
			Module:  name,
			Current: "before",
			Target:  "after",
			Needed:  true,
		},
	}
}

func assumeRoot(t *testing.T) {
	t.Helper()
	oldGeteuid := geteuid
	geteuid = func() int { return 0 }
	t.Cleanup(func() { geteuid = oldGeteuid })
}

func TestProfilePlanningFailurePreventsEveryApply(t *testing.T) {
	first := neededFake("first")
	second := neededFake("second")
	second.planErr = errors.New("probe failed")

	err := applyModules(
		context.Background(),
		[]module.Module{first, second},
		strings.NewReader(""),
		io.Discard,
		true,
		true,
	)
	if err == nil || !strings.Contains(err.Error(), "plan second") {
		t.Fatalf("applyModules error = %v, want plan second failure", err)
	}
	if first.applies != 0 || second.applies != 0 {
		t.Fatalf("Apply called after planning failure: first=%d second=%d", first.applies, second.applies)
	}
}

func TestApplyCancellationDoesNotModifyAnything(t *testing.T) {
	assumeRoot(t)
	first := neededFake("first")
	second := neededFake("second")

	err := applyModules(
		context.Background(),
		[]module.Module{first, second},
		strings.NewReader("n\n"),
		io.Discard,
		false,
		true,
	)
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("applyModules error = %v, want cancellation", err)
	}
	if first.applies != 0 || second.applies != 0 {
		t.Fatalf("Apply called after cancellation: first=%d second=%d", first.applies, second.applies)
	}
}

func TestApplyRunsAndVerifiesEachNeededModule(t *testing.T) {
	assumeRoot(t)
	first := neededFake("first")
	second := neededFake("second")

	err := applyModules(
		context.Background(),
		[]module.Module{first, second},
		strings.NewReader(""),
		io.Discard,
		true,
		true,
	)
	if err != nil {
		t.Fatalf("applyModules returned error: %v", err)
	}
	for _, mod := range []*fakeModule{first, second} {
		if mod.applies != 1 {
			t.Errorf("%s Apply count = %d, want 1", mod.name, mod.applies)
		}
		if mod.verifies != 1 {
			t.Errorf("%s Verify count = %d, want 1", mod.name, mod.verifies)
		}
	}
}

func TestNothingNeededVerifiesWithoutRootCheck(t *testing.T) {
	oldGeteuid := geteuid
	geteuid = func() int {
		t.Fatal("root check should not run when no changes are needed")
		return 1
	}
	t.Cleanup(func() { geteuid = oldGeteuid })

	mod := neededFake("already-correct")
	mod.change.Needed = false
	err := applyModules(
		context.Background(),
		[]module.Module{mod},
		strings.NewReader(""),
		io.Discard,
		false,
		false,
	)
	if err != nil {
		t.Fatalf("applyModules returned error: %v", err)
	}
	if mod.applies != 0 {
		t.Errorf("Apply count = %d, want 0", mod.applies)
	}
	if mod.verifies != 1 {
		t.Errorf("Verify count = %d, want 1", mod.verifies)
	}
}

type replanFakeModule struct {
	fakeModule
	initial   module.Change
	latest    module.Change
	planCalls int
}

func (f *replanFakeModule) Plan(_ context.Context) (module.Change, error) {
	f.planCalls++
	if f.planCalls == 1 {
		return f.initial, nil
	}
	return f.latest, nil
}

func (f *replanFakeModule) FreshPlanBeforeApply() bool {
	return true
}

func TestProfileReplansUpgradeAfterEarlierModule(t *testing.T) {
	assumeRoot(t)
	mirror := neededFake("apt-mirror")
	upgradeBase := neededFake("apt-upgrade")
	upgradeBase.change.Needed = false
	upgradeBase.change.Current = "0 upgrades; fresh indexes"
	upgrade := &replanFakeModule{
		fakeModule: *upgradeBase,
		initial:    upgradeBase.change,
		latest: module.Change{
			Module:  "apt-upgrade",
			Current: "10 upgrades after index refresh",
			Target:  upgradeBase.change.Target,
			Needed:  true,
		},
	}

	err := applyModules(
		context.Background(),
		[]module.Module{mirror, upgrade},
		strings.NewReader(""),
		io.Discard,
		true,
		true,
	)
	if err != nil {
		t.Fatalf("applyModules returned error: %v", err)
	}
	if upgrade.planCalls != 2 {
		t.Errorf("Plan calls = %d, want initial plan and refresh plan", upgrade.planCalls)
	}
	if upgrade.applies != 1 {
		t.Errorf("Apply count = %d, want 1 from refreshed plan", upgrade.applies)
	}
}

func TestProfileSecondConfirmationReusesBufferedInput(t *testing.T) {
	assumeRoot(t)
	mirror := neededFake("apt-mirror")
	upgradeBase := neededFake("apt-upgrade")
	upgradeBase.change.Needed = false
	upgrade := &replanFakeModule{
		fakeModule: *upgradeBase,
		initial:    upgradeBase.change,
		latest: module.Change{
			Module:  "apt-upgrade",
			Current: "new upgrades after index refresh",
			Target:  upgradeBase.change.Target,
			Needed:  true,
		},
	}

	err := applyModules(
		context.Background(),
		[]module.Module{mirror, upgrade},
		strings.NewReader("y\ny\n"),
		io.Discard,
		false,
		true,
	)
	if err != nil {
		t.Fatalf("second confirmation failed: %v", err)
	}
	if upgrade.applies != 1 {
		t.Fatalf("Apply count = %d, want 1", upgrade.applies)
	}
}

func TestUnknownActionIsUsageError(t *testing.T) {
	err := run(context.Background(), []string{"explode"}, strings.NewReader(""), io.Discard)
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Fatalf("error = %v, want usageError", err)
	}
}

func TestTargetDependentModulesAreRejectedInProfiles(t *testing.T) {
	for _, name := range []string{"grub-cmdline", "unattended-upgrades"} {
		_, err := buildModules([]string{name}, hostconfig.Config{}, nil)
		var usage *usageError
		if !errors.As(err, &usage) {
			t.Fatalf("buildModules(%s) error = %v, want usageError", name, err)
		}
	}
}

func TestListCatalogDoesNotRequireHost(t *testing.T) {
	var output strings.Builder
	if err := run(context.Background(), []string{"list"}, strings.NewReader(""), &output); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, wanted := range []string{"profiles:", "personal-desktop", "fstab", "happier"} {
		if !strings.Contains(text, wanted) {
			t.Errorf("list output missing %q:\n%s", wanted, text)
		}
	}
}
