package samba

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/dpkg"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const (
	name               = "samba"
	defaultSMBConfPath = "/etc/samba/smb.conf"
	missingFingerprint = "missing"
)

type Options struct {
	SMBConfPath string
	BackupRoot  string
}

type Module struct {
	config      *hostconfig.SambaConfig
	shares      []shareSpec
	directories []directorySpec
	runner      module.Runner
	smbConfPath string
	backupRoot  string
	lastBackup  string
}

func New(config *hostconfig.SambaConfig, runner module.Runner, options Options) (*Module, error) {
	shares, directories, err := validateConfig(config)
	if err != nil {
		return nil, err
	}
	path := options.SMBConfPath
	if path == "" {
		path = defaultSMBConfPath
	}
	backupRoot := options.BackupRoot
	if backupRoot == "" {
		backupRoot = "/var/backups/utt"
	}
	return &Module{
		config:      config,
		shares:      shares,
		directories: directories,
		runner:      runner,
		smbConfPath: path,
		backupRoot:  backupRoot,
	}, nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) LastBackup() string {
	return m.lastBackup
}

func (m *Module) enabled() bool {
	return m.config != nil
}

func (m *Module) target() string {
	if !m.enabled() {
		return "disabled (no samba object in host config)"
	}
	return fmt.Sprintf("%d share(s) in %s; samba package, local groups/users, directories, and smbd service verified", len(m.shares), m.smbConfPath)
}

func (m *Module) ManualSteps() []string {
	if !m.enabled() {
		return nil
	}
	var steps []string
	for _, userConfig := range m.config.Users {
		steps = append(steps, fmt.Sprintf(
			"set/enable the Samba password for %s interactively: sudo smbpasswd -a %s && sudo smbpasswd -e %s",
			userConfig.Name,
			userConfig.Name,
			userConfig.Name,
		))
	}
	if m.config.ManageFirewall {
		steps = append(steps, "UTT only adds the UFW Samba rule and never enables UFW automatically; review SSH access, then enable UFW yourself if desired")
	}
	return steps
}

func (m *Module) packageInstalled(ctx context.Context) (bool, error) {
	statuses, err := dpkg.QueryStatus(ctx, m.runner)
	if err != nil {
		return false, err
	}
	return statuses["samba"] == "installed", nil
}

func (m *Module) requiredGroups() map[string]bool {
	groups := make(map[string]bool)
	if m.config == nil {
		return groups
	}
	for _, group := range m.config.Groups {
		groups[group.Name] = group.Create
	}
	add := func(principal string) {
		if strings.HasPrefix(principal, "@") {
			name := strings.TrimPrefix(principal, "@")
			if _, exists := groups[name]; !exists {
				groups[name] = false
			}
		}
	}
	for _, share := range m.shares {
		for _, principal := range append(append([]string(nil), share.validUsers...), share.writeList...) {
			add(principal)
		}
	}
	for _, userConfig := range m.config.Users {
		for _, group := range userConfig.Groups {
			if _, exists := groups[group]; !exists {
				groups[group] = false
			}
		}
	}
	return groups
}

func (m *Module) groupExists(ctx context.Context, group string) bool {
	_, err := m.runner.Output(ctx, "getent", "group", group)
	return err == nil
}

func (m *Module) inspectGroupsAndUsers(ctx context.Context) ([]string, error) {
	var pending []string
	groups := m.requiredGroups()
	for group, create := range groups {
		if m.groupExists(ctx, group) {
			continue
		}
		if !create {
			return nil, fmt.Errorf(
				"required local group %q does not exist; create it manually or set {\"name\":%q,\"create\":true} in samba.groups",
				group,
				group,
			)
		}
		pending = append(pending, "create group "+group)
	}

	for _, userConfig := range m.config.Users {
		output, err := m.runner.Output(ctx, "id", "-nG", userConfig.Name)
		if err != nil {
			return nil, fmt.Errorf(
				"Samba user %q does not exist or cannot be inspected; create the local login account first (UTT will not choose its shell/home/password): %w",
				userConfig.Name,
				err,
			)
		}
		memberOf := make(map[string]bool)
		for _, group := range strings.Fields(output) {
			memberOf[group] = true
		}
		var missing []string
		for _, group := range userConfig.Groups {
			if !memberOf[group] {
				missing = append(missing, group)
			}
		}
		if len(missing) > 0 {
			pending = append(pending, fmt.Sprintf("add %s to supplementary group(s) %s", userConfig.Name, strings.Join(missing, ",")))
		}
	}
	return pending, nil
}

func unixFileMode(mode uint32) os.FileMode {
	result := os.FileMode(mode & 0o777)
	if mode&0o4000 != 0 {
		result |= os.ModeSetuid
	}
	if mode&0o2000 != 0 {
		result |= os.ModeSetgid
	}
	if mode&0o1000 != 0 {
		result |= os.ModeSticky
	}
	return result
}

func directoryIdentity(spec directorySpec) (uid, gid int, resolved bool, err error) {
	uid = -1
	gid = -1
	resolved = true
	if spec.owner != "" {
		owner, err := user.Lookup(spec.owner)
		if err != nil {
			return 0, 0, false, fmt.Errorf("resolve Samba directory owner %q: %w", spec.owner, err)
		}
		uid, err = strconv.Atoi(owner.Uid)
		if err != nil {
			return 0, 0, false, fmt.Errorf("invalid uid for %q: %w", spec.owner, err)
		}
	}
	if spec.group != "" {
		group, err := user.LookupGroup(spec.group)
		if err != nil {
			return 0, 0, false, fmt.Errorf("resolve Samba directory group %q: %w", spec.group, err)
		}
		gid, err = strconv.Atoi(group.Gid)
		if err != nil {
			return 0, 0, false, fmt.Errorf("invalid gid for %q: %w", spec.group, err)
		}
	}
	return uid, gid, resolved, nil
}

// resolveSambaPathForSafety resolves the nearest existing ancestor, so a
// symlink such as /srv/share -> /etc cannot hide the real chown/chmod target.
func resolveSambaPathForSafety(path string) (string, error) {
	current := filepath.Clean(path)
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			if err := validateSambaPath(resolved); err != nil {
				return "", fmt.Errorf("resolved Samba path %s -> %s: %w", path, resolved, err)
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("resolve Samba path %s: %w", path, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("resolve Samba path %s: %w", path, err)
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

func directoryState(path string) (bool, uint32, uint32, uint32, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, 0, 0, 0, nil
	}
	if err != nil {
		return false, 0, 0, 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, 0, 0, 0, fmt.Errorf("Samba path %s is not a real directory; refusing to replace a symlink or file", path)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false, 0, 0, 0, fmt.Errorf("cannot inspect ownership of %s", path)
	}
	return true, stat.Mode & 0o7777, stat.Uid, stat.Gid, nil
}

func (m *Module) inspectDirectories(ctx context.Context) ([]string, error) {
	declared := make(map[string]bool)
	groups := m.requiredGroups()
	var pending []string
	for _, directory := range m.directories {
		declared[directory.path] = true
		if _, err := resolveSambaPathForSafety(directory.path); err != nil {
			return nil, err
		}
		exists, mode, uid, gid, err := directoryState(directory.path)
		if err != nil {
			return nil, err
		}
		if !exists {
			pending = append(pending, "create directory "+directory.path)
			continue
		}
		if mode != directory.mode {
			pending = append(pending, fmt.Sprintf("correct mode of %s to %04o", directory.path, directory.mode))
		}

		identitySpec := directory
		if directory.group != "" {
			if _, err := user.LookupGroup(directory.group); err != nil {
				create, declaredCreate := groups[directory.group]
				if declaredCreate && create && !m.groupExists(ctx, directory.group) {
					// The group is scheduled for creation during this apply, so
					// its numeric gid cannot be compared yet.
					identitySpec.group = ""
				} else {
					return nil, fmt.Errorf("resolve Samba directory group %q: %w", directory.group, err)
				}
			}
		}
		expectedUID, expectedGID, _, err := directoryIdentity(identitySpec)
		if err != nil {
			return nil, err
		}
		if expectedUID >= 0 && uid != uint32(expectedUID) {
			pending = append(pending, fmt.Sprintf("correct owner of %s to %s", directory.path, directory.owner))
		}
		if expectedGID >= 0 && gid != uint32(expectedGID) {
			pending = append(pending, fmt.Sprintf("correct group of %s to %s", directory.path, directory.group))
		}
	}

	for _, share := range m.shares {
		if _, err := resolveSambaPathForSafety(share.path); err != nil {
			return nil, err
		}
		exists, _, _, _, err := directoryState(share.path)
		if err != nil {
			return nil, err
		}
		if !exists && !declared[share.path] {
			return nil, fmt.Errorf(
				"share path %s is missing and has no samba.directories entry; declare its owner/group/mode so UTT can create it safely",
				share.path,
			)
		}
	}
	return pending, nil
}

func (m *Module) serviceState(ctx context.Context) (enabled bool, active bool) {
	if output, err := m.runner.Output(ctx, "systemctl", "is-enabled", "smbd"); err == nil {
		value := strings.TrimSpace(output)
		enabled = value == "enabled" || value == "enabled-runtime" || value == "static" || value == "alias"
	}
	if output, err := m.runner.Output(ctx, "systemctl", "is-active", "smbd"); err == nil {
		active = strings.TrimSpace(output) == "active"
	}
	return enabled, active
}

func sambaFirewallRulePresent(output string) bool {
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if len(line) >= 4 && strings.EqualFold(line[:4], "ufw ") {
			line = strings.TrimSpace(line[4:])
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.EqualFold(fields[0], "allow") &&
			strings.EqualFold(strings.Trim(fields[1], `"'`), "samba") {
			return true
		}
	}
	return false
}

func (m *Module) firewallPending(ctx context.Context) (bool, error) {
	if !m.config.ManageFirewall {
		return false, nil
	}
	output, err := m.runner.Output(ctx, "ufw", "show", "added")
	if err != nil {
		return false, fmt.Errorf("inspect UFW added rules: %w; install ufw or set manage_firewall=false", err)
	}
	return !sambaFirewallRulePresent(output), nil
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	if !m.enabled() {
		return module.Change{Module: name, Current: "disabled", Target: m.target()}, nil
	}

	installed, err := m.packageInstalled(ctx)
	if err != nil {
		return module.Change{}, err
	}
	data, _, exists, err := filechange.ReadRegular(m.smbConfPath)
	if err != nil {
		return module.Change{}, err
	}
	if err := unmanagedShareConflicts(data, m.shares); err != nil {
		return module.Change{}, err
	}
	_, confChanged, err := renderSMBConf(data, m.shares)
	if err != nil {
		return module.Change{}, err
	}

	pending := make([]string, 0)
	if !installed {
		pending = append(pending, "install package samba")
	}
	if !exists || confChanged {
		pending = append(pending, "write UTT-managed Samba share block")
	}
	groupUserPending, err := m.inspectGroupsAndUsers(ctx)
	if err != nil {
		return module.Change{}, err
	}
	pending = append(pending, groupUserPending...)
	directoryPending, err := m.inspectDirectories(ctx)
	if err != nil {
		return module.Change{}, err
	}
	pending = append(pending, directoryPending...)
	enabled, active := m.serviceState(ctx)
	if !enabled {
		pending = append(pending, "enable smbd.service")
	}
	if !active {
		pending = append(pending, "start/restart smbd.service")
	}
	firewallNeeded, err := m.firewallPending(ctx)
	if err != nil {
		return module.Change{}, err
	}
	if firewallNeeded {
		pending = append(pending, "add UFW Samba application rule (UTT will not enable UFW)")
	}

	fingerprint := missingFingerprint
	if exists {
		fingerprint = filechange.Fingerprint(data)
	}
	return module.Change{
		Module:      name,
		Current:     fmt.Sprintf("samba installed=%t; %d configured share(s); smbd enabled=%t active=%t", installed, len(m.shares), enabled, active),
		Target:      m.target(),
		Needed:      len(pending) > 0,
		Pending:     pending,
		Fingerprint: fingerprint,
		Recovery:    "restore the timestamped smb.conf copy and restart smbd; package, account, directory, and firewall changes are not automatically rolled back",
		Guidance:    m.ManualSteps(),
	}, nil
}

func (m *Module) ensureGroupsAndUsers(ctx context.Context) error {
	groups := m.requiredGroups()
	// Map iteration is intentionally sorted by testing the configured order
	// first; order has no security semantics, but stable errors are useful.
	for _, group := range m.config.Groups {
		if groups[group.Name] && !m.groupExists(ctx, group.Name) {
			if err := m.runner.Run(ctx, "groupadd", "--system", group.Name); err != nil {
				return fmt.Errorf("create Samba group %s: %w", group.Name, err)
			}
		}
	}
	for _, userConfig := range m.config.Users {
		output, err := m.runner.Output(ctx, "id", "-nG", userConfig.Name)
		if err != nil {
			return fmt.Errorf("inspect user %s before group update: %w", userConfig.Name, err)
		}
		memberOf := make(map[string]bool)
		for _, group := range strings.Fields(output) {
			memberOf[group] = true
		}
		var missing []string
		for _, group := range userConfig.Groups {
			if !memberOf[group] {
				missing = append(missing, group)
			}
		}
		if len(missing) == 0 {
			continue
		}
		args := []string{"-aG", strings.Join(missing, ","), userConfig.Name}
		if err := m.runner.Run(ctx, "usermod", args...); err != nil {
			return fmt.Errorf("update supplementary groups for %s: %w", userConfig.Name, err)
		}
	}
	return nil
}

func (m *Module) ensureDirectories() error {
	for _, directory := range m.directories {
		if _, err := resolveSambaPathForSafety(directory.path); err != nil {
			return err
		}
		exists, _, _, _, err := directoryState(directory.path)
		if err != nil {
			return err
		}
		if !exists {
			if err := os.MkdirAll(directory.path, 0o755); err != nil {
				return fmt.Errorf("create Samba directory %s: %w", directory.path, err)
			}
		}
		uid, gid, _, err := directoryIdentity(directory)
		if err != nil {
			return err
		}
		if err := os.Chmod(directory.path, unixFileMode(directory.mode)); err != nil {
			return fmt.Errorf("set mode on Samba directory %s: %w", directory.path, err)
		}
		if uid >= 0 || gid >= 0 {
			if err := os.Chown(directory.path, uid, gid); err != nil {
				return fmt.Errorf("set owner/group on Samba directory %s: %w", directory.path, err)
			}
		}
	}
	return nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target() {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target())
	}
	if !change.Needed || !m.enabled() {
		return nil
	}

	original, _, existed, err := filechange.ReadRegular(m.smbConfPath)
	if err != nil {
		return err
	}
	originalFingerprint := missingFingerprint
	if existed {
		originalFingerprint = filechange.Fingerprint(original)
	}
	if originalFingerprint != change.Fingerprint {
		return fmt.Errorf("%s changed after planning; replan before applying", m.smbConfPath)
	}
	packageWasInstalled, err := m.packageInstalled(ctx)
	if err != nil {
		return err
	}
	if !packageWasInstalled {
		if err := m.runner.Run(
			ctx,
			"env",
			"DEBIAN_FRONTEND=noninteractive",
			"apt-get",
			"install",
			"-y",
			"samba",
		); err != nil {
			return fmt.Errorf("install samba: %w", err)
		}
	}

	current, currentMode, currentExists, err := filechange.ReadRegular(m.smbConfPath)
	if err != nil {
		return err
	}
	if existed {
		if !currentExists || filechange.Fingerprint(current) != originalFingerprint {
			return fmt.Errorf("%s changed during package installation; refusing to overwrite it; replan and inspect the file", m.smbConfPath)
		}
	}
	// If the file was absent before planning, package installation may create
	// the distribution default. It is backed up below before the managed block
	// is written; there was no pre-existing local configuration to overwrite.

	if err := m.ensureGroupsAndUsers(ctx); err != nil {
		return err
	}
	if err := m.ensureDirectories(); err != nil {
		return err
	}

	updated, changed, err := renderSMBConf(current, m.shares)
	if err != nil {
		return err
	}
	if changed {
		if currentExists {
			backup, err := filechange.Backup(m.backupRoot, m.smbConfPath, current)
			if err != nil {
				return err
			}
			m.lastBackup = backup
		}
		if err := filechange.AtomicWrite(m.smbConfPath, updated, currentMode); err != nil {
			return err
		}
		if _, err := m.runner.Output(ctx, "testparm", "-s", m.smbConfPath); err != nil {
			if m.lastBackup != "" {
				backupData, readErr := os.ReadFile(m.lastBackup)
				if readErr == nil {
					_ = filechange.AtomicWrite(m.smbConfPath, backupData, currentMode)
				}
			}
			return fmt.Errorf("testparm rejected the new Samba configuration: %w; original backup: %s", err, m.lastBackup)
		}
	}

	if m.config.ManageFirewall {
		if err := m.runner.Run(ctx, "ufw", "allow", "samba"); err != nil {
			return fmt.Errorf("add UFW Samba rule: %w", err)
		}
	}
	if enabled, _ := m.serviceState(ctx); !enabled {
		if err := m.runner.Run(ctx, "systemctl", "enable", "smbd"); err != nil {
			return fmt.Errorf("enable smbd: %w", err)
		}
	}
	if err := m.runner.Run(ctx, "systemctl", "restart", "smbd"); err != nil {
		return fmt.Errorf("restart smbd: %w; inspect `systemctl status smbd` and `journalctl -u smbd -n 50`", err)
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	if !m.enabled() {
		return nil
	}
	installed, err := m.packageInstalled(ctx)
	if err != nil {
		return err
	}
	if !installed {
		return errors.New("samba package is not installed")
	}
	data, _, _, err := filechange.ReadRegular(m.smbConfPath)
	if err != nil {
		return err
	}
	if err := unmanagedShareConflicts(data, m.shares); err != nil {
		return err
	}
	_, changed, err := renderSMBConf(data, m.shares)
	if err != nil {
		return err
	}
	if changed {
		return errors.New("Samba managed share block is missing or differs from config; rerun plan/apply")
	}
	if _, err := m.runner.Output(ctx, "testparm", "-s", m.smbConfPath); err != nil {
		return fmt.Errorf("testparm rejected %s: %w", m.smbConfPath, err)
	}
	groupUserPending, err := m.inspectGroupsAndUsers(ctx)
	if err != nil {
		return err
	}
	if len(groupUserPending) > 0 {
		return fmt.Errorf("Samba groups/users are not in requested state: %s", strings.Join(groupUserPending, "; "))
	}
	directoryPending, err := m.inspectDirectories(ctx)
	if err != nil {
		return err
	}
	if len(directoryPending) > 0 {
		return fmt.Errorf("Samba directories are not in requested state: %s", strings.Join(directoryPending, "; "))
	}
	enabled, active := m.serviceState(ctx)
	if !enabled || !active {
		return fmt.Errorf("smbd state incorrect: enabled=%t active=%t; run `sudo systemctl enable --now smbd`", enabled, active)
	}
	firewallNeeded, err := m.firewallPending(ctx)
	if err != nil {
		return err
	}
	if firewallNeeded {
		return errors.New("UFW Samba rule is missing; run `sudo ufw allow samba`")
	}
	return nil
}
