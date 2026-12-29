// Package desktop centralizes the desktop-role gate. It deliberately avoids
// $DISPLAY so an SSH session on an installed desktop is still recognized.
package desktop

import (
	"context"
	"fmt"
	"os"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

const defaultInstallerMediaPath = "/var/log/installer/media-info"

func EnsureRole(ctx context.Context, runner module.Runner, installerMediaPath string) error {
	statuses, err := dpkg.QueryStatus(ctx, runner)
	if err != nil {
		return fmt.Errorf("detect desktop role: %w", err)
	}
	if installerMediaPath == "" {
		installerMediaPath = defaultInstallerMediaPath
	}
	media, _ := os.ReadFile(installerMediaPath)
	if platform.DetectRole(statuses, string(media)) != platform.RoleDesktop {
		return fmt.Errorf(
			"desktop profile requires an installed Ubuntu desktop meta package; this host is not recognized as a desktop (use the base profile on servers or install a desktop meta package first)",
		)
	}
	return nil
}
