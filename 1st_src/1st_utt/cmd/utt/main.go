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

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/catalog"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/aptmirror"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/aptupgrade"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/basepackages"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/desktoppackages"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/fcitxenv"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/fstab"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/grubcmdline"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/happier"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/rtc"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/samba"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/timezone"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/ubuntupro"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/unattendedupgrades"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/profile"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/system"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/version"
)

var geteuid = os.Geteuid

const shortUsage = `UbuntuTweakTool (UTT)

Usage:
  utt
  utt init
  utt plan
  sudo utt apply
  utt verify
  utt --help-all

第一次使用：
  utt init         生成 host.json，并记下选好的 profile
  utt plan         只读预览这一次要改什么
  sudo utt apply   执行，做完自动复查
  utt verify       单独复查

命令默认使用当前目录的 host.json 和它记录的 profile。
所有参数都是可选的，只有要临时改默认值时才需要写。

只读检查：
  utt version
  utt info
  utt list

完整高级命令和模块：
  utt --help-all

新用户文档：2nd_docs/01_入门.md
机器配置只保存非秘密的值。不要写入 Samba 密码、Ubuntu Pro token 或 OAuth 凭据。
`

const usage = `Usage:
  utt init [--output HOST.json] [--profile NAME] [--defaults] [--force]
  utt list [--profile NAME|PROFILE.json] [--config HOST.json]
  utt info
  utt version

  utt plan   [--profile NAME] [--config HOST.json]
  utt apply  [--profile NAME] [--config HOST.json] [--yes]
  utt verify [--profile NAME] [--config HOST.json]

  utt plan   MODULE [--target VALUE] [--config HOST.json]
  utt apply  MODULE [--target VALUE] [--config HOST.json] [--yes]
  utt verify MODULE [--target VALUE] [--config HOST.json]

Defaults:
  --config   ./host.json when present
  --profile  value recorded in host.json, otherwise base
  Every flag is optional; set one only to override the recorded default.

Human path:
  utt init                         asks only the basic machine questions
  utt --help                       shows this short first-use guide
  utt --help-all                   shows this complete command reference

Modules:
  timezone              --target IANA_ZONE
  rtc                   --target local|utc
  apt-mirror            --target https://mirror.example/ubuntu/
  apt-upgrade           no target
  base-packages         no target
  desktop-packages      no target; requires an installed desktop meta package
  fcitx5-environment    no target; desktop only
  grub-cmdline          --target "KERNEL_ARGS" (use --target= for empty)
  unattended-upgrades   --target install|remove
  fstab                 no target; reads mounts from --config
  samba                 no target; reads shares/users/directories from --config
  ubuntu-pro            manual authorization guidance only
  happier               no target; reads installer/user/mode from --config

Run 'utt list' for profile membership and command guidance.
New users: read 2nd_docs/01_入门.md, then run 'utt init'.
Host config JSON contains machine values, never Samba passwords or Pro tokens.
`

func isHelpArg(value string) bool {
	switch value {
	case "-h", "--help", "help":
		return true
	default:
		return false
	}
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

type rootRequirement interface {
	RequiresRoot() bool
}

type manualOnly interface {
	ManualOnly() bool
}

type usageError struct {
	err error
}

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

func usagef(format string, args ...any) error {
	return &usageError{err: fmt.Errorf(format, args...)}
}

func asUsage(err error) error {
	if err == nil {
		return nil
	}
	return &usageError{err: err}
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-v" || os.Args[1] == "version") {
		fmt.Printf("utt %s\n", version.Version)
		return
	}

	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "utt: %v\n", err)
		var usage *usageError
		if errors.As(err, &usage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stdout, shortUsage)
		return nil
	}
	if len(args) == 1 && args[0] == "--help-all" {
		fmt.Fprint(stdout, usage)
		return nil
	}
	if len(args) == 1 && isHelpArg(args[0]) {
		fmt.Fprint(stdout, shortUsage)
		return nil
	}
	if len(args) > 0 && args[0] == "init" {
		return runInit(args[1:], stdin, stdout)
	}
	if len(args) > 0 && args[0] == "info" {
		if len(args) != 1 {
			return usagef("info does not accept arguments")
		}
		return runInfo(ctx, stdout)
	}
	if len(args) > 0 && args[0] == "list" {
		return runList(ctx, args[1:], stdout)
	}
	action := args[0]
	if action != "plan" && action != "apply" && action != "verify" {
		fmt.Fprint(stdout, shortUsage)
		return usagef("unknown action %q; run 'utt --help-all' for advanced commands", action)
	}

	// No module name and no leading flag means the profile path with every
	// value taken from host.json.
	if len(args) == 1 || strings.HasPrefix(args[1], "-") {
		return runProfile(ctx, action, args[1:], stdin, stdout)
	}

	moduleName := args[1]
	if !catalog.IsKnown(moduleName) {
		return usagef("unknown module %q; run 'utt list'", moduleName)
	}

	flags := flag.NewFlagSet(action+" "+moduleName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	target := flags.String("target", "", "module target value")
	configPath := flags.String("config", "", "machine-specific JSON config")
	yes := flags.Bool("yes", false, "skip apply confirmation")

	if err := flags.Parse(args[2:]); err != nil {
		return asUsage(err)
	}
	if flags.NArg() != 0 {
		return usagef("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	config, _, err := loadHostConfig(*configPath, false)
	if err != nil {
		return asUsage(err)
	}

	targetSet := false
	flags.Visit(func(item *flag.Flag) {
		if item.Name == "target" {
			targetSet = true
		}
	})
	if moduleName == "grub-cmdline" && !targetSet {
		return usagef("--target is required for grub-cmdline; use --target= for an empty value")
	}
	if targetRequired(moduleName) && strings.TrimSpace(*target) == "" {
		return usagef("--target is required for %s", moduleName)
	}
	if !targetRequired(moduleName) && moduleName != "grub-cmdline" && targetSet {
		return usagef("--target is not valid for %s", moduleName)
	}

	runner := system.ExecRunner{}
	mod, err := newModule(moduleName, *target, config, runner)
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

const defaultHostConfig = "host.json"

// loadHostConfig resolves the machine config. An explicit --config wins;
// otherwise ./host.json is used when it exists. Profile mode requires a config
// because base needs timezone, RTC and mirror values.
func loadHostConfig(explicit string, required bool) (hostconfig.Config, string, error) {
	path := explicit
	if path == "" {
		path = defaultHostConfig
	}

	config, err := hostconfig.Load(path)
	if err != nil {
		if explicit == "" && errors.Is(err, os.ErrNotExist) {
			if required {
				return hostconfig.Config{}, "", fmt.Errorf("no %s here; run 'utt init' first, or pass --config", defaultHostConfig)
			}
			return hostconfig.Config{}, "", nil
		}
		return hostconfig.Config{}, "", err
	}

	return config, path, nil
}

// effectiveProfile applies the recorded default: an explicit --profile wins,
// then the profile saved in host.json, then base.
func effectiveProfile(explicit string, config hostconfig.Config) string {
	if explicit != "" {
		return explicit
	}
	if config.Profile != "" {
		return config.Profile
	}
	return "base"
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
		return asUsage(err)
	}
	if flags.NArg() != 0 {
		return usagef("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	config, configSource, err := loadHostConfig(*configPath, true)
	if err != nil {
		return asUsage(err)
	}
	usedProfile := effectiveProfile(*profileName, config)
	moduleNames, err := resolveProfileModules(usedProfile)
	if err != nil {
		return asUsage(err)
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

	modules, err := buildModules(moduleNames, config, system.ExecRunner{})
	if err != nil {
		return err
	}

	fmt.Fprintf(stdout, "profile: %s (%s)\n", usedProfile, configSource)
	return runAction(ctx, action, modules, stdin, stdout, *yes, true)
}

func resolveProfileModules(value string) ([]string, error) {
	if profile.LooksLikeFile(value) {
		return profile.LoadFile(value)
	}
	return profile.Modules(value)
}

func buildModules(moduleNames []string, config hostconfig.Config, runner module.Runner) ([]module.Module, error) {
	modules := make([]module.Module, 0, len(moduleNames))
	for _, moduleName := range moduleNames {
		if moduleName == "grub-cmdline" || moduleName == "unattended-upgrades" {
			return nil, usagef(
				"%s requires an explicit --target and cannot be selected through a profile; run it directly",
				moduleName,
			)
		}
		target := profileTarget(moduleName, config)
		mod, err := newModule(moduleName, target, config, runner)
		if err != nil {
			return nil, fmt.Errorf("configure %s: %w", moduleName, err)
		}
		modules = append(modules, mod)
	}
	return modules, nil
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

func newModule(name, target string, config hostconfig.Config, runner module.Runner) (module.Module, error) {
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
	case "desktop-packages":
		info, err := platform.ReadOSRelease("/etc/os-release")
		if err != nil {
			return nil, err
		}
		return desktoppackages.New(info, runner, desktoppackages.Options{})
	case "fcitx5-environment":
		return fcitxenv.New(runner, fcitxenv.Options{Enabled: config.Desktop.FcitxEnvironment}), nil
	case "unattended-upgrades":
		return unattendedupgrades.New(target, runner)
	case "grub-cmdline":
		return grubcmdline.New(target, runner, grubcmdline.Options{})
	case "fstab":
		return fstab.New(config.Mounts, runner, fstab.Options{})
	case "samba":
		return samba.New(config.Samba, runner, samba.Options{})
	case "ubuntu-pro":
		return ubuntupro.New(), nil
	case "happier":
		return happier.New(config.Happier, runner, happier.Options{})
	default:
		return nil, fmt.Errorf("unknown module %q", name)
	}
}

func runList(ctx context.Context, args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	profileName := flags.String("profile", "", "built-in profile name or external JSON path")
	configPath := flags.String("config", "", "machine-specific JSON config")
	if err := flags.Parse(args); err != nil {
		return asUsage(err)
	}
	if flags.NArg() != 0 {
		return usagef("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	if *profileName == "" {
		if *configPath != "" {
			return usagef("--config requires --profile for live status; run 'utt list' alone for the catalog")
		}
		fmt.Fprintln(stdout, "profiles:")
		for _, name := range profile.Names() {
			modules, _ := profile.Modules(name)
			fmt.Fprintf(stdout, "  %-17s %s\n", name, strings.Join(modules, " -> "))
		}
		fmt.Fprintln(stdout, "\nmodules:")
		for _, item := range catalog.All() {
			target := "no target"
			if item.Target != "" {
				target = "--target " + item.Target
			}
			fmt.Fprintf(stdout, "  %-22s %s [%s]\n", item.Name, item.Summary, target)
		}
		fmt.Fprintln(stdout, "\nNew here? Run 'utt init' to create host.json through a few prompted questions.")
		fmt.Fprintln(stdout, "Then run 'utt plan'. host.json records the profile, so 'utt apply' and 'utt verify' need no flags either.")
		return nil
	}

	moduleNames, err := resolveProfileModules(*profileName)
	if err != nil {
		return asUsage(err)
	}
	config, _, err := loadHostConfig(*configPath, true)
	if err != nil {
		return asUsage(err)
	}
	modules, err := buildModules(moduleNames, config, system.ExecRunner{})
	if err != nil {
		return err
	}
	plans, err := planAll(ctx, modules)
	if err != nil {
		return err
	}
	for _, planned := range plans {
		status := "ok"
		if planned.change.Needed {
			status = "change"
		}
		if manual, ok := planned.mod.(manualOnly); ok && manual.ManualOnly() {
			status = "manual"
		}
		fmt.Fprintf(stdout, "[%s] %s: %s\n", status, planned.mod.Name(), planned.change.Current)
	}
	return nil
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
	for _, step := range change.Guidance {
		fmt.Fprintf(out, "manual: %s\n", step)
	}
}

func requiresRoot(mod module.Module) bool {
	if requirement, ok := mod.(rootRequirement); ok {
		return requirement.RequiresRoot()
	}
	return true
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

	rootNeeded := false
	for _, planned := range plans {
		if planned.change.Needed && requiresRoot(planned.mod) {
			rootNeeded = true
			break
		}
	}
	if rootNeeded && geteuid() != 0 {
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
			if requiresRoot(planned.mod) && geteuid() != 0 {
				return fmt.Errorf("apply %s requires root; rerun with sudo", planned.mod.Name())
			}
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
		printVerified(stdout, planned.mod)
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
		printVerified(stdout, mod)
		if notifier, ok := mod.(rebootNotifier); ok {
			fmt.Fprintf(stdout, "reboot: %s\n", notifier.RebootNotice())
		}
	}

	return nil
}

func printVerified(out io.Writer, mod module.Module) {
	if manual, ok := mod.(manualOnly); ok && manual.ManualOnly() {
		fmt.Fprintf(out, "manual-only: %s makes no automatic attachment claim\n", mod.Name())
	} else {
		fmt.Fprintf(out, "verified: %s matches requested state\n", mod.Name())
	}
	if guide, ok := mod.(module.ManualSteps); ok {
		for _, step := range guide.ManualSteps() {
			fmt.Fprintf(out, "manual: %s\n", step)
		}
	}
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
