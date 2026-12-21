package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/internal/module"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/aptmirror"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/aptupgrade"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/basepackages"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/grubcmdline"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/rtc"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/timezone"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/unattendedupgrades"
	"github.com/potterwhite/ubuntutweaktool/internal/platform"
	"github.com/potterwhite/ubuntutweaktool/internal/profile"
	"github.com/potterwhite/ubuntutweaktool/internal/system"
)

const version = "0.2.0-dev" // x-release-please-version

var geteuid = os.Geteuid

const usage = `Usage:
  utt info

  utt plan   MODULE [--target VALUE]
  utt apply  MODULE [--target VALUE] [--yes]
  utt verify MODULE [--target VALUE]

  utt plan   --profile base --config HOST.json
  utt apply  --profile base --config HOST.json [--yes]
  utt verify --profile base --config HOST.json

Modules:
  timezone              --target IANA_ZONE
  rtc                   --target local|utc
  apt-mirror            --target https://mirror.example/ubuntu/
  apt-upgrade           no target
  base-packages         no target
  unattended-upgrades   --target install|remove
  grub-cmdline          --target "KERNEL_ARGS" (use --target= for empty)

Host config JSON:
  {"timezone":"Asia/Hong_Kong","rtc":"utc","apt_mirror":"https://mirror.example/ubuntu/"}
`

var knownModules = map[string]bool{
	"timezone":            true,
	"rtc":                 true,
	"apt-mirror":          true,
	"apt-upgrade":         true,
	"base-packages":       true,
	"unattended-upgrades": true,
	"grub-cmdline":        true,
}

type plannedChange struct {
	mod    module.Module
	change module.Change
}

type backupReporter interface {
	LastBackup() string
}

type rebootNotifier interface {
	RebootNotice() string
}

type freshPlanBeforeApply interface {
	FreshPlanBeforeApply() bool
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("utt %s\n", version)
		return
	}

	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "utt: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) > 0 && args[0] == "info" {
		if len(args) != 1 {
			return fmt.Errorf("info does not accept arguments")
		}
		return runInfo(ctx, stdout)
	}
	if len(args) < 2 {
		fmt.Fprint(stdout, usage)
		return fmt.Errorf("missing action or module")
	}

	action := args[0]
	if action != "plan" && action != "apply" && action != "verify" {
		fmt.Fprint(stdout, usage)
		return fmt.Errorf("unknown action %q", action)
	}

	if isProfileRequest(args[1]) {
		return runProfile(ctx, action, args[1:], stdin, stdout)
	}

	moduleName := args[1]
	if !knownModules[moduleName] {
		return fmt.Errorf("unknown module %q", moduleName)
	}

	flags := flag.NewFlagSet(action+" "+moduleName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	target := flags.String("target", "", "module target value")
	yes := flags.Bool("yes", false, "skip apply confirmation")

	if err := flags.Parse(args[2:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	targetSet := false
	flags.Visit(func(item *flag.Flag) {
		if item.Name == "target" {
			targetSet = true
		}
	})
	if moduleName == "grub-cmdline" && !targetSet {
		return fmt.Errorf("--target is required for grub-cmdline; use --target= for an empty value")
	}
	if targetRequired(moduleName) && strings.TrimSpace(*target) == "" {
		return fmt.Errorf("--target is required for %s", moduleName)
	}
	if !targetRequired(moduleName) && moduleName != "grub-cmdline" && targetSet {
		return fmt.Errorf("--target is not valid for %s", moduleName)
	}

	runner := system.ExecRunner{}
	mod, err := newModule(moduleName, *target, runner)
	if err != nil {
		return err
	}

	return runAction(ctx, action, []module.Module{mod}, stdin, stdout, *yes, false)
}

func targetRequired(name string) bool {
	switch name {
	case "timezone", "rtc", "apt-mirror", "unattended-upgrades":
		return true
	default:
		return false
	}
}

func isProfileRequest(arg string) bool {
	return arg == "--profile" || strings.HasPrefix(arg, "--profile=")
}

func runProfile(
	ctx context.Context,
	action string,
	args []string,
	stdin io.Reader,
	stdout io.Writer,
) error {
	flags := flag.NewFlagSet(action+" --profile", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	profileName := flags.String("profile", "", "task profile name")
	configPath := flags.String("config", "", "machine-specific JSON config")
	timezoneOverride := flags.String("timezone", "", "override config timezone")
	rtcOverride := flags.String("rtc", "", "override config RTC target")
	mirrorOverride := flags.String("mirror", "", "override config APT mirror")
	yes := flags.Bool("yes", false, "skip apply confirmation")

	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	moduleNames, err := profile.Modules(*profileName)
	if err != nil {
		return err
	}

	config := hostconfig.Config{}
	if *configPath != "" {
		config, err = hostconfig.Load(*configPath)
		if err != nil {
			return err
		}
	}
	setFlags := make(map[string]bool)
	flags.Visit(func(item *flag.Flag) {
		setFlags[item.Name] = true
	})
	if setFlags["timezone"] {
		config.Timezone = *timezoneOverride
	}
	if setFlags["rtc"] {
		config.RTC = *rtcOverride
	}
	if setFlags["mirror"] {
		config.APTMirror = *mirrorOverride
	}

	runner := system.ExecRunner{}
	modules := make([]module.Module, 0, len(moduleNames))
	for _, moduleName := range moduleNames {
		target := profileTarget(moduleName, config)
		mod, err := newModule(moduleName, target, runner)
		if err != nil {
			return err
		}
		modules = append(modules, mod)
	}

	return runAction(ctx, action, modules, stdin, stdout, *yes, true)
}

func profileTarget(moduleName string, config hostconfig.Config) string {
	switch moduleName {
	case "timezone":
		return config.Timezone
	case "rtc":
		return config.RTC
	case "apt-mirror":
		return config.APTMirror
	default:
		return ""
	}
}

func newModule(name, target string, runner module.Runner) (module.Module, error) {
	switch name {
	case "timezone":
		return timezone.New(target, runner)
	case "rtc":
		return rtc.New(target, runner)
	case "apt-mirror":
		info, err := platform.ReadOSRelease("/etc/os-release")
		if err != nil {
			return nil, err
		}
		return aptmirror.New(info, target, runner, aptmirror.Options{})
	case "apt-upgrade":
		return aptupgrade.New(runner), nil
	case "base-packages":
		info, err := platform.ReadOSRelease("/etc/os-release")
		if err != nil {
			return nil, err
		}
		return basepackages.New(info, runner)
	case "unattended-upgrades":
		return unattendedupgrades.New(target, runner)
	case "grub-cmdline":
		return grubcmdline.New(target, runner, grubcmdline.Options{})
	default:
		return nil, fmt.Errorf("unknown module %q", name)
	}
}

func runInfo(ctx context.Context, stdout io.Writer) error {
	info, err := platform.ReadOSRelease("/etc/os-release")
	if err != nil {
		return err
	}
	statuses, err := dpkg.QueryStatus(ctx, system.ExecRunner{})
	if err != nil {
		return err
	}

	installerMedia, _ := os.ReadFile("/var/log/installer/media-info")
	role := platform.DetectRole(statuses, string(installerMedia))
	fmt.Fprintf(stdout, "os: %s %s\n", info.ID, info.VersionID)
	fmt.Fprintf(stdout, "arch: %s\n", info.Arch)
	fmt.Fprintf(stdout, "role: %s\n", role)

	switch role {
	case platform.RoleDesktop:
		fmt.Fprintln(stdout, "role evidence: desktop meta package is installed")
	case platform.RoleServer:
		fmt.Fprintln(stdout, "role evidence: Ubuntu Server installer media")
	default:
		fmt.Fprintln(stdout, "role evidence: no desktop meta package or server installer evidence; this may be Server, minimal Ubuntu, or a container")
	}
	return nil
}

func runAction(
	ctx context.Context,
	action string,
	modules []module.Module,
	stdin io.Reader,
	stdout io.Writer,
	yes bool,
	profileOutput bool,
) error {
	switch action {
	case "plan":
		plans, err := planAll(ctx, modules)
		if err != nil {
			return err
		}
		printPlans(stdout, plans, profileOutput)
		return nil

	case "apply":
		return applyModules(ctx, modules, stdin, stdout, yes, profileOutput)

	case "verify":
		return verifyAll(ctx, modules, stdout)

	default:
		return fmt.Errorf("unhandled action %q", action)
	}
}

func planAll(ctx context.Context, modules []module.Module) ([]plannedChange, error) {
	plans := make([]plannedChange, 0, len(modules))
	for _, mod := range modules {
		change, err := mod.Plan(ctx)
		if err != nil {
			return nil, fmt.Errorf("plan %s: %w", mod.Name(), err)
		}
		plans = append(plans, plannedChange{mod: mod, change: change})
	}

	return plans, nil
}

func printPlans(out io.Writer, plans []plannedChange, profileOutput bool) {
	for _, planned := range plans {
		if profileOutput {
			fmt.Fprintf(out, "== %s ==\n", planned.mod.Name())
		}
		printChange(out, planned.change)
	}
}

func displayValue(value string) string {
	if value == "" {
		return `""`
	}
	return value
}

func sameDecision(before, after module.Change) bool {
	return before.Needed == after.Needed &&
		before.Current == after.Current &&
		before.Target == after.Target &&
		before.Fingerprint == after.Fingerprint &&
		strings.Join(before.Pending, "\x00") == strings.Join(after.Pending, "\x00")
}

func printChange(out io.Writer, change module.Change) {
	action := "skip (already correct)"
	if change.Needed {
		action = "change"
	}

	fmt.Fprintf(out, "module: %s\n", change.Module)
	fmt.Fprintf(out, "current: %s\n", displayValue(change.Current))
	fmt.Fprintf(out, "target: %s\n", displayValue(change.Target))
	if len(change.Pending) > 0 {
		fmt.Fprintf(out, "pending: %s\n", strings.Join(change.Pending, ", "))
	}
	fmt.Fprintf(out, "action: %s\n", action)
	if change.Needed && change.NeedsReboot {
		fmt.Fprintln(out, "reboot: required before final runtime verification")
	}
}

func applyModules(
	ctx context.Context,
	modules []module.Module,
	stdin io.Reader,
	stdout io.Writer,
	yes bool,
	profileOutput bool,
) error {
	plans, err := planAll(ctx, modules)
	if err != nil {
		return err
	}
	printPlans(stdout, plans, profileOutput)

	needed := false
	for _, planned := range plans {
		if planned.change.Needed {
			needed = true
			break
		}
	}

	if !needed {
		fmt.Fprintln(stdout, "nothing to apply; running verification")
		return verifyAll(ctx, modules, stdout)
	}

	if geteuid() != 0 {
		return fmt.Errorf("applying this plan requires root; rerun with sudo")
	}

	for _, planned := range plans {
		if planned.change.Needed && planned.change.Recovery != "" {
			fmt.Fprintf(stdout, "recovery for %s: %s\n", planned.mod.Name(), planned.change.Recovery)
		}
		if planned.change.Needed && planned.mod.Name() == "apt-upgrade" {
			fmt.Fprintln(stdout, "note: apt-upgrade refreshes package indexes before upgrading; the exact upgrade set can change after that refresh")
		}
	}

	reader := bufio.NewReader(stdin)
	if !yes {
		confirmed, err := confirm(reader, stdout)
		if err != nil {
			return err
		}
		if !confirmed {
			return fmt.Errorf("apply cancelled")
		}
	}

	for i := range plans {
		planned := &plans[i]
		if refresher, ok := planned.mod.(freshPlanBeforeApply); ok && refresher.FreshPlanBeforeApply() {
			latest, err := planned.mod.Plan(ctx)
			if err != nil {
				return fmt.Errorf("replan %s after earlier modules: %w", planned.mod.Name(), err)
			}
			if !sameDecision(planned.change, latest) {
				fmt.Fprintf(stdout, "updated plan for %s after earlier modules:\n", planned.mod.Name())
				printChange(stdout, latest)
				if latest.Needed && !planned.change.Needed {
					if latest.Recovery != "" {
						fmt.Fprintf(stdout, "recovery for %s: %s\n", planned.mod.Name(), latest.Recovery)
					}
					if !yes {
						confirmed, err := confirm(reader, stdout)
						if err != nil {
							return err
						}
						if !confirmed {
							return fmt.Errorf("apply cancelled after %s plan changed", planned.mod.Name())
						}
					}
				}
				planned.change = latest
			}
		}

		if planned.change.Needed {
			if err := planned.mod.Apply(ctx, planned.change); err != nil {
				return fmt.Errorf("apply %s: %w", planned.mod.Name(), err)
			}
			fmt.Fprintf(stdout, "applied: %s\n", planned.mod.Name())
			if reporter, ok := planned.mod.(backupReporter); ok && reporter.LastBackup() != "" {
				fmt.Fprintf(stdout, "backup: %s\n", reporter.LastBackup())
			}
		}

		if err := planned.mod.Verify(ctx); err != nil {
			return fmt.Errorf("verify %s after apply: %w", planned.mod.Name(), err)
		}
		fmt.Fprintf(stdout, "verified: %s\n", planned.mod.Name())
		if notifier, ok := planned.mod.(rebootNotifier); ok {
			fmt.Fprintf(stdout, "reboot: %s\n", notifier.RebootNotice())
		}
	}

	return nil
}

func verifyAll(ctx context.Context, modules []module.Module, stdout io.Writer) error {
	for _, mod := range modules {
		if err := mod.Verify(ctx); err != nil {
			return fmt.Errorf("verify %s: %w", mod.Name(), err)
		}
		fmt.Fprintf(stdout, "verified: %s matches requested state\n", mod.Name())
		if notifier, ok := mod.(rebootNotifier); ok {
			fmt.Fprintf(stdout, "reboot: %s\n", notifier.RebootNotice())
		}
	}

	return nil
}

func confirm(reader *bufio.Reader, stdout io.Writer) (bool, error) {
	fmt.Fprint(stdout, "continue? [y/N]: ")

	answer, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read confirmation: %w", err)
	}

	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}
