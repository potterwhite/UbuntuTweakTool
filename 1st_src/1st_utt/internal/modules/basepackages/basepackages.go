package basepackages

import (
	"fmt"
	"sort"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/packagebundle"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

const name = "base-packages"

var commonPackages = []string{
	"curl",
	"git",
	"lm-sensors",
	"locate",
	"minicom",
	"net-tools",
	"nfs-kernel-server",
	"nmap",
	"openssh-server",
	"pigz",
	"python3-pip",
	"vim",
}

// Keep release-specific catalogs explicit. The two releases currently use the
// same list, but a package rename must not be hidden in one unversioned list.
var catalog = map[string][]string{
	"22.04": commonPackages,
	"24.04": commonPackages,
}

type Module struct {
	*packagebundle.Bundle
}

func New(info platform.Info, runner module.Runner) (*Module, error) {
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
		Bundle: packagebundle.New(name, "base packages", info, packages, runner),
	}, nil
}

func (m *Module) target() string {
	return m.Target()
}
