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
	if _, err := Modules("personal"); err == nil {
		t.Fatal("Modules accepted an unknown profile")
	}
}
