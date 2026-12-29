package desktoppackages

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/desktop"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/packagebundle"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

const name = "desktop-packages"

var commonPackages = []string{
	"vlc",
	"screenfetch",
	"fcitx5",
	"fcitx5-chinese-addons",
	"fcitx5-frontend-gtk4",
	"fcitx5-frontend-gtk3",
	"fcitx5-frontend-gtk2",
	"fcitx5-frontend-qt5",
	"fcitx5-config-qt",
	"im-config",
	"gnome-tweaks",
	"dconf-editor",
	"chromium-browser",
}

func releasePackages(extra ...string) []string {
	packages := append([]string(nil), commonPackages...)
	return append(packages, extra...)
}

// libfuse2 was renamed to libfuse2t64 in Ubuntu 24.04. Keeping the catalogs
// explicit prevents a package rename from silently installing the wrong name.
var catalog = map[string][]string{
	"22.04": releasePackages("libfuse2"),
	"24.04": releasePackages("libfuse2t64"),
}

type Options struct {
	InstallerMediaPath string
}

type Module struct {
	*packagebundle.Bundle
	runner             module.Runner
	installerMediaPath string
}

func New(info platform.Info, runner module.Runner, options Options) (*Module, error) {
	if err := info.ValidateUbuntu(); err != nil {
		return nil, err
	}

	packages, ok := catalog[info.VersionID]
	if !ok {
		supported := make([]string, 0, len(catalog))
		for release := range catalog {
			supported = append(supported, release)
		}
		sort.Strings(supported)
		return nil, fmt.Errorf(
			"unsupported Ubuntu %q for %s; supported releases: %s",
			info.VersionID, name, strings.Join(supported, ", "),
		)
	}

	return &Module{
		Bundle:             packagebundle.New(name, "desktop packages", info, packages, runner),
		runner:             runner,
		installerMediaPath: options.InstallerMediaPath,
	}, nil
}

func (m *Module) ensureDesktop(ctx context.Context) error {
	return desktop.EnsureRole(ctx, m.runner, m.installerMediaPath)
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	if err := m.ensureDesktop(ctx); err != nil {
		return module.Change{}, err
	}
	return m.Bundle.Plan(ctx)
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if err := m.ensureDesktop(ctx); err != nil {
		return err
	}
	return m.Bundle.Apply(ctx, change)
}

func (m *Module) Verify(ctx context.Context) error {
	if err := m.ensureDesktop(ctx); err != nil {
		return err
	}
	return m.Bundle.Verify(ctx)
}
