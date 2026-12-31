package profile

import (
	"strings"
	"testing"
)

func TestBaseProfileContainsOnlyBaseModules(t *testing.T) {
	modules, err := Modules("base")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(modules, ",")
	for _, forbidden := range []string{"samba", "happier", "fstab", "grub-cmdline", "unattended-upgrades"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("base profile contains %q: %v", forbidden, modules)
		}
	}
	if len(modules) != 5 {
		t.Fatalf("base modules = %v, want five", modules)
	}
}

func TestUnknownProfile(t *testing.T) {
	if _, err := Modules("does-not-exist"); err == nil {
		t.Fatal("Modules accepted an unknown profile")
	}
}

func TestDesktopAndPersonalIsolation(t *testing.T) {
	base, _ := Modules("base")
	desktop, err := Modules("desktop")
	if err != nil {
		t.Fatal(err)
	}
	personal, err := Modules("personal")
	if err != nil {
		t.Fatal(err)
	}

	for _, moduleName := range []string{"samba", "fstab", "happier", "ubuntu-pro"} {
		if contains(desktop, moduleName) {
			t.Errorf("desktop profile contains personal module %q", moduleName)
		}
	}
	if !contains(desktop, "desktop-packages") || !contains(desktop, "fcitx5-environment") {
		t.Errorf("desktop profile is missing desktop modules: %v", desktop)
	}
	if contains(personal, "desktop-packages") || contains(personal, "fcitx5-environment") {
		t.Errorf("personal profile unexpectedly requires a desktop: %v", personal)
	}
	for _, moduleName := range []string{"samba", "fstab", "happier", "ubuntu-pro"} {
		if !contains(personal, moduleName) {
			t.Errorf("personal profile is missing %q", moduleName)
		}
	}
	if len(desktop) <= len(base) || len(personal) <= len(base) {
		t.Errorf("desktop/personal profiles should extend base: base=%v desktop=%v personal=%v", base, desktop, personal)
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
