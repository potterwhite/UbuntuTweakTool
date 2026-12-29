package platform

import "testing"

func TestDetectRoleDoesNotDependOnDisplay(t *testing.T) {
	statuses := map[string]string{"ubuntu-desktop": "installed"}
	if role := DetectRole(statuses, ""); role != RoleDesktop {
		t.Fatalf("role = %q, want desktop", role)
	}
}

func TestDetectRoleServerFromInstallerMedia(t *testing.T) {
	if role := DetectRole(map[string]string{}, "Ubuntu Server 24.04 LTS"); role != RoleServer {
		t.Fatalf("role = %q, want server", role)
	}
}

func TestDetectRoleHeadlessWhenEvidenceIsInsufficient(t *testing.T) {
	statuses := map[string]string{"ubuntu-desktop": "config-files"}
	if role := DetectRole(statuses, ""); role != RoleHeadless {
		t.Fatalf("role = %q, want headless", role)
	}
}
