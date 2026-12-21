package platform

import "strings"

type Role string

const (
	RoleDesktop  Role = "desktop"
	RoleServer   Role = "server"
	RoleHeadless Role = "headless"
)

var desktopPackages = map[string]bool{
	"ubuntu-desktop":               true,
	"ubuntu-desktop-minimal":       true,
	"kubuntu-desktop":              true,
	"xubuntu-desktop":              true,
	"lubuntu-desktop":              true,
	"ubuntustudio-desktop":         true,
	"unity-desktop":                true,
	"cinnamon-desktop-environment": true,
}

// DetectRole avoids the old DISPLAY check. A machine can be a desktop even when
// the current SSH session has no graphical environment. Without installer
// evidence, Server and a minimal headless system cannot be distinguished
// reliably, so those are reported as headless rather than guessing.
func DetectRole(packageStatuses map[string]string, installerMediaInfo string) Role {
	for packageName := range desktopPackages {
		if packageStatuses[packageName] == "installed" {
			return RoleDesktop
		}
	}

	media := strings.ToLower(installerMediaInfo)
	if strings.Contains(media, "ubuntu server") {
		return RoleServer
	}

	return RoleHeadless
}
