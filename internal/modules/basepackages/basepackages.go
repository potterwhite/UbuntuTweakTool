package basepackages

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/internal/module"
	"github.com/potterwhite/ubuntutweaktool/internal/platform"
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
	info     platform.Info
	packages []string
	runner   module.Runner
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
		info:     info,
		packages: append([]string(nil), packages...),
		runner:   runner,
	}, nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) target() string {
	return fmt.Sprintf("%d/%d base packages installed", len(m.packages), len(m.packages))
}

func (m *Module) current(installedCount int) string {
	host := "Ubuntu " + m.info.VersionID
	if m.info.Arch != "" {
		host += " (" + m.info.Arch + ")"
	}
	return fmt.Sprintf("%s, %d/%d base packages installed", host, installedCount, len(m.packages))
}

// missing asks dpkg for the status of all known packages in one query. A
// package absent from the output is simply not installed.
func (m *Module) missing(ctx context.Context) ([]string, int, error) {
	statuses, err := dpkg.QueryStatus(ctx, m.runner)
	if err != nil {
		return nil, 0, err
	}

	missing := make([]string, 0)
	installedCount := 0
	for _, packageName := range m.packages {
		if statuses[packageName] == "installed" {
			installedCount++
			continue
		}
		missing = append(missing, packageName)
	}

	return missing, installedCount, nil
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	missing, installedCount, err := m.missing(ctx)
	if err != nil {
		return module.Change{}, err
	}

	change := module.Change{
		Module:   name,
		Current:  m.current(installedCount),
		Target:   m.target(),
		Needed:   len(missing) > 0,
		Pending:  missing,
		Recovery: "package installation is not automatically rolled back; see /var/log/apt/history.log",
	}

	return change, nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target() {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target())
	}
	if !change.Needed {
		return nil
	}
	if len(change.Pending) == 0 {
		return fmt.Errorf("needed change has no pending package names")
	}

	allowed := make(map[string]bool, len(m.packages))
	for _, packageName := range m.packages {
		allowed[packageName] = true
	}

	seen := make(map[string]bool, len(change.Pending))
	for _, packageName := range change.Pending {
		if !allowed[packageName] {
			return fmt.Errorf("package %q is not in the Ubuntu %s base catalog", packageName, m.info.VersionID)
		}
		if seen[packageName] {
			return fmt.Errorf("package %q appears more than once in the plan", packageName)
		}
		seen[packageName] = true
	}

	args := append(
		[]string{"DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y"},
		change.Pending...,
	)
	if err := m.runner.Run(ctx, "env", args...); err != nil {
		return fmt.Errorf("install base packages: %w", err)
	}

	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	missing, _, err := m.missing(ctx)
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	if len(missing) > 0 {
		return fmt.Errorf("required packages are not installed: %s", strings.Join(missing, ", "))
	}

	return nil
}
