package desktoppackages

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

type fakeRunner struct {
	statuses map[string]string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name != "dpkg-query" {
		return "", fmt.Errorf("unexpected command %s", name)
	}
	var out strings.Builder
	for name, status := range f.statuses {
		fmt.Fprintf(&out, "%s\t%s\n", name, status)
	}
	return out.String(), nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	return nil
}

func desktopStatuses() map[string]string {
	statuses := map[string]string{"ubuntu-desktop": "installed"}
	for _, name := range catalog["24.04"] {
		statuses[name] = "installed"
	}
	return statuses
}

func TestDesktopPlanSkipsWhenAllPackagesInstalled(t *testing.T) {
	mod, err := New(platform.Info{ID: "ubuntu", VersionID: "24.04", Arch: "amd64"}, &fakeRunner{statuses: desktopStatuses()}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if change.Needed {
		t.Fatalf("Needed=true with all packages installed: %+v", change)
	}
}

func TestHeadlessHostIsStopped(t *testing.T) {
	mod, err := New(platform.Info{ID: "ubuntu", VersionID: "24.04", Arch: "amd64"}, &fakeRunner{statuses: map[string]string{}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mod.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "not recognized as a desktop") {
		t.Fatalf("Plan error = %v, want desktop role stop", err)
	}
}

func TestReleaseSpecificFusePackage(t *testing.T) {
	if !contains(catalog["22.04"], "libfuse2") || contains(catalog["22.04"], "libfuse2t64") {
		t.Fatalf("22.04 catalog has wrong fuse package: %v", catalog["22.04"])
	}
	if !contains(catalog["24.04"], "libfuse2t64") || contains(catalog["24.04"], "libfuse2") {
		t.Fatalf("24.04 catalog has wrong fuse package: %v", catalog["24.04"])
	}
}

func contains(items []string, wanted string) bool {
	for _, item := range items {
		if item == wanted {
			return true
		}
	}
	return false
}
