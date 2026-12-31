// Package bundle implements the common plan/apply/verify lifecycle for a
// fixed, release-specific set of apt packages.
package packagebundle

import (
	"context"
	"fmt"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

type Bundle struct {
	name        string
	description string
	info        platform.Info
	packages    []string
	runner      module.Runner
}

func New(
	name string,
	description string,
	info platform.Info,
	packages []string,
	runner module.Runner,
) *Bundle {
	return &Bundle{
		name:        name,
		description: description,
		info:        info,
		packages:    append([]string(nil), packages...),
		runner:      runner,
	}
}

func (b *Bundle) Name() string {
	return b.name
}

// Target is also used as part of Apply's plan identity.
func (b *Bundle) Target() string {
	return fmt.Sprintf("%d/%d %s installed", len(b.packages), len(b.packages), b.description)
}

func (b *Bundle) current(installedCount int) string {
	host := "Ubuntu " + b.info.VersionID
	if b.info.Arch != "" {
		host += " (" + b.info.Arch + ")"
	}
	return fmt.Sprintf(
		"%s, %d/%d %s installed",
		host,
		installedCount,
		len(b.packages),
		b.description,
	)
}

func (b *Bundle) missing(ctx context.Context) ([]string, int, error) {
	statuses, err := dpkg.QueryStatus(ctx, b.runner)
	if err != nil {
		return nil, 0, err
	}

	missing := make([]string, 0)
	installedCount := 0
	for _, packageName := range b.packages {
		if statuses[packageName] == "installed" {
			installedCount++
			continue
		}
		missing = append(missing, packageName)
	}

	return missing, installedCount, nil
}

func (b *Bundle) Plan(ctx context.Context) (module.Change, error) {
	missing, installedCount, err := b.missing(ctx)
	if err != nil {
		return module.Change{}, err
	}

	return module.Change{
		Module:   b.name,
		Current:  b.current(installedCount),
		Target:   b.Target(),
		Needed:   len(missing) > 0,
		Pending:  missing,
		Recovery: "package installation is not automatically rolled back; see /var/log/apt/history.log",
	}, nil
}

func (b *Bundle) Apply(ctx context.Context, change module.Change) error {
	if change.Module != b.name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, b.name)
	}
	if change.Target != b.Target() {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, b.Target())
	}
	if !change.Needed {
		return nil
	}
	if len(change.Pending) == 0 {
		return fmt.Errorf("needed change has no pending package names")
	}

	allowed := make(map[string]bool, len(b.packages))
	for _, packageName := range b.packages {
		allowed[packageName] = true
	}

	seen := make(map[string]bool, len(change.Pending))
	for _, packageName := range change.Pending {
		if !allowed[packageName] {
			return fmt.Errorf(
				"package %q is not in the Ubuntu %s %s catalog",
				packageName,
				b.info.VersionID,
				b.name,
			)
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
	if err := b.runner.Run(ctx, "env", args...); err != nil {
		return fmt.Errorf("install %s: %w", b.description, err)
	}

	return nil
}

func (b *Bundle) Verify(ctx context.Context) error {
	missing, _, err := b.missing(ctx)
	if err != nil {
		return fmt.Errorf("verify %s: %w", b.name, err)
	}
	if len(missing) > 0 {
		return fmt.Errorf("required packages are not installed: %s", strings.Join(missing, ", "))
	}

	return nil
}
