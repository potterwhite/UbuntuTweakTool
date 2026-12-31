package aptupgrade

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/aptcmd"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "apt-upgrade"
const targetDescription = "fresh package indexes and 0 packages pending through apt-get upgrade"
const defaultSystemStamp = "/var/lib/apt/periodic/update-success-stamp"
const defaultUTTStamp = "/var/lib/utt/apt-update-success"
const defaultMaxIndexAge = 24 * time.Hour

var summaryPattern = regexp.MustCompile(`(?m)^(\d+) upgraded, (\d+) newly installed, (\d+) to remove and (\d+) not upgraded\.?$`)

type counts struct {
	upgraded     int
	newlyInstall int
	toRemove     int
	notUpgraded  int
}

func (c counts) needed() bool {
	return c.upgraded > 0 || c.newlyInstall > 0 || c.toRemove > 0
}

type heldBackPackagesError struct {
	count int
}

func (e *heldBackPackagesError) Error() string {
	return fmt.Sprintf(`%d held/not upgraded package(s)

Reason:
  apt-get upgrade can keep packages back when the upgrade needs new dependencies.
  UTT does not run full-upgrade or remove packages automatically.

Check:
  1. apt list --upgradable
  2. apt-get -s full-upgrade

Next:
  1. Review the simulated full-upgrade.
  2. Resolve the held packages manually.
  3. Rerun the UTT command.`, e.count)
}

func heldBackError(c counts) error {
	if c.notUpgraded == 0 {
		return nil
	}
	return &heldBackPackagesError{count: c.notUpgraded}
}

type Options struct {
	SystemStampPath string
	UTTStampPath    string
	MaxIndexAge     time.Duration
	Now             func() time.Time
}

type Module struct {
	runner          module.Runner
	systemStampPath string
	uttStampPath    string
	maxIndexAge     time.Duration
	now             func() time.Time
}

func New(runner module.Runner) *Module {
	return NewWithOptions(runner, Options{})
}

func NewWithOptions(runner module.Runner, options Options) *Module {
	if options.SystemStampPath == "" {
		options.SystemStampPath = defaultSystemStamp
	}
	if options.UTTStampPath == "" {
		options.UTTStampPath = defaultUTTStamp
	}
	if options.MaxIndexAge == 0 {
		options.MaxIndexAge = defaultMaxIndexAge
	}
	if options.Now == nil {
		options.Now = time.Now
	}

	return &Module{
		runner:          runner,
		systemStampPath: options.SystemStampPath,
		uttStampPath:    options.UTTStampPath,
		maxIndexAge:     options.MaxIndexAge,
		now:             options.Now,
	}
}

func (m *Module) Name() string {
	return name
}

// FreshPlanBeforeApply tells the profile executor to recalculate this module
// after apt-mirror has refreshed package indexes.
func (m *Module) FreshPlanBeforeApply() bool {
	return true
}

func parseSummary(out string) (counts, error) {
	match := summaryPattern.FindStringSubmatch(out)
	if match == nil {
		return counts{}, fmt.Errorf("could not parse apt-get upgrade summary")
	}

	values := make([]int, 4)
	for i := 1; i <= 4; i++ {
		value, err := strconv.Atoi(match[i])
		if err != nil {
			return counts{}, fmt.Errorf("invalid apt upgrade count %q: %w", match[i], err)
		}
		values[i-1] = value
	}

	return counts{
		upgraded:     values[0],
		newlyInstall: values[1],
		toRemove:     values[2],
		notUpgraded:  values[3],
	}, nil
}

func (m *Module) simulate(ctx context.Context) (counts, error) {
	out, err := m.runner.Output(
		ctx,
		"env", "LC_ALL=C", "LANGUAGE=C", "apt-get", "-s", "upgrade",
	)
	if err != nil {
		return counts{}, fmt.Errorf("simulate apt upgrade: %w", err)
	}
	result, err := parseSummary(out)
	if err != nil {
		return counts{}, err
	}
	return result, nil
}

func describe(c counts) string {
	return fmt.Sprintf(
		"%d upgraded, %d newly installed, %d to remove, %d held/not upgraded",
		c.upgraded, c.newlyInstall, c.toRemove, c.notUpgraded,
	)
}

func (m *Module) indexStatus() (bool, string, error) {
	var newest time.Time
	found := false
	for _, path := range []string{m.systemStampPath, m.uttStampPath} {
		info, err := os.Stat(path)
		if os.IsNotExist(err) {
			continue
		}
		if os.IsPermission(err) {
			// A non-root plan/verify must not fail merely because it cannot
			// read the optional UTT stamp. The system stamp may still be usable.
			continue
		}
		if err != nil {
			return false, "", fmt.Errorf("read APT update stamp %s: %w", path, err)
		}
		if !found || info.ModTime().After(newest) {
			newest = info.ModTime()
			found = true
		}
	}

	if !found {
		return false, "no successful package-index update stamp", nil
	}
	if m.now().Sub(newest) > m.maxIndexAge {
		return false, fmt.Sprintf("stale; latest successful update stamp is %s", newest.UTC().Format(time.RFC3339)), nil
	}

	return true, fmt.Sprintf("fresh; latest successful update stamp is %s", newest.UTC().Format(time.RFC3339)), nil
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	counts, err := m.simulate(ctx)
	if err != nil {
		return module.Change{}, err
	}
	if err := heldBackError(counts); err != nil {
		return module.Change{}, err
	}
	fresh, indexDetail, err := m.indexStatus()
	if err != nil {
		return module.Change{}, err
	}

	return module.Change{
		Module:   name,
		Current:  fmt.Sprintf("%s; package indexes %s", describe(counts), indexDetail),
		Target:   targetDescription,
		Needed:   counts.needed() || !fresh,
		Recovery: "package upgrades are not automatically rolled back; review /var/log/apt/history.log and /var/run/reboot-required",
	}, nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != targetDescription {
		return fmt.Errorf("plan target %q does not match expected target %q", change.Target, targetDescription)
	}
	if !change.Needed {
		return nil
	}

	// Refresh even when the old simulation says zero upgrades: stale indexes
	// can hide available security updates.
	if err := aptcmd.Update(ctx, m.runner); err != nil {
		return fmt.Errorf("refresh package indexes before upgrade: %w", err)
	}

	args := []string{
		"DEBIAN_FRONTEND=noninteractive", "apt-get",
		"upgrade", "-y",
		"-o", "Dpkg::Options::=--force-confdef",
		"-o", "Dpkg::Options::=--force-confold",
	}
	if err := m.runner.Run(ctx, "env", args...); err != nil {
		return fmt.Errorf("upgrade packages: %w", err)
	}

	if err := m.recordUpdateStamp(); err != nil {
		return err
	}

	return nil
}

func (m *Module) recordUpdateStamp() error {
	dir := filepath.Dir(m.uttStampPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create UTT state directory %s: %w", dir, err)
	}
	// Older development builds used 0750. Ensure unprivileged plan/verify can
	// traverse this dedicated directory and read the update stamp.
	if err := os.Chmod(dir, 0o755); err != nil {
		return fmt.Errorf("make UTT state directory %s readable: %w", dir, err)
	}
	content := []byte(m.now().UTC().Format(time.RFC3339) + "\n")
	if err := filechange.AtomicWrite(m.uttStampPath, content, 0o644); err != nil {
		return fmt.Errorf("record successful APT index update: %w", err)
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	counts, err := m.simulate(ctx)
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	if err := heldBackError(counts); err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	fresh, indexDetail, err := m.indexStatus()
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	if !fresh {
		return fmt.Errorf("package indexes cannot be confirmed fresh: %s", indexDetail)
	}
	if counts.needed() {
		return fmt.Errorf("apt still reports pending changes: %s", describe(counts))
	}
	return nil
}
