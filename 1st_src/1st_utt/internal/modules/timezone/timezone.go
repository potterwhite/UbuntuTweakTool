package timezone

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "timezone"

type Module struct {
	target string
	runner module.Runner
}

func New(target string, runner module.Runner) (*Module, error) {
	if err := validateTarget(target); err != nil {
		return nil, err
	}

	return &Module{target: target, runner: runner}, nil
}

// ValidateTarget checks an explicit IANA timezone without touching the system.
func ValidateTarget(target string) error {
	return validateTarget(target)
}

func validateTarget(target string) error {
	switch {
	case target == "":
		return fmt.Errorf("target timezone cannot be empty")
	case target == "Local":
		return fmt.Errorf("target timezone must be an explicit IANA name, not Local")
	case filepath.IsAbs(target) || strings.Contains(target, ".."):
		return fmt.Errorf("invalid timezone name %q", target)
	}

	if _, err := time.LoadLocation(target); err != nil {
		return fmt.Errorf("unknown timezone %q: %w", target, err)
	}

	return nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) current(ctx context.Context) (string, error) {
	out, err := m.runner.Output(
		ctx,
		"timedatectl",
		"show", "-p", "Timezone", "--value",
	)
	if err != nil {
		return "", fmt.Errorf("read current timezone: %w", err)
	}

	current := strings.TrimSpace(out)
	if current == "" {
		return "", fmt.Errorf("timedatectl returned an empty timezone")
	}

	return current, nil
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	current, err := m.current(ctx)
	if err != nil {
		return module.Change{}, err
	}

	return module.Change{
		Module:   name,
		Current:  current,
		Target:   m.target,
		Needed:   current != m.target,
		Recovery: fmt.Sprintf("timedatectl set-timezone %s", current),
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

	if err := m.runner.Run(ctx, "timedatectl", "set-timezone", m.target); err != nil {
		return fmt.Errorf("set timezone to %q: %w", m.target, err)
	}

	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	current, err := m.current(ctx)
	if err != nil {
		return fmt.Errorf("verify timezone: %w", err)
	}

	if current != m.target {
		return fmt.Errorf("timezone is %q after apply, expected %q", current, m.target)
	}

	return nil
}
