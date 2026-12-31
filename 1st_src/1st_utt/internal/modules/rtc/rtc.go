package rtc

import (
	"context"
	"fmt"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "rtc"

type Module struct {
	local  bool
	target string
	runner module.Runner
}

func New(target string, runner module.Runner) (*Module, error) {
	local, err := parseTarget(target)
	if err != nil {
		return nil, err
	}
	return &Module{local: local, target: target, runner: runner}, nil
}

// ValidateTarget checks whether target is "local" or "utc".
func ValidateTarget(target string) error {
	_, err := parseTarget(target)
	return err
}

func parseTarget(target string) (bool, error) {
	switch target {
	case "local":
		return true, nil
	case "utc":
		return false, nil
	default:
		return false, fmt.Errorf("RTC target must be %q or %q", "local", "utc")
	}
}

func targetName(local bool) string {
	if local {
		return "local"
	}
	return "utc"
}

func (m *Module) Name() string {
	return name
}

func (m *Module) currentLocal(ctx context.Context) (bool, error) {
	out, err := m.runner.Output(ctx, "timedatectl", "show", "-p", "LocalRTC", "--value")
	if err != nil {
		return false, fmt.Errorf("read LocalRTC: %w", err)
	}

	switch strings.ToLower(strings.TrimSpace(out)) {
	case "yes", "true", "1":
		return true, nil
	case "no", "false", "0":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected LocalRTC value %q", out)
	}
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	current, err := m.currentLocal(ctx)
	if err != nil {
		return module.Change{}, err
	}

	return module.Change{
		Module:   name,
		Current:  targetName(current),
		Target:   m.target,
		Needed:   current != m.local,
		Recovery: fmt.Sprintf("timedatectl set-local-rtc %d", boolInt(current)),
	}, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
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

	if err := m.runner.Run(ctx, "timedatectl", "set-local-rtc", fmt.Sprintf("%d", boolInt(m.local))); err != nil {
		return fmt.Errorf("set LocalRTC=%s: %w", m.target, err)
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	current, err := m.currentLocal(ctx)
	if err != nil {
		return fmt.Errorf("verify RTC: %w", err)
	}
	if current != m.local {
		return fmt.Errorf("RTC is %s after apply, expected %s", targetName(current), m.target)
	}
	return nil
}
