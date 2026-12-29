package unattendedupgrades

import (
	"context"
	"fmt"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "unattended-upgrades"

type Module struct {
	remove bool
	target string
	runner module.Runner
}

func New(target string, runner module.Runner) (*Module, error) {
	var remove bool
	switch target {
	case "remove":
		remove = true
	case "install":
		remove = false
	default:
		return nil, fmt.Errorf("unattended-upgrades target must be %q or %q", "remove", "install")
	}
	return &Module{remove: remove, target: target, runner: runner}, nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) installed(ctx context.Context) (bool, error) {
	statuses, err := dpkg.QueryStatus(ctx, m.runner)
	if err != nil {
		return false, err
	}
	return statuses["unattended-upgrades"] == "installed", nil
}

func stateName(installed bool) string {
	if installed {
		return "installed"
	}
	return "removed"
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	installed, err := m.installed(ctx)
	if err != nil {
		return module.Change{}, err
	}
	needed := installed == m.remove

	recovery := "package state change is not automatically rolled back"
	if m.remove {
		recovery = "removing this package disables its automatic package installation role; security updates may require manual action"
	}

	return module.Change{
		Module:   name,
		Current:  stateName(installed),
		Target:   m.target,
		Needed:   needed,
		Recovery: recovery,
	}, nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target)
	}
	if !change.Needed {
		return nil
	}

	action := "install"
	if m.remove {
		action = "remove"
	}
	if err := m.runner.Run(
		ctx,
		"env",
		"DEBIAN_FRONTEND=noninteractive",
		"apt-get", action, "-y", "unattended-upgrades",
	); err != nil {
		return fmt.Errorf("%s unattended-upgrades: %w", action, err)
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	installed, err := m.installed(ctx)
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	wantInstalled := !m.remove
	if installed != wantInstalled {
		return fmt.Errorf("unattended-upgrades is %s, expected %s", stateName(installed), m.target)
	}
	return nil
}
